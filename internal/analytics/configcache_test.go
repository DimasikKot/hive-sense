package analytics

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"
	"google.golang.org/grpc"

	"hivesense/internal/pb"
)

type fakeBackend struct {
	resp  *pb.HiveConfig
	err   error
	calls int
}

func (f *fakeBackend) GetDeviceConfig(_ context.Context, _ *pb.GetDeviceConfigRequest, _ ...grpc.CallOption) (*pb.HiveConfig, error) {
	f.calls++
	if f.err != nil {
		return nil, f.err
	}
	return f.resp, nil
}

func newTestConfigCache(t *testing.T, backend ConfigBackend) (*ConfigCache, *miniredis.Miniredis) {
	t.Helper()
	mr := miniredis.RunT(t)
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	t.Cleanup(func() { rdb.Close() })
	return NewConfigCache(rdb, backend), mr
}

func TestResolveConfig_CacheHit(t *testing.T) {
	backend := &fakeBackend{resp: &pb.HiveConfig{HiveId: "h1", TempMinC: 30, TempMaxC: 36}}
	cache, _ := newTestConfigCache(t, backend)
	ctx := context.Background()

	cfg, err := cache.ResolveConfig(ctx, "dev-1")
	if err != nil {
		t.Fatalf("ResolveConfig: %v", err)
	}
	if cfg.TempMaxC != 36 {
		t.Errorf("unexpected config: %+v", cfg)
	}
	if backend.calls != 1 {
		t.Errorf("expected 1 backend call, got %d", backend.calls)
	}

	if _, err := cache.ResolveConfig(ctx, "dev-1"); err != nil {
		t.Fatal(err)
	}
	if backend.calls != 1 {
		t.Errorf("cache miss caused extra backend call: %d", backend.calls)
	}
}

func TestResolveConfig_BackendError(t *testing.T) {
	backend := &fakeBackend{err: errors.New("backend down")}
	cache, _ := newTestConfigCache(t, backend)
	if _, err := cache.ResolveConfig(context.Background(), "dev-1"); err == nil {
		t.Error("expected error")
	}
}

func TestResolveConfig_TTL(t *testing.T) {
	backend := &fakeBackend{resp: &pb.HiveConfig{HiveId: "h1"}}
	cache, mr := newTestConfigCache(t, backend)
	ctx := context.Background()

	if _, err := cache.ResolveConfig(ctx, "dev-1"); err != nil {
		t.Fatal(err)
	}
	mr.FastForward(CacheTTL + time.Minute)
	if _, err := cache.ResolveConfig(ctx, "dev-1"); err != nil {
		t.Fatal(err)
	}
	if backend.calls != 2 {
		t.Errorf("expected refetch after TTL, calls=%d", backend.calls)
	}
}
