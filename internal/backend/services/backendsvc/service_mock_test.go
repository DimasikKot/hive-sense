package backendsvc

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/suite"

	"hivesense/internal/analytics/storage/analyticspg"
	"hivesense/internal/backend/services/backendsvc/mocks"
	"hivesense/internal/models"
)

type BackendServiceMockSuite struct {
	suite.Suite
	ctx       context.Context
	store     *mocks.MockStore
	analytics *mocks.MockAnalyticsReader
	snapshots *mocks.MockSnapshotCache
	svc       *Service
}

func (s *BackendServiceMockSuite) SetupTest() {
	s.ctx = context.Background()
	s.store = mocks.NewMockStore(s.T())
	s.analytics = mocks.NewMockAnalyticsReader(s.T())
	s.snapshots = mocks.NewMockSnapshotCache(s.T())
	s.svc = NewService(s.store).WithAnalytics(s.analytics, s.snapshots)
}

func (s *BackendServiceMockSuite) TestRegisterUser_Success() {
	want := models.User{ID: 1, Email: "vasya@mail.ru", FullName: "Vasya"}
	s.store.EXPECT().
		CreateUser(s.ctx, mock.MatchedBy(func(u models.User) bool {
			return u.Email == "vasya@mail.ru" && u.FullName == "Vasya" && u.PasswordHash != ""
		})).
		Return(want, nil)

	user, err := s.svc.RegisterUser(s.ctx, " Vasya@Mail.ru ", "password123", " Vasya ")

	s.Require().NoError(err)
	s.Equal(want, user)
}

func (s *BackendServiceMockSuite) TestRegisterUser_WeakPassword() {
	_, err := s.svc.RegisterUser(s.ctx, "vasya@mail.ru", "short", "Vasya")
	s.ErrorIs(err, ErrWeakPassword)
}

func (s *BackendServiceMockSuite) TestLoginUser_Success() {
	hash, err := HashPassword("password123")
	s.Require().NoError(err)
	want := models.User{ID: 1, Email: "vasya@mail.ru", PasswordHash: hash}

	s.store.EXPECT().GetUserByEmail(s.ctx, "vasya@mail.ru").Return(want, nil)

	user, err := s.svc.LoginUser(s.ctx, "Vasya@Mail.ru", "password123")

	s.Require().NoError(err)
	s.Equal(want.ID, user.ID)
}

func (s *BackendServiceMockSuite) TestLoginUser_WrongPassword() {
	hash, err := HashPassword("password123")
	s.Require().NoError(err)

	s.store.EXPECT().GetUserByEmail(s.ctx, "vasya@mail.ru").
		Return(models.User{Email: "vasya@mail.ru", PasswordHash: hash}, nil)

	_, err = s.svc.LoginUser(s.ctx, "vasya@mail.ru", "wrong-password")
	s.ErrorIs(err, ErrInvalidCredentials)
}

func (s *BackendServiceMockSuite) TestLoginUser_UserNotFound() {
	s.store.EXPECT().GetUserByEmail(s.ctx, "vasya@mail.ru").
		Return(models.User{}, errors.New("not found"))

	_, err := s.svc.LoginUser(s.ctx, "vasya@mail.ru", "password123")
	s.ErrorIs(err, ErrInvalidCredentials)
}

func (s *BackendServiceMockSuite) TestCreateHive_EmptyName() {
	_, err := s.svc.CreateHive(s.ctx, 1, "   ", "Msk")
	s.Error(err)
}

func (s *BackendServiceMockSuite) TestBindDevice_NotOwner() {
	hiveID := uuid.New()
	s.store.EXPECT().GetHive(s.ctx, hiveID).
		Return(models.Hive{ID: hiveID, UserID: 2}, nil)

	_, err := s.svc.BindDevice(s.ctx, 1, uuid.New(), hiveID)
	s.ErrorIs(err, ErrNotOwner)
}

func (s *BackendServiceMockSuite) TestBindDevice_Success() {
	hiveID, deviceID := uuid.New(), uuid.New()
	want := models.Device{ID: deviceID, HiveID: &hiveID, Status: models.DeviceStatusActive}

	s.store.EXPECT().GetHive(s.ctx, hiveID).Return(models.Hive{ID: hiveID, UserID: 1}, nil)
	s.store.EXPECT().BindDeviceToHive(s.ctx, deviceID, hiveID).Return(want, nil)

	device, err := s.svc.BindDevice(s.ctx, 1, deviceID, hiveID)

	s.Require().NoError(err)
	s.Equal(want, device)
}

func (s *BackendServiceMockSuite) TestGetHiveState_CacheHit() {
	hiveID := uuid.New()
	temp := 34.5
	want := models.HiveSnapshot{HiveID: hiveID, TemperatureC: &temp, UpdatedAt: time.Now()}

	s.store.EXPECT().GetHive(s.ctx, hiveID).Return(models.Hive{ID: hiveID, UserID: 1}, nil)
	s.snapshots.EXPECT().GetSnapshot(s.ctx, hiveID).Return(want, nil)

	snap, err := s.svc.GetHiveState(s.ctx, 1, hiveID)

	s.Require().NoError(err)
	s.Equal(want, snap)
}

func (s *BackendServiceMockSuite) TestGetHiveState_CacheMiss_FallbackToAnalytics() {
	hiveID, deviceID := uuid.New(), uuid.New()
	temp := 35.0
	weight := 28.5
	ts := time.Date(2026, 12, 19, 10, 0, 0, 0, time.UTC)

	s.store.EXPECT().GetHive(s.ctx, hiveID).Return(models.Hive{ID: hiveID, UserID: 1}, nil)
	s.snapshots.EXPECT().GetSnapshot(s.ctx, hiveID).Return(models.HiveSnapshot{}, ErrSnapshotMiss)
	s.analytics.EXPECT().LatestMetrics(s.ctx, hiveID, 1).Return([]analyticspg.MetricPoint{
		{HiveID: hiveID, DeviceID: deviceID, Ts: ts, Temperature: &temp, WeightKg: &weight},
	}, nil)
	s.snapshots.EXPECT().SetSnapshot(s.ctx, mock.MatchedBy(func(snap models.HiveSnapshot) bool {
		return snap.HiveID == hiveID && snap.TemperatureC != nil && *snap.TemperatureC == temp &&
			snap.UpdatedAt.Equal(ts)
	}), SnapshotTTL).Return(nil)

	snap, err := s.svc.GetHiveState(s.ctx, 1, hiveID)

	s.Require().NoError(err)
	s.Equal(hiveID, snap.HiveID)
	s.Require().NotNil(snap.TemperatureC)
	s.Equal(temp, *snap.TemperatureC)
	s.Equal(ts, snap.UpdatedAt)
}

func (s *BackendServiceMockSuite) TestGetHiveState_NotOwner() {
	hiveID := uuid.New()
	s.store.EXPECT().GetHive(s.ctx, hiveID).Return(models.Hive{ID: hiveID, UserID: 2}, nil)

	_, err := s.svc.GetHiveState(s.ctx, 1, hiveID)
	s.ErrorIs(err, ErrNotOwner)
}

func (s *BackendServiceMockSuite) TestUpdateHiveConfig_InvalidRange() {
	hiveID := uuid.New()
	cfg := models.HiveConfig{HiveID: hiveID, TempMinC: 40, TempMaxC: 30, SendIntervalSec: 60}

	s.store.EXPECT().GetHive(s.ctx, hiveID).Return(models.Hive{ID: hiveID, UserID: 1}, nil)

	_, err := s.svc.UpdateHiveConfig(s.ctx, 1, cfg)
	s.ErrorIs(err, ErrInvalidConfig)
}

func (s *BackendServiceMockSuite) TestUpdateHiveConfig_Success() {
	hiveID := uuid.New()
	cfg := models.HiveConfig{
		HiveID: hiveID, TempMinC: 30, TempMaxC: 36,
		HumidityMinPct: 50, HumidityMaxPct: 80,
		WeightDropKg: 2, SendIntervalSec: 300,
	}

	s.store.EXPECT().GetHive(s.ctx, hiveID).Return(models.Hive{ID: hiveID, UserID: 1}, nil)
	s.store.EXPECT().UpsertHiveConfig(s.ctx, cfg).Return(cfg, nil)

	got, err := s.svc.UpdateHiveConfig(s.ctx, 1, cfg)

	s.Require().NoError(err)
	s.Equal(cfg, got)
}

func (s *BackendServiceMockSuite) TestValidateDeviceToken_Success() {
	hiveID, deviceID := uuid.New(), uuid.New()

	s.store.EXPECT().GetDeviceByTokenHash(s.ctx, HashToken("tok-1")).
		Return(models.Device{ID: deviceID, HiveID: &hiveID, Status: models.DeviceStatusActive}, nil)
	s.store.EXPECT().GetHive(s.ctx, hiveID).Return(models.Hive{ID: hiveID, IsActive: true}, nil)

	gotHive, gotDevice, err := s.svc.ValidateDeviceToken(s.ctx, "tok-1")

	s.Require().NoError(err)
	s.Equal(hiveID, gotHive)
	s.Equal(deviceID, gotDevice)
}

func (s *BackendServiceMockSuite) TestValidateDeviceToken_UnknownToken() {
	s.store.EXPECT().GetDeviceByTokenHash(s.ctx, HashToken("bad")).
		Return(models.Device{}, assert.AnError)

	_, _, err := s.svc.ValidateDeviceToken(s.ctx, "bad")
	s.ErrorIs(err, ErrDeviceNotFound)
}

func TestBackendServiceMockSuite(t *testing.T) {
	suite.Run(t, new(BackendServiceMockSuite))
}
