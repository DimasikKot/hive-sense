package main

import (
	"context"
	"flag"
	"log"
	"net/http"

	"github.com/redis/go-redis/v9"
	"github.com/segmentio/kafka-go"

	"hivesense/config"
	"hivesense/internal/backend/client"
	"hivesense/internal/gateway"
)

func main() {
	configPath := flag.String("config", "config/gateway.yaml", "path to config file")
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

	producer := &kafka.Writer{
		Addr:         kafka.TCP(cfg.KafkaBroker),
		Topic:        gateway.Topic,
		RequiredAcks: kafka.RequireAll,

		Balancer: &kafka.Hash{},
	}
	defer producer.Close()

	handler := gateway.NewHandler(backend, gateway.NewConfigCache(rdb), producer)

	mux := http.NewServeMux()
	mux.HandleFunc("/api/v1/telemetry", handler.Telemetry)
	mux.HandleFunc("/healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	})

	log.Printf("telemetry-gateway listening on %s", cfg.HTTPAddr)
	log.Fatal(http.ListenAndServe(cfg.HTTPAddr, mux))
}
