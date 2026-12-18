package gateway

import (
	"context"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"
)

func newTestCache(t *testing.T) (*ConfigCache, *miniredis.Miniredis) {
	t.Helper()
	mr := miniredis.RunT(t)
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	t.Cleanup(func() { rdb.Close() })
	return NewConfigCache(rdb), mr
}

func TestDeviceAuthCache(t *testing.T) {
	cache, _ := newTestCache(t)
	ctx := context.Background()

	auth := DeviceAuth{DeviceID: "dev-1", HiveID: "hive-1", DeviceType: "combined"}
	if err := cache.SetDeviceAuth(ctx, "tok-1", auth); err != nil {
		t.Fatalf("SetDeviceAuth: %v", err)
	}
	got, err := cache.GetDeviceAuth(ctx, "tok-1")
	if err != nil {
		t.Fatalf("GetDeviceAuth: %v", err)
	}
	if got != auth {
		t.Errorf("got %+v, want %+v", got, auth)
	}

	if _, err := cache.GetDeviceAuth(ctx, "tok-2"); err != ErrCacheMiss {
		t.Errorf("got %v, want ErrCacheMiss", err)
	}
}

func TestConfigCache(t *testing.T) {
	cache, _ := newTestCache(t)
	ctx := context.Background()

	cfg := HiveConfigJSON{HiveID: "hive-1", TempMinC: 30, TempMaxC: 36, SendIntervalSec: 300}
	if err := cache.SetConfig(ctx, "dev-1", cfg); err != nil {
		t.Fatalf("SetConfig: %v", err)
	}
	got, err := cache.GetConfig(ctx, "dev-1")
	if err != nil {
		t.Fatalf("GetConfig: %v", err)
	}
	if got.TempMaxC != 36 || got.SendIntervalSec != 300 {
		t.Errorf("got %+v", got)
	}

	if _, err := cache.GetConfig(ctx, "dev-2"); err != ErrCacheMiss {
		t.Errorf("got %v, want ErrCacheMiss", err)
	}
}

func TestCacheTTL(t *testing.T) {
	cache, mr := newTestCache(t)
	ctx := context.Background()

	auth := DeviceAuth{DeviceID: "d", HiveID: "h"}
	if err := cache.SetDeviceAuth(ctx, "tok", auth); err != nil {
		t.Fatal(err)
	}
	mr.FastForward(CacheTTL + time.Minute)
	if _, err := cache.GetDeviceAuth(ctx, "tok"); err != ErrCacheMiss {
		t.Errorf("got %v, want ErrCacheMiss after TTL", err)
	}
}

func TestHashToken(t *testing.T) {
	if HashToken("abc") == HashToken("abd") {
		t.Error("hash collision")
	}
	if HashToken("abc") == "abc" {
		t.Error("hash equals plaintext")
	}
}
