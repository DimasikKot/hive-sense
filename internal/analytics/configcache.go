package analytics

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/redis/go-redis/v9"
	"google.golang.org/grpc"

	"hivesense/internal/pb"
)

const CacheTTL = 10 * time.Minute

var ErrCacheMiss = errors.New("cache miss")

type ConfigBackend interface {
	GetDeviceConfig(ctx context.Context, in *pb.GetDeviceConfigRequest, opts ...grpc.CallOption) (*pb.HiveConfig, error)
}

type ConfigCache struct {
	rdb     *redis.Client
	backend ConfigBackend
}

func NewConfigCache(rdb *redis.Client, backend ConfigBackend) *ConfigCache {
	return &ConfigCache{rdb: rdb, backend: backend}
}

func analyticsConfigKey(deviceID string) string {
	return "ANALYTICS_CONFIG:" + deviceID
}

func (c *ConfigCache) Get(ctx context.Context, deviceID string) (Config, error) {
	raw, err := c.rdb.Get(ctx, analyticsConfigKey(deviceID)).Result()
	if errors.Is(err, redis.Nil) {
		return Config{}, ErrCacheMiss
	}
	if err != nil {
		return Config{}, fmt.Errorf("redis get config: %w", err)
	}
	var cfg Config
	if err := json.Unmarshal([]byte(raw), &cfg); err != nil {
		return Config{}, fmt.Errorf("unmarshal config: %w", err)
	}
	return cfg, nil
}

func (c *ConfigCache) Set(ctx context.Context, deviceID string, cfg Config) error {
	raw, err := json.Marshal(cfg)
	if err != nil {
		return fmt.Errorf("marshal config: %w", err)
	}
	return c.rdb.Set(ctx, analyticsConfigKey(deviceID), raw, CacheTTL).Err()
}

func (c *ConfigCache) ResolveConfig(ctx context.Context, deviceID string) (Config, error) {
	if cfg, err := c.Get(ctx, deviceID); err == nil {
		return cfg, nil
	} else if !errors.Is(err, ErrCacheMiss) {
		return Config{}, err
	}

	resp, err := c.backend.GetDeviceConfig(ctx, &pb.GetDeviceConfigRequest{DeviceId: deviceID},
		grpc.WaitForReady(true))
	if err != nil {
		return Config{}, fmt.Errorf("get device config: %w", err)
	}
	cfg := Config{
		HiveID:          resp.GetHiveId(),
		TempMinC:        resp.GetTempMinC(),
		TempMaxC:        resp.GetTempMaxC(),
		HumidityMinPct:  resp.GetHumidityMinPct(),
		HumidityMaxPct:  resp.GetHumidityMaxPct(),
		WeightDropKg:    resp.GetWeightDropKg(),
		SendIntervalSec: int(resp.GetSendIntervalSec()),
	}

	_ = c.Set(ctx, deviceID, cfg)
	return cfg, nil
}
