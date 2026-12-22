package backendapi

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"google.golang.org/grpc/metadata"

	"hivesense/internal/analytics/storage/analyticspg"
	"hivesense/internal/backend/services/backendsvc"
	"hivesense/internal/pb"
	"hivesense/internal/testutil"
)

type fakeSessions struct {
	tokens map[string]int64
	next   int
}

func newFakeSessions() *fakeSessions {
	return &fakeSessions{tokens: map[string]int64{}}
}

func (f *fakeSessions) CreateSession(_ context.Context, userID int64) (string, error) {
	f.next++
	token := "token-" + string(rune('0'+f.next))
	f.tokens[token] = userID
	return token, nil
}

func (f *fakeSessions) UserID(_ context.Context, token string) (int64, error) {
	id, ok := f.tokens[token]
	if !ok {
		return 0, errors.New("not found")
	}
	return id, nil
}

func setup(t *testing.T) (*Server, *fakeSessions, *testutil.FakeStore) {
	t.Helper()
	store := testutil.NewFakeStore()
	svc := backendsvc.NewService(store)
	sessions := newFakeSessions()
	return NewServer(svc, sessions), sessions, store
}

func authCtx(token string) context.Context {
	return metadata.NewIncomingContext(context.Background(), metadata.Pairs("authorization", "Bearer "+token))
}

func TestRegisterAndLogin(t *testing.T) {
	server, sessions, _ := setup(t)

	reg, err := server.Register(context.Background(), &pb.RegisterRequest{
		Email: "ivan@example.com", Password: "password123", FullName: "Иван",
	})
	if err != nil {
		t.Fatalf("Register: %v", err)
	}
	if reg.GetToken() == "" || reg.GetUserId() == 0 {
		t.Fatalf("bad auth response: %+v", reg)
	}

	login, err := server.Login(context.Background(), &pb.LoginRequest{
		Email: "ivan@example.com", Password: "password123",
	})
	if err != nil {
		t.Fatalf("Login: %v", err)
	}
	if login.GetUserId() != reg.GetUserId() {
		t.Error("login returned different user")
	}

	if _, err := server.Login(context.Background(), &pb.LoginRequest{
		Email: "ivan@example.com", Password: "wrong",
	}); err == nil {
		t.Error("expected error for wrong password")
	}
	_ = sessions
}

func TestCreateHive_RequiresAuth(t *testing.T) {
	server, _, _ := setup(t)
	if _, err := server.CreateHive(context.Background(), &pb.CreateHiveRequest{Name: "Улей"}); err == nil {
		t.Error("expected unauthenticated error")
	}
}

func TestHiveFlow(t *testing.T) {
	server, _, _ := setup(t)
	reg, _ := server.Register(context.Background(), &pb.RegisterRequest{
		Email: "ivan@example.com", Password: "password123", FullName: "Иван",
	})
	ctx := authCtx(reg.GetToken())

	hive, err := server.CreateHive(ctx, &pb.CreateHiveRequest{Name: "Улей №1", Location: "Север"})
	if err != nil {
		t.Fatalf("CreateHive: %v", err)
	}
	if hive.GetId() == "" || !hive.GetIsActive() {
		t.Fatalf("bad hive: %+v", hive)
	}

	list, err := server.ListHives(ctx, &pb.ListHivesRequest{})
	if err != nil {
		t.Fatalf("ListHives: %v", err)
	}
	if len(list.GetHives()) != 1 {
		t.Fatalf("expected 1 hive, got %d", len(list.GetHives()))
	}

	cfg, err := server.GetHiveConfig(ctx, &pb.GetHiveConfigRequest{HiveId: hive.GetId()})
	if err != nil {
		t.Fatalf("GetHiveConfig: %v", err)
	}
	if cfg.GetTempMinC() != 30 || cfg.GetTempMaxC() != 36 {
		t.Errorf("unexpected default config: %+v", cfg)
	}

	updated, err := server.UpdateHiveConfig(ctx, &pb.UpdateHiveConfigRequest{
		HiveId: hive.GetId(), TempMinC: 31, TempMaxC: 35,
		HumidityMinPct: 55, HumidityMaxPct: 75, WeightDropKg: 1.5, SendIntervalSec: 120,
	})
	if err != nil {
		t.Fatalf("UpdateHiveConfig: %v", err)
	}
	if updated.GetTempMinC() != 31 {
		t.Errorf("config not updated: %+v", updated)
	}

	if _, err := server.UpdateHiveConfig(ctx, &pb.UpdateHiveConfigRequest{
		HiveId: hive.GetId(), TempMinC: 40, TempMaxC: 30,
		HumidityMinPct: 50, HumidityMaxPct: 80, WeightDropKg: 1, SendIntervalSec: 60,
	}); err == nil {
		t.Error("expected error for invalid config")
	}
}

func TestDeviceFlow(t *testing.T) {
	server, _, _ := setup(t)
	reg, _ := server.Register(context.Background(), &pb.RegisterRequest{
		Email: "ivan@example.com", Password: "password123", FullName: "Иван",
	})
	ctx := authCtx(reg.GetToken())

	hive, _ := server.CreateHive(ctx, &pb.CreateHiveRequest{Name: "Улей"})

	devResp, err := server.RegisterDevice(ctx, &pb.RegisterDeviceRequest{
		Serial: "SN-1", Token: "device-secret", Type: "combined",
	})
	if err != nil {
		t.Fatalf("RegisterDevice: %v", err)
	}
	if devResp.GetToken() != "device-secret" {
		t.Error("token not returned")
	}
	if devResp.GetDevice().GetStatus() != "pending" {
		t.Errorf("status = %q", devResp.GetDevice().GetStatus())
	}

	bound, err := server.BindDevice(ctx, &pb.BindDeviceRequest{
		DeviceId: devResp.GetDevice().GetId(), HiveId: hive.GetId(),
	})
	if err != nil {
		t.Fatalf("BindDevice: %v", err)
	}
	if bound.GetHiveId() != hive.GetId() || bound.GetStatus() != "active" {
		t.Errorf("bad bound device: %+v", bound)
	}

	devices, err := server.ListDevices(ctx, &pb.ListDevicesRequest{})
	if err != nil {
		t.Fatalf("ListDevices: %v", err)
	}
	if len(devices.GetDevices()) != 1 {
		t.Errorf("expected 1 device, got %d", len(devices.GetDevices()))
	}
}

func TestValidateDevice(t *testing.T) {
	server, _, store := setup(t)

	svc := backendsvc.NewService(store)
	u, _ := svc.RegisterUser(context.Background(), "ivan@example.com", "password123", "Иван")
	h, _ := svc.CreateHive(context.Background(), u.ID, "Улей", "")
	d, _, _ := svc.RegisterDevice(context.Background(), "SN-1", "tok-1", "combined")
	svc.BindDevice(context.Background(), u.ID, d.ID, h.ID)

	resp, err := server.ValidateDevice(context.Background(), &pb.ValidateDeviceRequest{Token: "tok-1"})
	if err != nil {
		t.Fatalf("ValidateDevice: %v", err)
	}
	if !resp.GetValid() || resp.GetHiveId() != h.ID.String() || resp.GetDeviceId() != d.ID.String() {
		t.Errorf("bad response: %+v", resp)
	}

	resp, err = server.ValidateDevice(context.Background(), &pb.ValidateDeviceRequest{Token: "bad"})
	if err != nil {
		t.Fatalf("ValidateDevice bad token: %v", err)
	}
	if resp.GetValid() {
		t.Error("expected valid=false")
	}
}

func TestGetDeviceConfig(t *testing.T) {
	server, _, store := setup(t)
	svc := backendsvc.NewService(store)
	u, _ := svc.RegisterUser(context.Background(), "ivan@example.com", "password123", "Иван")
	h, _ := svc.CreateHive(context.Background(), u.ID, "Улей", "")
	d, _, _ := svc.RegisterDevice(context.Background(), "SN-1", "tok-1", "combined")
	svc.BindDevice(context.Background(), u.ID, d.ID, h.ID)

	cfg, err := server.GetDeviceConfig(context.Background(), &pb.GetDeviceConfigRequest{DeviceId: d.ID.String()})
	if err != nil {
		t.Fatalf("GetDeviceConfig: %v", err)
	}
	if cfg.GetHiveId() != h.ID.String() {
		t.Errorf("unexpected config: %+v", cfg)
	}

	if _, err := server.GetDeviceConfig(context.Background(), &pb.GetDeviceConfigRequest{HiveId: h.ID.String()}); err != nil {
		t.Fatalf("GetDeviceConfig by hive: %v", err)
	}

	if _, err := server.GetDeviceConfig(context.Background(), &pb.GetDeviceConfigRequest{}); err == nil {
		t.Error("expected error for empty request")
	}

	if _, err := server.GetDeviceConfig(context.Background(), &pb.GetDeviceConfigRequest{DeviceId: uuid.NewString()}); err == nil {
		t.Error("expected error for unknown device")
	}
}

func TestListAlerts(t *testing.T) {
	store := testutil.NewFakeStore()
	svc := backendsvc.NewService(store)
	sessions := newFakeSessions()

	u, _ := svc.RegisterUser(context.Background(), "ivan@example.com", "password123", "Иван")
	h, _ := svc.CreateHive(context.Background(), u.ID, "Улей", "")

	analytics := &testutil.FakeAnalytics{
		Alerts: []analyticspg.Alert{{
			HiveID: h.ID, Type: "temp_high", Severity: "warning",
			Message: "hot", Status: "new", CreatedAt: time.Now(),
		}},
	}
	svc.WithAnalytics(analytics, testutil.NewFakeSnapshots())
	server := NewServer(svc, sessions)

	token, _ := sessions.CreateSession(context.Background(), u.ID)
	resp, err := server.ListAlerts(authCtx(token), &pb.ListAlertsRequest{HiveId: h.ID.String(), Limit: 10})
	if err != nil {
		t.Fatalf("ListAlerts: %v", err)
	}
	if len(resp.GetAlerts()) != 1 || resp.GetAlerts()[0].GetType() != "temp_high" {
		t.Errorf("unexpected alerts: %+v", resp.GetAlerts())
	}

	if _, err := server.ListAlerts(authCtx(token), &pb.ListAlertsRequest{HiveId: "bad"}); err == nil {
		t.Error("expected error for invalid hive_id")
	}
}

func TestListDevices(t *testing.T) {
	server, _, _ := setup(t)
	reg, _ := server.Register(context.Background(), &pb.RegisterRequest{
		Email: "ivan@example.com", Password: "password123", FullName: "Иван",
	})
	ctx := authCtx(reg.GetToken())

	hive, _ := server.CreateHive(ctx, &pb.CreateHiveRequest{Name: "Улей"})
	devResp, _ := server.RegisterDevice(ctx, &pb.RegisterDeviceRequest{
		Serial: "SN-1", Token: "tok", Type: "weight",
	})
	server.BindDevice(ctx, &pb.BindDeviceRequest{
		DeviceId: devResp.GetDevice().GetId(), HiveId: hive.GetId(),
	})

	byHive, err := server.ListDevices(ctx, &pb.ListDevicesRequest{HiveId: hive.GetId()})
	if err != nil {
		t.Fatalf("ListDevices by hive: %v", err)
	}
	if len(byHive.GetDevices()) != 1 {
		t.Errorf("expected 1 device, got %d", len(byHive.GetDevices()))
	}

	all, err := server.ListDevices(ctx, &pb.ListDevicesRequest{})
	if err != nil {
		t.Fatalf("ListDevices all: %v", err)
	}
	if len(all.GetDevices()) != 1 {
		t.Errorf("expected 1 device, got %d", len(all.GetDevices()))
	}

	if _, err := server.ListDevices(ctx, &pb.ListDevicesRequest{HiveId: "bad"}); err == nil {
		t.Error("expected error for invalid hive_id")
	}
}

func TestDeviceAndHiveErrors(t *testing.T) {
	server, _, _ := setup(t)
	reg, _ := server.Register(context.Background(), &pb.RegisterRequest{
		Email: "ivan@example.com", Password: "password123", FullName: "Иван",
	})
	ctx := authCtx(reg.GetToken())

	if _, err := server.RegisterDevice(ctx, &pb.RegisterDeviceRequest{
		Serial: "SN", Token: "t", Type: "bogus",
	}); err == nil {
		t.Error("expected error for invalid device type")
	}

	if _, err := server.BindDevice(ctx, &pb.BindDeviceRequest{
		DeviceId: uuid.NewString(), HiveId: uuid.NewString(),
	}); err == nil {
		t.Error("expected error for unknown hive")
	}

	if _, err := server.GetHiveConfig(ctx, &pb.GetHiveConfigRequest{HiveId: uuid.NewString()}); err == nil {
		t.Error("expected error for unknown hive")
	}

	other, _ := server.Register(context.Background(), &pb.RegisterRequest{
		Email: "other@example.com", Password: "password123", FullName: "Пётр",
	})
	hive, _ := server.CreateHive(ctx, &pb.CreateHiveRequest{Name: "Улей"})
	if _, err := server.UpdateHiveConfig(authCtx(other.GetToken()), &pb.UpdateHiveConfigRequest{
		HiveId: hive.GetId(), TempMinC: 30, TempMaxC: 36,
		HumidityMinPct: 50, HumidityMaxPct: 80, WeightDropKg: 2, SendIntervalSec: 60,
	}); err == nil {
		t.Error("expected permission error for foreign hive")
	}
}

func TestAuthAndValidationEdges(t *testing.T) {
	server, _, _ := setup(t)
	reg, _ := server.Register(context.Background(), &pb.RegisterRequest{
		Email: "ivan@example.com", Password: "password123", FullName: "Иван",
	})
	ctx := authCtx(reg.GetToken())

	for name, call := range map[string]func() error{
		"GetHiveConfig": func() error {
			_, err := server.GetHiveConfig(ctx, &pb.GetHiveConfigRequest{HiveId: "bad"})
			return err
		},
		"BindDevice": func() error {
			_, err := server.BindDevice(ctx, &pb.BindDeviceRequest{DeviceId: "bad", HiveId: uuid.NewString()})
			return err
		},
		"GetHiveState": func() error {
			_, err := server.GetHiveState(ctx, &pb.GetHiveStateRequest{HiveId: "bad"})
			return err
		},
	} {
		if err := call(); err == nil {
			t.Errorf("%s: expected error for invalid uuid", name)
		}
	}

	for name, call := range map[string]func() error{
		"ListHives": func() error {
			_, err := server.ListHives(context.Background(), &pb.ListHivesRequest{})
			return err
		},
		"ListAlerts": func() error {
			_, err := server.ListAlerts(context.Background(), &pb.ListAlertsRequest{HiveId: uuid.NewString()})
			return err
		},
		"ListDevices": func() error {
			_, err := server.ListDevices(context.Background(), &pb.ListDevicesRequest{})
			return err
		},
	} {
		if err := call(); err == nil {
			t.Errorf("%s: expected unauthenticated error", name)
		}
	}

	list, err := server.ListHives(ctx, &pb.ListHivesRequest{})
	if err != nil || len(list.GetHives()) != 0 {
		t.Errorf("ListHives: %v %+v", err, list)
	}
}

func TestGetHiveState(t *testing.T) {
	store := testutil.NewFakeStore()
	svc := backendsvc.NewService(store).
		WithAnalytics(&testutil.FakeAnalytics{}, testutil.NewFakeSnapshots())
	sessions := newFakeSessions()
	server := NewServer(svc, sessions)

	u, _ := svc.RegisterUser(context.Background(), "ivan@example.com", "password123", "Иван")
	h, _ := svc.CreateHive(context.Background(), u.ID, "Улей", "")

	token, err := sessions.CreateSession(context.Background(), u.ID)
	if err != nil {
		t.Fatalf("CreateSession: %v", err)
	}
	state, err := server.GetHiveState(authCtx(token), &pb.GetHiveStateRequest{HiveId: h.ID.String()})
	if err != nil {
		t.Fatalf("GetHiveState: %v", err)
	}
	if state.GetHiveId() != h.ID.String() {
		t.Errorf("unexpected state: %+v", state)
	}
}
