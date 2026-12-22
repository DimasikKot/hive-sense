package analytics

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"

	"hivesense/internal/analytics/storage/analyticspg"
)

type fakeStore struct {
	metrics   []analyticspg.MetricPoint
	alerts    []analyticspg.Alert
	insertErr error
	alertErr  error
	hasRecent map[string]bool
}

func newFakeStore() *fakeStore {
	return &fakeStore{hasRecent: map[string]bool{}}
}

func (f *fakeStore) InsertMetric(_ context.Context, p analyticspg.MetricPoint) error {
	if f.insertErr != nil {
		return f.insertErr
	}
	f.metrics = append(f.metrics, p)
	return nil
}

func (f *fakeStore) LatestMetrics(_ context.Context, hiveID uuid.UUID, limit int) ([]analyticspg.MetricPoint, error) {
	var out []analyticspg.MetricPoint
	for i := len(f.metrics) - 1; i >= 0 && len(out) < limit; i-- {
		if f.metrics[i].HiveID == hiveID {
			out = append(out, f.metrics[i])
		}
	}
	return out, nil
}

func (f *fakeStore) InsertAlert(_ context.Context, a analyticspg.Alert) (analyticspg.Alert, error) {
	if f.alertErr != nil {
		return analyticspg.Alert{}, f.alertErr
	}
	a.ID = int64(len(f.alerts) + 1)
	a.Status = "new"
	a.CreatedAt = time.Now()
	f.alerts = append(f.alerts, a)
	return a, nil
}

func (f *fakeStore) HasRecentAlert(_ context.Context, hiveID uuid.UUID, typ string, _ time.Duration) (bool, error) {
	return f.hasRecent[hiveID.String()+":"+typ], nil
}

type fakeResolver struct {
	cfg Config
	err error
}

func (f *fakeResolver) ResolveConfig(_ context.Context, _ string) (Config, error) {
	if f.err != nil {
		return Config{}, f.err
	}
	return f.cfg, nil
}

func validEvent() TelemetryEvent {
	return TelemetryEvent{
		HiveID:       uuid.NewString(),
		DeviceID:     uuid.NewString(),
		Timestamp:    time.Now().UTC().Format(time.RFC3339),
		TemperatureC: f64(34.5),
		HumidityPct:  f64(65),
		WeightKg:     f64(30),
	}
}

func TestProcessEvent_Success(t *testing.T) {
	store := newFakeStore()
	svc := NewService(store, &fakeResolver{cfg: testConfig()})

	event := validEvent()
	if err := svc.ProcessEvent(context.Background(), event); err != nil {
		t.Fatalf("ProcessEvent: %v", err)
	}
	if len(store.metrics) != 1 {
		t.Fatalf("expected 1 metric, got %d", len(store.metrics))
	}
	m := store.metrics[0]
	if m.Temperature == nil || *m.Temperature != 34.5 {
		t.Errorf("unexpected metric: %+v", m)
	}
	if len(store.alerts) != 0 {
		t.Errorf("expected no alerts for normal reading, got %+v", store.alerts)
	}
}

func TestProcessEvent_CreatesAlert(t *testing.T) {
	store := newFakeStore()
	svc := NewService(store, &fakeResolver{cfg: testConfig()})

	event := validEvent()
	event.TemperatureC = f64(40)
	if err := svc.ProcessEvent(context.Background(), event); err != nil {
		t.Fatalf("ProcessEvent: %v", err)
	}
	if len(store.alerts) != 1 {
		t.Fatalf("expected 1 alert, got %d", len(store.alerts))
	}
	if store.alerts[0].Type != AlertTempOutOfRange || store.alerts[0].Severity != SeverityCritical {
		t.Errorf("unexpected alert: %+v", store.alerts[0])
	}
}

func TestProcessEvent_AlertDedup(t *testing.T) {
	store := newFakeStore()
	hiveID := uuid.New()

	store.hasRecent[hiveID.String()+":"+AlertTempOutOfRange] = true

	svc := NewService(store, &fakeResolver{cfg: testConfig()})
	event := validEvent()
	event.HiveID = hiveID.String()
	event.TemperatureC = f64(40)

	if err := svc.ProcessEvent(context.Background(), event); err != nil {
		t.Fatalf("ProcessEvent: %v", err)
	}
	if len(store.alerts) != 0 {
		t.Errorf("dedup failed: expected 0 alerts, got %d", len(store.alerts))
	}

	if len(store.metrics) != 1 {
		t.Errorf("metric not inserted")
	}
}

func TestProcessEvent_WeightDropAlert(t *testing.T) {
	store := newFakeStore()
	svc := NewService(store, &fakeResolver{cfg: testConfig()})

	prev := validEvent()
	prev.WeightKg = f64(30)
	if err := svc.ProcessEvent(context.Background(), prev); err != nil {
		t.Fatalf("prev event: %v", err)
	}

	cur := validEvent()
	cur.HiveID = prev.HiveID
	cur.DeviceID = prev.DeviceID
	cur.WeightKg = f64(27)
	if err := svc.ProcessEvent(context.Background(), cur); err != nil {
		t.Fatalf("cur event: %v", err)
	}
	if len(store.alerts) != 1 || store.alerts[0].Type != AlertWeightDrop {
		t.Fatalf("expected weight_drop alert, got %+v", store.alerts)
	}
}

func TestProcessEvent_InvalidIDs(t *testing.T) {
	store := newFakeStore()
	svc := NewService(store, &fakeResolver{cfg: testConfig()})

	event := validEvent()
	event.HiveID = "not-a-uuid"
	if err := svc.ProcessEvent(context.Background(), event); err == nil {
		t.Error("expected error for invalid hive_id")
	}

	event = validEvent()
	event.DeviceID = ""
	if err := svc.ProcessEvent(context.Background(), event); err == nil {
		t.Error("expected error for invalid device_id")
	}

	event = validEvent()
	event.Timestamp = "bad"
	if err := svc.ProcessEvent(context.Background(), event); err == nil {
		t.Error("expected error for invalid timestamp")
	}
}

func TestProcessEvent_StoreError(t *testing.T) {
	store := newFakeStore()
	store.insertErr = errors.New("db down")
	svc := NewService(store, &fakeResolver{cfg: testConfig()})

	if err := svc.ProcessEvent(context.Background(), validEvent()); err == nil {
		t.Error("expected error when insert fails")
	}
}

func TestProcessEvent_ConfigError(t *testing.T) {
	store := newFakeStore()
	svc := NewService(store, &fakeResolver{err: errors.New("backend down")})

	if err := svc.ProcessEvent(context.Background(), validEvent()); err == nil {
		t.Error("expected error when config resolution fails")
	}
	if len(store.metrics) != 0 {
		t.Error("metric inserted despite config failure")
	}
}
