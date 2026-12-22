package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"

	"github.com/grpc-ecosystem/grpc-gateway/v2/runtime"
	httpSwagger "github.com/swaggo/http-swagger"
	"google.golang.org/grpc"

	"hivesense/config"
	"hivesense/internal/backend/bootstrap"
	"hivesense/internal/pb"
)

func main() {
	configPath := flag.String("config", "config/backend.yaml", "path to config file")
	flag.Parse()

	cfg, err := config.LoadConfig(*configPath)
	if err != nil {
		log.Fatalf("load config: %v", err)
	}

	comp := bootstrap.InitBackend(cfg)

	grpcServer := grpc.NewServer()
	pb.RegisterBackendServiceServer(grpcServer, comp.GRPCServer)

	lis, err := net.Listen("tcp", cfg.GRPCAddr)
	if err != nil {
		log.Fatalf("listen grpc %s: %v", cfg.GRPCAddr, err)
	}
	go func() {
		log.Printf("backend gRPC listening on %s", cfg.GRPCAddr)
		if err := grpcServer.Serve(lis); err != nil {
			log.Fatalf("grpc serve: %v", err)
		}
	}()

	ctx := context.Background()
	gatewayMux := runtime.NewServeMux()
	if err := pb.RegisterBackendServiceHandlerServer(ctx, gatewayMux, comp.GRPCServer); err != nil {
		log.Fatalf("register gateway: %v", err)
	}
	var handler http.Handler = gatewayMux

	swaggerPath := os.Getenv("SWAGGER_PATH")
	if swaggerPath == "" {
		swaggerPath = "docs/swagger/backend.swagger.json"
	}
	if _, err := os.Stat(swaggerPath); err != nil {
		log.Printf("swagger file %s not found, /docs disabled: %v", swaggerPath, err)
	} else {
		mux := http.NewServeMux()
		mux.Handle("/swagger.json", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			http.ServeFile(w, r, swaggerPath)
		}))
		mux.Handle("/docs/", httpSwagger.Handler(httpSwagger.URL("/swagger.json")))
		mux.Handle("/", gatewayMux)
		handler = mux
	}

	log.Printf("backend HTTP (dashboard) listening on %s", cfg.HTTPAddr)
	if err := http.ListenAndServe(cfg.HTTPAddr, handler); err != nil {
		log.Fatalf("http serve: %v", err)
	}
	fmt.Println("shutdown")
}
