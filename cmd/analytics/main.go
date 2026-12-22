package main

import (
	"context"
	"flag"
	"log"
	"os/signal"
	"syscall"

	"github.com/redis/go-redis/v9"

	"hivesense/config"
	"hivesense/internal/analytics"
	"hivesense/internal/analytics/storage/analyticspg"
	"hivesense/internal/backend/client"
)

func main() {
	configPath := flag.String("config", "config/analytics.yaml", "path to config file")
	flag.Parse()

	cfg, err := config.LoadConfig(*configPath)
	if err != nil {
		log.Fatalf("load config: %v", err)
	}

	conn, backend, err := client.DialBackendGRPC(cfg.BackendGRPCAddr)
	if err != nil {
		log.Fatalf("backend grpc: %v", err)
	}
	defer conn.Close()

	rdb := redis.NewClient(&redis.Options{Addr: cfg.RedisAddr})
	if err := rdb.Ping(context.Background()).Err(); err != nil {
		log.Fatalf("redis ping: %v", err)
	}

	analyticsDB, err := analyticspg.NewPGStorage(context.Background(), cfg.Database.DSN())
	if err != nil {
		log.Fatalf("analytics db init: %v", err)
	}
	defer analyticsDB.Close()

	svc := analytics.NewService(analyticsDB, analytics.NewConfigCache(rdb, backend))
	consumer := analytics.NewConsumer([]string{cfg.KafkaBroker}, analytics.Topic, svc)

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	consumer.Run(ctx)
}
