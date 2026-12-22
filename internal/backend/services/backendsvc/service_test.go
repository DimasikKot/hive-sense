package backendsvc

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/google/uuid"

	"hivesense/internal/models"
	"hivesense/internal/testutil"
)

var ctx = context.Background()

func newService(t *testing.T) (*Service, *testutil.FakeStore) {
	t.Helper()
	store := testutil.NewFakeStore()
	return NewService(store), store
}

func mustUser(t *testing.T, s *Service, email string) models.User {
	t.Helper()
	u, err := s.RegisterUser(ctx, email, "password123", "Иван Пасечников")
	if err != nil {
		t.Fatalf("RegisterUser: %v", err)
	}
	return u
}

func TestRegisterUser_Valid(t *testing.T) {
	s, _ := newService(t)
	u, err := s.RegisterUser(ctx, "  Ivan@Example.COM ", "password123", "Иван")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if u.Email != "ivan@example.com" {
		t.Errorf("email not normalized: %q", u.Email)
	}
	if u.ID == 0 {
		t.Error("user ID not assigned")
	}
	if u.PasswordHash == "password123" {
		t.Error("password stored in plaintext")
	}
}

func TestRegisterUser_InvalidEmail(t *testing.T) {
	s, _ := newService(t)
	for _, email := range []string{"", "not-an-email", "a@b", "@x.com", "a b@c.com"} {
		if _, err := s.RegisterUser(ctx, email, "password123", "Иван"); !errors.Is(err, ErrInvalidEmail) {
			t.Errorf("email %q: got %v, want ErrInvalidEmail", email, err)
		}
	}
}

func TestRegisterUser_WeakPassword(t *testing.T) {
	s, _ := newService(t)
	if _, err := s.RegisterUser(ctx, "ivan@example.com", "short", "Иван"); !errors.Is(err, ErrWeakPassword) {
		t.Errorf("got %v, want ErrWeakPassword", err)
	}
}

func TestRegisterUser_EmptyName(t *testing.T) {
	s, _ := newService(t)
	if _, err := s.RegisterUser(ctx, "ivan@example.com", "password123", "   "); err == nil {
		t.Error("expected error for empty full name")
	}
}

func TestLoginUser(t *testing.T) {
	s, _ := newService(t)
	mustUser(t, s, "ivan@example.com")

	u, err := s.LoginUser(ctx, "IVAN@example.com", "password123")
	if err != nil {
		t.Fatalf("login failed: %v", err)
	}
	if u.Email != "ivan@example.com" {
		t.Errorf("unexpected user: %q", u.Email)
	}

	if _, err := s.LoginUser(ctx, "ivan@example.com", "wrong-pass"); !errors.Is(err, ErrInvalidCredentials) {
		t.Errorf("wrong password: got %v, want ErrInvalidCredentials", err)
	}
	if _, err := s.LoginUser(ctx, "nobody@example.com", "password123"); !errors.Is(err, ErrInvalidCredentials) {
		t.Errorf("unknown email: got %v, want ErrInvalidCredentials", err)
	}
}

func TestCreateHive(t *testing.T) {
	s, store := newService(t)
	u := mustUser(t, s, "ivan@example.com")

	h, err := s.CreateHive(ctx, u.ID, "  Улей №1 ", "д. Северная")
	if err != nil {
		t.Fatalf("CreateHive: %v", err)
	}
	if h.Name != "Улей №1" || h.Location != "д. Северная" {
		t.Errorf("unexpected hive: %+v", h)
	}
	if !h.IsActive {
		t.Error("new hive should be active")
	}
	if h.ID == uuid.Nil {
		t.Error("hive ID not assigned")
	}

	cfg, err := store.GetHiveConfig(ctx, h.ID)
	if err != nil {
		t.Fatalf("default config missing: %v", err)
	}
	if cfg.TempMinC == 0 {
		t.Error("default config has zero thresholds")
	}

	if _, err := s.CreateHive(ctx, u.ID, "   ", ""); err == nil {
		t.Error("expected error for empty hive name")
	}
}

func TestListHives(t *testing.T) {
	s, _ := newService(t)
	u1 := mustUser(t, s, "one@example.com")
	u2 := mustUser(t, s, "two@example.com")
	s.CreateHive(ctx, u1.ID, "Улей 1", "")
	s.CreateHive(ctx, u1.ID, "Улей 2", "")
	s.CreateHive(ctx, u2.ID, "Чужой улей", "")

	hives, err := s.ListHives(ctx, u1.ID)
	if err != nil {
		t.Fatalf("ListHives: %v", err)
	}
	if len(hives) != 2 {
		t.Fatalf("expected 2 hives, got %d", len(hives))
	}
}

func TestRegisterDevice(t *testing.T) {
	s, _ := newService(t)

	d, token, err := s.RegisterDevice(ctx, "SN-001", "secret-token", models.DeviceTypeCombined)
	if err != nil {
		t.Fatalf("RegisterDevice: %v", err)
	}
	if d.Status != models.DeviceStatusPending {
		t.Errorf("status = %q, want pending", d.Status)
	}
	if d.HiveID != nil {
		t.Error("device should not be bound yet")
	}
	if token != "secret-token" {
		t.Error("token not returned")
	}

	if d.TokenHash == "secret-token" || strings.Contains(d.TokenHash, "secret") {
		t.Error("plaintext token stored")
	}

	if _, _, err := s.RegisterDevice(ctx, "SN-002", "t2", "unknown-type"); !errors.Is(err, ErrInvalidDeviceType) {
		t.Errorf("got %v, want ErrInvalidDeviceType", err)
	}
	if _, _, err := s.RegisterDevice(ctx, "", "t", models.DeviceTypeWeight); err == nil {
		t.Error("expected error for empty serial")
	}
}

func TestBindDevice(t *testing.T) {
	s, _ := newService(t)
	owner := mustUser(t, s, "owner@example.com")
	other := mustUser(t, s, "other@example.com")

	hive, _ := s.CreateHive(ctx, owner.ID, "Улей", "")
	d, _, _ := s.RegisterDevice(ctx, "SN-1", "tok1", models.DeviceTypeCombined)

	bound, err := s.BindDevice(ctx, owner.ID, d.ID, hive.ID)
	if err != nil {
		t.Fatalf("BindDevice: %v", err)
	}
	if bound.Status != models.DeviceStatusActive || bound.HiveID == nil || *bound.HiveID != hive.ID {
		t.Errorf("unexpected bound device: %+v", bound)
	}

	hive2, _ := s.CreateHive(ctx, owner.ID, "Улей 2", "")
	d2, _, _ := s.RegisterDevice(ctx, "SN-2", "tok2", models.DeviceTypeWeight)
	if _, err := s.BindDevice(ctx, other.ID, d2.ID, hive2.ID); !errors.Is(err, ErrNotOwner) {
		t.Errorf("got %v, want ErrNotOwner", err)
	}

	if _, err := s.BindDevice(ctx, owner.ID, d2.ID, uuid.New()); !errors.Is(err, ErrHiveNotFound) {
		t.Errorf("got %v, want ErrHiveNotFound", err)
	}

	if _, err := s.BindDevice(ctx, owner.ID, uuid.New(), hive.ID); !errors.Is(err, ErrDeviceNotFound) {
		t.Errorf("got %v, want ErrDeviceNotFound", err)
	}
}

func TestUpdateHiveConfig_Validation(t *testing.T) {
	s, _ := newService(t)
	u := mustUser(t, s, "ivan@example.com")
	h, _ := s.CreateHive(ctx, u.ID, "Улей", "")

	valid := models.HiveConfig{
		HiveID:          h.ID,
		TempMinC:        32,
		TempMaxC:        36,
		HumidityMinPct:  55,
		HumidityMaxPct:  75,
		WeightDropKg:    1.5,
		SendIntervalSec: 60,
	}
	updated, err := s.UpdateHiveConfig(ctx, u.ID, valid)
	if err != nil {
		t.Fatalf("UpdateHiveConfig: %v", err)
	}
	if updated.TempMinC != 32 {
		t.Errorf("config not saved: %+v", updated)
	}

	base := valid
	mutate := func(f func(*models.HiveConfig)) models.HiveConfig {
		c := base
		f(&c)
		return c
	}
	cases := []models.HiveConfig{
		mutate(func(c *models.HiveConfig) { c.TempMinC, c.TempMaxC = 40, 36 }),
		mutate(func(c *models.HiveConfig) { c.TempMinC = -30 }),
		mutate(func(c *models.HiveConfig) { c.HumidityMinPct, c.HumidityMaxPct = 80, 50 }),
		mutate(func(c *models.HiveConfig) { c.SendIntervalSec = 5 }),
		mutate(func(c *models.HiveConfig) { c.WeightDropKg = -1 }),
		mutate(func(c *models.HiveConfig) { c.HumidityMaxPct = 101 }),
	}
	for i, c := range cases {
		if _, err := s.UpdateHiveConfig(ctx, u.ID, c); !errors.Is(err, ErrInvalidConfig) {
			t.Errorf("case %d: got %v, want ErrInvalidConfig", i, err)
		}
	}

	other := mustUser(t, s, "other@example.com")
	if _, err := s.UpdateHiveConfig(ctx, other.ID, valid); !errors.Is(err, ErrNotOwner) {
		t.Errorf("got %v, want ErrNotOwner", err)
	}
}

func TestValidateDeviceToken(t *testing.T) {
	s, store := newService(t)
	u := mustUser(t, s, "ivan@example.com")
	h, _ := s.CreateHive(ctx, u.ID, "Улей", "")

	d1, _, _ := s.RegisterDevice(ctx, "SN-A", "tok-a", models.DeviceTypeCombined)
	hiveID, devID, err := s.ValidateDeviceToken(ctx, "tok-a")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if hiveID != uuid.Nil || devID != d1.ID {
		t.Errorf("expected unbound device, got hive=%v dev=%v", hiveID, devID)
	}

	s.BindDevice(ctx, u.ID, d1.ID, h.ID)
	hiveID, devID, err = s.ValidateDeviceToken(ctx, "tok-a")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if hiveID != h.ID || devID != d1.ID {
		t.Errorf("expected hive=%v dev=%v, got %v %v", h.ID, d1.ID, hiveID, devID)
	}

	if _, _, err := s.ValidateDeviceToken(ctx, "no-such-token"); !errors.Is(err, ErrDeviceNotFound) {
		t.Errorf("got %v, want ErrDeviceNotFound", err)
	}

	h2, _ := s.CreateHive(ctx, u.ID, "Улей 2", "")
	d2, _, _ := s.RegisterDevice(ctx, "SN-B", "tok-b", models.DeviceTypeWeight)
	s.BindDevice(ctx, u.ID, d2.ID, h2.ID)
	store.SetHiveActive(ctx, h2.ID, false)
	if _, _, err := s.ValidateDeviceToken(ctx, "tok-b"); !errors.Is(err, ErrDeviceNotFound) {
		t.Errorf("inactive hive: got %v, want ErrDeviceNotFound", err)
	}
}

func TestHashToken(t *testing.T) {
	if HashToken("abc") != HashToken("abc") {
		t.Error("hash not deterministic")
	}
	if HashToken("abc") == HashToken("abd") {
		t.Error("different tokens produce same hash")
	}
	if HashToken("abc") == "abc" {
		t.Error("hash equals plaintext")
	}
}
