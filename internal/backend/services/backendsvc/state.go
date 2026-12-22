package backendsvc

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"

	"hivesense/internal/analytics/storage/analyticspg"
	"hivesense/internal/models"
)

const SnapshotTTL = 60 * time.Second

type AnalyticsReader interface {
	LatestMetrics(ctx context.Context, hiveID uuid.UUID, limit int) ([]analyticspg.MetricPoint, error)
	ListAlertsByHive(ctx context.Context, hiveID uuid.UUID, limit int) ([]analyticspg.Alert, error)
}

type SnapshotCache interface {
	GetSnapshot(ctx context.Context, hiveID uuid.UUID) (models.HiveSnapshot, error)
	SetSnapshot(ctx context.Context, snap models.HiveSnapshot, ttl time.Duration) error
}

var ErrSnapshotMiss = models.ErrSnapshotMiss

type RedisSnapshotCache struct {
	rdb *redis.Client
}

func NewRedisSnapshotCache(rdb *redis.Client) *RedisSnapshotCache {
	return &RedisSnapshotCache{rdb: rdb}
}

func snapshotKey(hiveID uuid.UUID) string {
	return "STATE:" + hiveID.String()
}

func (c *RedisSnapshotCache) GetSnapshot(ctx context.Context, hiveID uuid.UUID) (models.HiveSnapshot, error) {
	raw, err := c.rdb.Get(ctx, snapshotKey(hiveID)).Result()
	if errors.Is(err, redis.Nil) {
		return models.HiveSnapshot{}, ErrSnapshotMiss
	}
	if err != nil {
		return models.HiveSnapshot{}, fmt.Errorf("redis get snapshot: %w", err)
	}
	var snap models.HiveSnapshot
	if err := json.Unmarshal([]byte(raw), &snap); err != nil {
		return models.HiveSnapshot{}, fmt.Errorf("unmarshal snapshot: %w", err)
	}
	return snap, nil
}

func (c *RedisSnapshotCache) SetSnapshot(ctx context.Context, snap models.HiveSnapshot, ttl time.Duration) error {
	raw, err := json.Marshal(snap)
	if err != nil {
		return fmt.Errorf("marshal snapshot: %w", err)
	}
	if err := c.rdb.Set(ctx, snapshotKey(snap.HiveID), raw, ttl).Err(); err != nil {
		return fmt.Errorf("redis set snapshot: %w", err)
	}
	return nil
}

func (s *Service) ListAlerts(ctx context.Context, userID int64, hiveID uuid.UUID, limit int) ([]analyticspg.Alert, error) {
	if s.analytics == nil {
		return nil, fmt.Errorf("analytics store is not configured")
	}
	if err := s.checkHiveOwner(ctx, userID, hiveID); err != nil {
		return nil, err
	}
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	return s.analytics.ListAlertsByHive(ctx, hiveID, limit)
}

func (s *Service) GetHiveState(ctx context.Context, userID int64, hiveID uuid.UUID) (models.HiveSnapshot, error) {
	if s.analytics == nil || s.snapshots == nil {
		return models.HiveSnapshot{}, fmt.Errorf("analytics store or cache is not configured")
	}
	if err := s.checkHiveOwner(ctx, userID, hiveID); err != nil {
		return models.HiveSnapshot{}, err
	}

	if snap, err := s.snapshots.GetSnapshot(ctx, hiveID); err == nil {
		return snap, nil
	} else if !errors.Is(err, ErrSnapshotMiss) {
		return models.HiveSnapshot{}, err
	}

	points, err := s.analytics.LatestMetrics(ctx, hiveID, 1)
	if err != nil {
		return models.HiveSnapshot{}, fmt.Errorf("latest metrics: %w", err)
	}

	snap := models.HiveSnapshot{HiveID: hiveID, UpdatedAt: time.Now()}
	if len(points) > 0 {
		latest := points[0]
		snap.TemperatureC = latest.Temperature
		snap.HumidityPct = latest.Humidity
		snap.WeightKg = latest.WeightKg
		if !latest.Ts.IsZero() {
			snap.UpdatedAt = latest.Ts
		}
	}

	_ = s.snapshots.SetSnapshot(ctx, snap, SnapshotTTL)
	return snap, nil
}
