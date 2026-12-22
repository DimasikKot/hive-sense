package client

import (
	"fmt"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"

	"hivesense/internal/pb"
)

func DialBackendGRPC(addr string) (*grpc.ClientConn, pb.BackendServiceClient, error) {
	conn, err := grpc.NewClient(addr, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		return nil, nil, fmt.Errorf("dial backend grpc: %w", err)
	}
	return conn, pb.NewBackendServiceClient(conn), nil
}
