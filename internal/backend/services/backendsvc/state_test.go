package backendsvc

import (
	"errors"
	"testing"
	"time"

	"hivesense/internal/analytics/storage/analyticspg"
	"hivesense/internal/models"
	"hivesense/internal/testutil"
)

func f64p(v float64) *float64 { return &v }

func setupStateService(t *testing.T) (*Service, *testutil.FakeStore, models.User, models.Hive) {
	t.Helper()
	store := testutil.NewFakeStore()
	svc := NewService(store)
	u, err := svc.RegisterUser(ctx, "ivan@example.com", "password123", "Иван")
	if err != nil {
		t.Fatalf("register: %v", err)
	}
	h, err := svc.CreateHive(ctx, u.ID, "Улей", "")
	if err != nil {
		t.Fatalf("create hive: %v", err)
	}
	return svc, store, u, h
}

func TestListAlerts(t *testing.T) {
	svc, _, u, h := setupStateService(t)
	analytics := &testutil.FakeAnalytics{
		Alerts: []analyticspg.Alert{
			{HiveID: h.ID, Type: "temp_high", Severity: "warning", Message: "hot", Status: "new", CreatedAt: time.Now()},
		},
	}
	svc.WithAnalytics(analytics, testutil.NewFakeSnapshots())

	alerts, err := svc.ListAlerts(ctx, u.ID, h.ID, 10)
	if err != nil {
		t.Fatalf("ListAlerts: %v", err)
	}
	if len(alerts) != 1 || alerts[0].Type != "temp_high" {
		t.Errorf("unexpected alerts: %+v", alerts)
	}

	other := mustUser(t, svc, "other@example.com")
	if _, err := svc.ListAlerts(ctx, other.ID, h.ID, 10); !errors.Is(err, ErrNotOwner) {
		t.Errorf("got %v, want ErrNotOwner", err)
	}
}

func TestGetHiveState_CacheHit(t *testing.T) {
	svc, _, u, h := setupStateService(t)
	snapshots := testutil.NewFakeSnapshots()
	snapshots.Data[h.ID] = models.HiveSnapshot{
		HiveID:       h.ID,
		TemperatureC: f64p(34.5),
		UpdatedAt:    time.Now(),
	}
	svc.WithAnalytics(&testutil.FakeAnalytics{}, snapshots)

	snap, err := svc.GetHiveState(ctx, u.ID, h.ID)
	if err != nil {
		t.Fatalf("GetHiveState: %v", err)
	}
	if snap.TemperatureC == nil || *snap.TemperatureC != 34.5 {
		t.Errorf("unexpected snapshot: %+v", snap)
	}
}

func TestGetHiveState_CacheMiss(t *testing.T) {
	svc, _, u, h := setupStateService(t)
	temp := 33.0
	humidity := 60.0
	weight := 30.5
	analytics := &testutil.FakeAnalytics{
		Metrics: []analyticspg.MetricPoint{
			{HiveID: h.ID, Ts: time.Now(), Temperature: &temp, Humidity: &humidity, WeightKg: &weight},
		},
	}
	snapshots := testutil.NewFakeSnapshots()
	svc.WithAnalytics(analytics, snapshots)

	snap, err := svc.GetHiveState(ctx, u.ID, h.ID)
	if err != nil {
		t.Fatalf("GetHiveState: %v", err)
	}
	if snap.TemperatureC == nil || *snap.TemperatureC != 33.0 {
		t.Errorf("unexpected snapshot: %+v", snap)
	}

	if _, ok := snapshots.Data[h.ID]; !ok {
		t.Error("snapshot was not cached")
	}
}

func TestGetHiveState_EmptyMetrics(t *testing.T) {
	svc, _, u, h := setupStateService(t)
	svc.WithAnalytics(&testutil.FakeAnalytics{}, testutil.NewFakeSnapshots())

	snap, err := svc.GetHiveState(ctx, u.ID, h.ID)
	if err != nil {
		t.Fatalf("GetHiveState: %v", err)
	}
	if snap.HiveID != h.ID || snap.TemperatureC != nil {
		t.Errorf("expected empty snapshot, got %+v", snap)
	}
}

func TestGetHiveState_NotOwner(t *testing.T) {
	svc, _, _, h := setupStateService(t)
	other := mustUser(t, svc, "other2@example.com")
	svc.WithAnalytics(&testutil.FakeAnalytics{}, testutil.NewFakeSnapshots())

	if _, err := svc.GetHiveState(ctx, other.ID, h.ID); !errors.Is(err, ErrNotOwner) {
		t.Errorf("got %v, want ErrNotOwner", err)
	}
}

func TestState_WithoutAnalytics(t *testing.T) {
	svc, _, u, h := setupStateService(t)

	if _, err := svc.ListAlerts(ctx, u.ID, h.ID, 10); err == nil {
		t.Error("expected error when analytics is not configured")
	}
	if _, err := svc.GetHiveState(ctx, u.ID, h.ID); err == nil {
		t.Error("expected error when analytics is not configured")
	}
}

func TestGetHiveState_CacheError(t *testing.T) {
	svc, _, u, h := setupStateService(t)
	snapshots := testutil.NewFakeSnapshots()
	snapshots.Miss = errors.New("redis down")
	svc.WithAnalytics(&testutil.FakeAnalytics{}, snapshots)

	if _, err := svc.GetHiveState(ctx, u.ID, h.ID); err == nil {
		t.Error("expected error on cache failure")
	}
}

func TestDevicesByUser(t *testing.T) {
	svc, _, u, h := setupStateService(t)
	d, _, err := svc.RegisterDevice(ctx, "SN-1", "tok", models.DeviceTypeCombined)
	if err != nil {
		t.Fatalf("RegisterDevice: %v", err)
	}
	if _, err := svc.BindDevice(ctx, u.ID, d.ID, h.ID); err != nil {
		t.Fatalf("BindDevice: %v", err)
	}

	devices, err := svc.DevicesByUser(ctx, u.ID)
	if err != nil {
		t.Fatalf("DevicesByUser: %v", err)
	}
	if len(devices) != 1 || devices[0].Serial != "SN-1" {
		t.Errorf("unexpected devices: %+v", devices)
	}

	devices, err = svc.DevicesByHive(ctx, h.ID)
	if err != nil || len(devices) != 1 {
		t.Errorf("DevicesByHive: %v %+v", err, devices)
	}
}
