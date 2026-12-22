package bootstrap

import (
	"context"
	"log"

	"github.com/redis/go-redis/v9"

	"hivesense/config"
	"hivesense/internal/analytics/storage/analyticspg"
	"hivesense/internal/backend/api/backendapi"
	"hivesense/internal/backend/services/backendsvc"
	"hivesense/internal/backend/storage/backendpg"
	"hivesense/internal/backend/storage/sessionstore"
)

type BackendComponents struct {
	Service     *backendsvc.Service
	GRPCServer  *backendapi.Server
	Redis       *redis.Client
	BackendDB   *backendpg.PGstorage
	AnalyticsDB *analyticspg.PGstorage
}

func InitBackend(cfg *config.Config) *BackendComponents {
	ctx := context.Background()

	backendDB, err := backendpg.NewPGStorage(ctx, cfg.Database.DSN())
	if err != nil {
		log.Fatalf("backend db init: %v", err)
	}
	analyticsDB, err := analyticspg.NewPGStorage(ctx, cfg.AnalyticsDatabase.DSN())
	if err != nil {
		log.Fatalf("analytics db init: %v", err)
	}

	rdb := redis.NewClient(&redis.Options{Addr: cfg.RedisAddr})
	if err := rdb.Ping(ctx).Err(); err != nil {
		log.Fatalf("redis ping: %v", err)
	}

	svc := backendsvc.NewService(backendDB).
		WithAnalytics(analyticsDB, backendsvc.NewRedisSnapshotCache(rdb))
	sessions := sessionstore.New(rdb)
	server := backendapi.NewServer(svc, sessions)

	return &BackendComponents{
		Service:     svc,
		GRPCServer:  server,
		Redis:       rdb,
		BackendDB:   backendDB,
		AnalyticsDB: analyticsDB,
	}
}
