package backendsvc

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/google/uuid"
	"golang.org/x/crypto/bcrypt"

	"hivesense/internal/backend/storage/backendpg"
	"hivesense/internal/models"
)

type Store interface {
	CreateUser(ctx context.Context, user models.User) (models.User, error)
	GetUserByEmail(ctx context.Context, email string) (models.User, error)
	GetUserByID(ctx context.Context, id int64) (models.User, error)

	CreateHive(ctx context.Context, hive models.Hive) (models.Hive, error)
	GetHive(ctx context.Context, id uuid.UUID) (models.Hive, error)
	ListHivesByUser(ctx context.Context, userID int64) ([]models.Hive, error)
	SetHiveActive(ctx context.Context, id uuid.UUID, active bool) error

	CreateDevice(ctx context.Context, device models.Device) (models.Device, error)
	GetDevice(ctx context.Context, id uuid.UUID) (models.Device, error)
	GetDeviceBySerial(ctx context.Context, serial string) (models.Device, error)
	GetDeviceByTokenHash(ctx context.Context, tokenHash string) (models.Device, error)
	ListDevicesByHive(ctx context.Context, hiveID uuid.UUID) ([]models.Device, error)
	BindDeviceToHive(ctx context.Context, deviceID, hiveID uuid.UUID) (models.Device, error)
	UpdateDeviceLastSeen(ctx context.Context, id uuid.UUID, seenAt time.Time) error

	GetHiveConfig(ctx context.Context, hiveID uuid.UUID) (models.HiveConfig, error)
	UpsertHiveConfig(ctx context.Context, config models.HiveConfig) (models.HiveConfig, error)
}

var (
	ErrInvalidEmail       = errors.New("invalid email")
	ErrWeakPassword       = errors.New("password must be at least 8 characters")
	ErrEmailTaken         = errors.New("email already registered")
	ErrInvalidCredentials = errors.New("invalid credentials")
	ErrHiveNotFound       = errors.New("hive not found")
	ErrDeviceNotFound     = errors.New("device not found")
	ErrNotOwner           = errors.New("hive does not belong to user")
	ErrInvalidConfig      = errors.New("invalid hive config")
	ErrInvalidDeviceType  = errors.New("invalid device type")
)

var emailRe = regexp.MustCompile(`^[^@\s]+@[^@\s]+\.[^@\s]+$`)

type Service struct {
	store     Store
	analytics AnalyticsReader
	snapshots SnapshotCache
}

func NewService(store Store) *Service {
	return &Service{store: store}
}

func (s *Service) WithAnalytics(analytics AnalyticsReader, snapshots SnapshotCache) *Service {
	s.analytics = analytics
	s.snapshots = snapshots
	return s
}

func HashPassword(password string) (string, error) {
	if len(password) < 8 {
		return "", ErrWeakPassword
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return "", fmt.Errorf("hash password: %w", err)
	}
	return string(hash), nil
}

func CheckPassword(hash, password string) bool {
	return bcrypt.CompareHashAndPassword([]byte(hash), []byte(password)) == nil
}

func HashToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

func validEmail(email string) bool {
	return len(email) <= 255 && emailRe.MatchString(email)
}

func validDeviceType(t string) bool {
	switch t {
	case models.DeviceTypeCombined, models.DeviceTypeMicroclimate,
		models.DeviceTypeWeight, models.DeviceTypeAcoustic:
		return true
	}
	return false
}

func (s *Service) RegisterUser(ctx context.Context, email, password, fullName string) (models.User, error) {
	email = strings.ToLower(strings.TrimSpace(email))
	if !validEmail(email) {
		return models.User{}, ErrInvalidEmail
	}
	if strings.TrimSpace(fullName) == "" {
		return models.User{}, fmt.Errorf("full name is required")
	}
	hash, err := HashPassword(password)
	if err != nil {
		return models.User{}, err
	}
	user, err := s.store.CreateUser(ctx, models.User{
		Email:        email,
		PasswordHash: hash,
		FullName:     strings.TrimSpace(fullName),
	})
	if err != nil {
		return models.User{}, fmt.Errorf("create user: %w", err)
	}
	return user, nil
}

func (s *Service) LoginUser(ctx context.Context, email, password string) (models.User, error) {
	email = strings.ToLower(strings.TrimSpace(email))
	user, err := s.store.GetUserByEmail(ctx, email)
	if err != nil {
		return models.User{}, ErrInvalidCredentials
	}
	if !CheckPassword(user.PasswordHash, password) {
		return models.User{}, ErrInvalidCredentials
	}
	return user, nil
}

func (s *Service) CreateHive(ctx context.Context, userID int64, name, location string) (models.Hive, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return models.Hive{}, fmt.Errorf("hive name is required")
	}
	return s.store.CreateHive(ctx, models.Hive{
		UserID:   userID,
		Name:     name,
		Location: strings.TrimSpace(location),
		IsActive: true,
	})
}

func (s *Service) ListHives(ctx context.Context, userID int64) ([]models.Hive, error) {
	return s.store.ListHivesByUser(ctx, userID)
}

func (s *Service) RegisterDevice(ctx context.Context, serial, token, deviceType string) (models.Device, string, error) {
	serial = strings.TrimSpace(serial)
	token = strings.TrimSpace(token)
	if serial == "" || token == "" {
		return models.Device{}, "", fmt.Errorf("serial and token are required")
	}
	if !validDeviceType(deviceType) {
		return models.Device{}, "", ErrInvalidDeviceType
	}
	device, err := s.store.CreateDevice(ctx, models.Device{
		Serial:    serial,
		TokenHash: HashToken(token),
		Type:      deviceType,
		Status:    models.DeviceStatusPending,
	})
	if err != nil {
		return models.Device{}, "", fmt.Errorf("create device: %w", err)
	}
	return device, token, nil
}

func (s *Service) BindDevice(ctx context.Context, userID int64, deviceID, hiveID uuid.UUID) (models.Device, error) {
	hive, err := s.store.GetHive(ctx, hiveID)
	if err != nil {
		return models.Device{}, ErrHiveNotFound
	}
	if hive.UserID != userID {
		return models.Device{}, ErrNotOwner
	}
	device, err := s.store.BindDeviceToHive(ctx, deviceID, hiveID)
	if err != nil {
		if errors.Is(err, backendpg.ErrNotFound) {
			return models.Device{}, ErrDeviceNotFound
		}
		return models.Device{}, fmt.Errorf("bind device: %w", err)
	}
	return device, nil
}

func (s *Service) GetHiveConfig(ctx context.Context, userID int64, hiveID uuid.UUID) (models.HiveConfig, error) {
	if err := s.checkHiveOwner(ctx, userID, hiveID); err != nil {
		return models.HiveConfig{}, err
	}
	return s.store.GetHiveConfig(ctx, hiveID)
}

func (s *Service) UpdateHiveConfig(ctx context.Context, userID int64, config models.HiveConfig) (models.HiveConfig, error) {
	if err := s.checkHiveOwner(ctx, userID, config.HiveID); err != nil {
		return models.HiveConfig{}, err
	}
	if err := validateHiveConfig(config); err != nil {
		return models.HiveConfig{}, err
	}
	return s.store.UpsertHiveConfig(ctx, config)
}

func (s *Service) checkHiveOwner(ctx context.Context, userID int64, hiveID uuid.UUID) error {
	hive, err := s.store.GetHive(ctx, hiveID)
	if err != nil {
		return ErrHiveNotFound
	}
	if hive.UserID != userID {
		return ErrNotOwner
	}
	return nil
}

func validateHiveConfig(c models.HiveConfig) error {
	if c.TempMinC < -20 || c.TempMinC > 50 {
		return fmt.Errorf("%w: temp_min_c out of range [-20, 50]", ErrInvalidConfig)
	}
	if c.TempMaxC < -20 || c.TempMaxC > 60 {
		return fmt.Errorf("%w: temp_max_c out of range [-20, 60]", ErrInvalidConfig)
	}
	if c.TempMinC >= c.TempMaxC {
		return fmt.Errorf("%w: temp_min_c must be less than temp_max_c", ErrInvalidConfig)
	}
	if c.HumidityMinPct < 0 || c.HumidityMinPct > 100 ||
		c.HumidityMaxPct < 0 || c.HumidityMaxPct > 100 {
		return fmt.Errorf("%w: humidity must be in [0, 100]", ErrInvalidConfig)
	}
	if c.HumidityMinPct >= c.HumidityMaxPct {
		return fmt.Errorf("%w: humidity_min_pct must be less than humidity_max_pct", ErrInvalidConfig)
	}
	if c.WeightDropKg < 0 || c.WeightDropKg > 50 {
		return fmt.Errorf("%w: weight_drop_kg out of range [0, 50]", ErrInvalidConfig)
	}
	if c.SendIntervalSec < 10 || c.SendIntervalSec > 86400 {
		return fmt.Errorf("%w: send_interval_sec out of range [10, 86400]", ErrInvalidConfig)
	}
	return nil
}

func (s *Service) ValidateDeviceToken(ctx context.Context, token string) (uuid.UUID, uuid.UUID, error) {
	device, err := s.store.GetDeviceByTokenHash(ctx, HashToken(strings.TrimSpace(token)))
	if err != nil {
		return uuid.Nil, uuid.Nil, ErrDeviceNotFound
	}
	if device.Status == models.DeviceStatusBlocked {
		return uuid.Nil, uuid.Nil, ErrDeviceNotFound
	}
	if device.HiveID == nil {
		return uuid.Nil, device.ID, nil
	}
	hive, err := s.store.GetHive(ctx, *device.HiveID)
	if err != nil || !hive.IsActive {
		return uuid.Nil, device.ID, ErrDeviceNotFound
	}
	return *device.HiveID, device.ID, nil
}

func (s *Service) TouchDevice(ctx context.Context, deviceID uuid.UUID) {
	_ = s.store.UpdateDeviceLastSeen(ctx, deviceID, time.Now())
}
