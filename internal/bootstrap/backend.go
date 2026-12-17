package bootstrap

import (
	"context"
	"fmt"
	"log"

	"github.com/redis/go-redis/v9"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"

	"hivesense/config"
	"hivesense/internal/api/backendapi"
	"hivesense/internal/pb"
	"hivesense/internal/services/backendsvc"
	"hivesense/internal/storage/analyticspg"
	"hivesense/internal/storage/backendpg"
	"hivesense/internal/storage/sessionstore"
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

func DialBackendGRPC(addr string) (*grpc.ClientConn, pb.BackendServiceClient, error) {
	conn, err := grpc.NewClient(addr, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		return nil, nil, fmt.Errorf("dial backend grpc: %w", err)
	}
	return conn, pb.NewBackendServiceClient(conn), nil
}
