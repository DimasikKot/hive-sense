package testutil

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/google/uuid"

	"hivesense/internal/analytics/storage/analyticspg"
	"hivesense/internal/backend/storage/backendpg"
	"hivesense/internal/models"
)

type FakeStore struct {
	mu       sync.Mutex
	Users    map[int64]models.User
	ByEmail  map[string]int64
	Hives    map[uuid.UUID]models.Hive
	Devices  map[uuid.UUID]models.Device
	Configs  map[uuid.UUID]models.HiveConfig
	NextUser int64
}

func NewFakeStore() *FakeStore {
	return &FakeStore{
		Users:   make(map[int64]models.User),
		ByEmail: make(map[string]int64),
		Hives:   make(map[uuid.UUID]models.Hive),
		Devices: make(map[uuid.UUID]models.Device),
		Configs: make(map[uuid.UUID]models.HiveConfig),
	}
}

func (f *FakeStore) CreateUser(_ context.Context, user models.User) (models.User, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if _, ok := f.ByEmail[user.Email]; ok {
		return models.User{}, fmt.Errorf("duplicate email: %w", backendpg.ErrNotFound)
	}
	f.NextUser++
	user.ID = f.NextUser
	user.CreatedAt = time.Now()
	f.Users[user.ID] = user
	f.ByEmail[user.Email] = user.ID
	return user, nil
}

func (f *FakeStore) GetUserByEmail(_ context.Context, email string) (models.User, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	id, ok := f.ByEmail[email]
	if !ok {
		return models.User{}, backendpg.ErrNotFound
	}
	return f.Users[id], nil
}

func (f *FakeStore) GetUserByID(_ context.Context, id int64) (models.User, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	u, ok := f.Users[id]
	if !ok {
		return models.User{}, backendpg.ErrNotFound
	}
	return u, nil
}

func (f *FakeStore) CreateHive(_ context.Context, hive models.Hive) (models.Hive, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if _, ok := f.Users[hive.UserID]; !ok {
		return models.Hive{}, backendpg.ErrNotFound
	}
	hive.ID = uuid.New()
	hive.CreatedAt = time.Now()
	f.Hives[hive.ID] = hive
	f.Configs[hive.ID] = models.HiveConfig{
		HiveID:          hive.ID,
		TempMinC:        30,
		TempMaxC:        36,
		HumidityMinPct:  50,
		HumidityMaxPct:  80,
		WeightDropKg:    2,
		SendIntervalSec: 300,
	}
	return hive, nil
}

func (f *FakeStore) GetHive(_ context.Context, id uuid.UUID) (models.Hive, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	h, ok := f.Hives[id]
	if !ok {
		return models.Hive{}, backendpg.ErrNotFound
	}
	return h, nil
}

func (f *FakeStore) ListHivesByUser(_ context.Context, userID int64) ([]models.Hive, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []models.Hive
	for _, h := range f.Hives {
		if h.UserID == userID {
			out = append(out, h)
		}
	}
	return out, nil
}

func (f *FakeStore) SetHiveActive(_ context.Context, id uuid.UUID, active bool) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	h, ok := f.Hives[id]
	if !ok {
		return backendpg.ErrNotFound
	}
	h.IsActive = active
	f.Hives[id] = h
	return nil
}

func (f *FakeStore) CreateDevice(_ context.Context, device models.Device) (models.Device, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, d := range f.Devices {
		if d.Serial == device.Serial || d.TokenHash == device.TokenHash {
			return models.Device{}, errors.New("duplicate device")
		}
	}
	device.ID = uuid.New()
	device.CreatedAt = time.Now()
	f.Devices[device.ID] = device
	return device, nil
}

func (f *FakeStore) GetDevice(_ context.Context, id uuid.UUID) (models.Device, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	d, ok := f.Devices[id]
	if !ok {
		return models.Device{}, backendpg.ErrNotFound
	}
	return d, nil
}

func (f *FakeStore) GetDeviceBySerial(_ context.Context, serial string) (models.Device, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, d := range f.Devices {
		if d.Serial == serial {
			return d, nil
		}
	}
	return models.Device{}, backendpg.ErrNotFound
}

func (f *FakeStore) GetDeviceByTokenHash(_ context.Context, tokenHash string) (models.Device, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, d := range f.Devices {
		if d.TokenHash == tokenHash {
			return d, nil
		}
	}
	return models.Device{}, backendpg.ErrNotFound
}

func (f *FakeStore) ListDevicesByHive(_ context.Context, hiveID uuid.UUID) ([]models.Device, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []models.Device
	for _, d := range f.Devices {
		if d.HiveID != nil && *d.HiveID == hiveID {
			out = append(out, d)
		}
	}
	return out, nil
}

func (f *FakeStore) BindDeviceToHive(_ context.Context, deviceID, hiveID uuid.UUID) (models.Device, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	d, ok := f.Devices[deviceID]
	if !ok {
		return models.Device{}, backendpg.ErrNotFound
	}
	h, ok := f.Hives[hiveID]
	if !ok {
		return models.Device{}, backendpg.ErrNotFound
	}
	if !h.IsActive {
		return models.Device{}, errors.New("hive is not active")
	}
	d.HiveID = &hiveID
	d.Status = models.DeviceStatusActive
	f.Devices[deviceID] = d
	return d, nil
}

func (f *FakeStore) UpdateDeviceLastSeen(_ context.Context, id uuid.UUID, seenAt time.Time) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	d, ok := f.Devices[id]
	if !ok {
		return backendpg.ErrNotFound
	}
	d.LastSeenAt = &seenAt
	f.Devices[id] = d
	return nil
}

func (f *FakeStore) GetHiveConfig(_ context.Context, hiveID uuid.UUID) (models.HiveConfig, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	c, ok := f.Configs[hiveID]
	if !ok {
		return models.HiveConfig{}, backendpg.ErrNotFound
	}
	return c, nil
}

func (f *FakeStore) UpsertHiveConfig(_ context.Context, config models.HiveConfig) (models.HiveConfig, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if _, ok := f.Hives[config.HiveID]; !ok {
		return models.HiveConfig{}, backendpg.ErrNotFound
	}
	config.UpdatedAt = time.Now()
	f.Configs[config.HiveID] = config
	return config, nil
}

type FakeAnalytics struct {
	Metrics []analyticspg.MetricPoint
	Alerts  []analyticspg.Alert
}

func (f *FakeAnalytics) LatestMetrics(_ context.Context, hiveID uuid.UUID, limit int) ([]analyticspg.MetricPoint, error) {
	var out []analyticspg.MetricPoint
	for i := len(f.Metrics) - 1; i >= 0 && len(out) < limit; i-- {
		if f.Metrics[i].HiveID == hiveID {
			out = append(out, f.Metrics[i])
		}
	}
	return out, nil
}

func (f *FakeAnalytics) ListAlertsByHive(_ context.Context, hiveID uuid.UUID, limit int) ([]analyticspg.Alert, error) {
	var out []analyticspg.Alert
	for i := len(f.Alerts) - 1; i >= 0 && len(out) < limit; i-- {
		if f.Alerts[i].HiveID == hiveID {
			out = append(out, f.Alerts[i])
		}
	}
	return out, nil
}

type FakeSnapshots struct {
	Data map[uuid.UUID]models.HiveSnapshot
	Miss error
}

func NewFakeSnapshots() *FakeSnapshots {
	return &FakeSnapshots{Data: make(map[uuid.UUID]models.HiveSnapshot)}
}

func (f *FakeSnapshots) GetSnapshot(_ context.Context, hiveID uuid.UUID) (models.HiveSnapshot, error) {
	if f.Miss != nil {
		return models.HiveSnapshot{}, f.Miss
	}
	snap, ok := f.Data[hiveID]
	if !ok {
		return models.HiveSnapshot{}, models.ErrSnapshotMiss
	}
	return snap, nil
}

func (f *FakeSnapshots) SetSnapshot(_ context.Context, snap models.HiveSnapshot, _ time.Duration) error {
	f.Data[snap.HiveID] = snap
	return nil
}
