package sessionstore

import (
	"context"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"
)

func newTestStore(t *testing.T) (*Store, *miniredis.Miniredis) {
	t.Helper()
	mr := miniredis.RunT(t)
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	t.Cleanup(func() { rdb.Close() })
	return New(rdb), mr
}

func TestCreateAndGetSession(t *testing.T) {
	store, _ := newTestStore(t)
	ctx := context.Background()

	token, err := store.CreateSession(ctx, 42)
	if err != nil {
		t.Fatalf("CreateSession: %v", err)
	}
	if token == "" {
		t.Fatal("empty token")
	}

	id, err := store.UserID(ctx, token)
	if err != nil {
		t.Fatalf("UserID: %v", err)
	}
	if id != 42 {
		t.Errorf("user id = %d, want 42", id)
	}
}

func TestUserID_NotFound(t *testing.T) {
	store, _ := newTestStore(t)
	if _, err := store.UserID(context.Background(), "no-such-token"); err != ErrSessionNotFound {
		t.Errorf("got %v, want ErrSessionNotFound", err)
	}
}

func TestSessionTTL(t *testing.T) {
	store, mr := newTestStore(t)
	ctx := context.Background()

	token, err := store.CreateSession(ctx, 1)
	if err != nil {
		t.Fatalf("CreateSession: %v", err)
	}

	mr.FastForward(SessionTTL - time.Minute)
	if _, err := store.UserID(ctx, token); err != nil {
		t.Fatalf("session expired too early: %v", err)
	}

	mr.FastForward(2 * time.Minute)
	if _, err := store.UserID(ctx, token); err != ErrSessionNotFound {
		t.Errorf("got %v, want ErrSessionNotFound after TTL", err)
	}
}

func TestTokensAreUnique(t *testing.T) {
	store, _ := newTestStore(t)
	ctx := context.Background()

	t1, _ := store.CreateSession(ctx, 1)
	t2, _ := store.CreateSession(ctx, 1)
	if t1 == t2 {
		t.Error("tokens are not unique")
	}
}
