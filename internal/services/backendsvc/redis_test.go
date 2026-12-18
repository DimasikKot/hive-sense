package backendsvc

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"

	"hivesense/internal/models"
)

func newTestSnapshotCache(t *testing.T) *RedisSnapshotCache {
	t.Helper()
	mr := miniredis.RunT(t)
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	t.Cleanup(func() { rdb.Close() })
	return NewRedisSnapshotCache(rdb)
}

func TestSnapshotCache_MissAndSet(t *testing.T) {
	cache := newTestSnapshotCache(t)
	ctx := context.Background()
	hiveID := uuid.New()

	if _, err := cache.GetSnapshot(ctx, hiveID); err != ErrSnapshotMiss {
		t.Fatalf("got %v, want ErrSnapshotMiss", err)
	}

	temp := 34.5
	snap := models.HiveSnapshot{
		HiveID:       hiveID,
		TemperatureC: &temp,
		UpdatedAt:    time.Now(),
	}
	if err := cache.SetSnapshot(ctx, snap, SnapshotTTL); err != nil {
		t.Fatalf("SetSnapshot: %v", err)
	}

	got, err := cache.GetSnapshot(ctx, hiveID)
	if err != nil {
		t.Fatalf("GetSnapshot: %v", err)
	}
	if got.TemperatureC == nil || *got.TemperatureC != 34.5 {
		t.Errorf("unexpected snapshot: %+v", got)
	}
}

func TestSnapshotCache_TTL(t *testing.T) {
	mr := miniredis.RunT(t)
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	t.Cleanup(func() { rdb.Close() })
	cache := NewRedisSnapshotCache(rdb)
	ctx := context.Background()

	snap := models.HiveSnapshot{HiveID: uuid.New(), UpdatedAt: time.Now()}
	if err := cache.SetSnapshot(ctx, snap, time.Minute); err != nil {
		t.Fatal(err)
	}
	mr.FastForward(2 * time.Minute)
	if _, err := cache.GetSnapshot(ctx, snap.HiveID); err != ErrSnapshotMiss {
		t.Errorf("got %v, want ErrSnapshotMiss after TTL", err)
	}
}

func TestSnapshotKeyFormat(t *testing.T) {
	id := uuid.New()
	key := snapshotKey(id)
	var decoded map[string]any
	if err := json.Unmarshal([]byte(`{"k":"`+key+`"}`), &decoded); err != nil {
		t.Fatal(err)
	}
	if key != "STATE:"+id.String() {
		t.Errorf("key = %q", key)
	}
}
