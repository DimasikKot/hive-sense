package backendsvc

import (
	"context"

	"github.com/google/uuid"

	"hivesense/internal/models"
)

func (s *Service) CheckHiveOwner(ctx context.Context, userID int64, hiveID uuid.UUID) error {
	return s.checkHiveOwner(ctx, userID, hiveID)
}

func (s *Service) DeviceByID(ctx context.Context, id uuid.UUID) (models.Device, error) {
	return s.store.GetDevice(ctx, id)
}

func (s *Service) HiveConfigByID(ctx context.Context, hiveID uuid.UUID) (models.HiveConfig, error) {
	return s.store.GetHiveConfig(ctx, hiveID)
}

func (s *Service) DevicesByHive(ctx context.Context, hiveID uuid.UUID) ([]models.Device, error) {
	return s.store.ListDevicesByHive(ctx, hiveID)
}

func (s *Service) DevicesByUser(ctx context.Context, userID int64) ([]models.Device, error) {
	hives, err := s.store.ListHivesByUser(ctx, userID)
	if err != nil {
		return nil, err
	}
	var out []models.Device
	for _, h := range hives {
		devices, err := s.store.ListDevicesByHive(ctx, h.ID)
		if err != nil {
			return nil, err
		}
		out = append(out, devices...)
	}
	return out, nil
}
