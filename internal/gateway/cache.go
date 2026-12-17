package gateway

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/redis/go-redis/v9"
)

const CacheTTL = 10 * time.Minute

type DeviceAuth struct {
	DeviceID   string `json:"device_id"`
	HiveID     string `json:"hive_id"`
	DeviceType string `json:"device_type"`
}

type HiveConfigJSON struct {
	HiveID          string  `json:"hive_id"`
	TempMinC        float64 `json:"temp_min_c"`
	TempMaxC        float64 `json:"temp_max_c"`
	HumidityMinPct  float64 `json:"humidity_min_pct"`
	HumidityMaxPct  float64 `json:"humidity_max_pct"`
	WeightDropKg    float64 `json:"weight_drop_kg"`
	SendIntervalSec int     `json:"send_interval_sec"`
}

var ErrCacheMiss = errors.New("cache miss")

type ConfigCache struct {
	rdb *redis.Client
}

func NewConfigCache(rdb *redis.Client) *ConfigCache {
	return &ConfigCache{rdb: rdb}
}

func HashToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

func tokenKey(token string) string {
	return "TOKEN:" + HashToken(token)
}

func configKey(deviceID string) string {
	return "CONFIG:" + deviceID
}

func (c *ConfigCache) GetDeviceAuth(ctx context.Context, token string) (DeviceAuth, error) {
	raw, err := c.rdb.Get(ctx, tokenKey(token)).Result()
	if errors.Is(err, redis.Nil) {
		return DeviceAuth{}, ErrCacheMiss
	}
	if err != nil {
		return DeviceAuth{}, fmt.Errorf("redis get token: %w", err)
	}
	var auth DeviceAuth
	if err := json.Unmarshal([]byte(raw), &auth); err != nil {
		return DeviceAuth{}, fmt.Errorf("unmarshal device auth: %w", err)
	}
	return auth, nil
}

func (c *ConfigCache) SetDeviceAuth(ctx context.Context, token string, auth DeviceAuth) error {
	raw, err := json.Marshal(auth)
	if err != nil {
		return fmt.Errorf("marshal device auth: %w", err)
	}
	return c.rdb.Set(ctx, tokenKey(token), raw, CacheTTL).Err()
}

func (c *ConfigCache) GetConfig(ctx context.Context, deviceID string) (HiveConfigJSON, error) {
	raw, err := c.rdb.Get(ctx, configKey(deviceID)).Result()
	if errors.Is(err, redis.Nil) {
		return HiveConfigJSON{}, ErrCacheMiss
	}
	if err != nil {
		return HiveConfigJSON{}, fmt.Errorf("redis get config: %w", err)
	}
	var cfg HiveConfigJSON
	if err := json.Unmarshal([]byte(raw), &cfg); err != nil {
		return HiveConfigJSON{}, fmt.Errorf("unmarshal config: %w", err)
	}
	return cfg, nil
}

func (c *ConfigCache) SetConfig(ctx context.Context, deviceID string, cfg HiveConfigJSON) error {
	raw, err := json.Marshal(cfg)
	if err != nil {
		return fmt.Errorf("marshal config: %w", err)
	}
	return c.rdb.Set(ctx, configKey(deviceID), raw, CacheTTL).Err()
}
