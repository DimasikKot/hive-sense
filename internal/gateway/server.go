package gateway

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"time"

	"github.com/segmentio/kafka-go"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"hivesense/internal/pb"
)

type BackendClient interface {
	ValidateDevice(ctx context.Context, in *pb.ValidateDeviceRequest, opts ...grpc.CallOption) (*pb.ValidateDeviceResponse, error)
	GetDeviceConfig(ctx context.Context, in *pb.GetDeviceConfigRequest, opts ...grpc.CallOption) (*pb.HiveConfig, error)
}

type Cache interface {
	GetDeviceAuth(ctx context.Context, token string) (DeviceAuth, error)
	SetDeviceAuth(ctx context.Context, token string, auth DeviceAuth) error
	GetConfig(ctx context.Context, deviceID string) (HiveConfigJSON, error)
	SetConfig(ctx context.Context, deviceID string, cfg HiveConfigJSON) error
}

type Handler struct {
	backend  BackendClient
	cache    Cache
	producer Producer
}

func NewHandler(backend BackendClient, cache Cache, producer Producer) *Handler {
	return &Handler{backend: backend, cache: cache, producer: producer}
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, code int, msg string) {
	writeJSON(w, code, map[string]string{"error": msg})
}

func (h *Handler) Telemetry(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	var req TelemetryRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10)).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid json body")
		return
	}
	if req.Token == "" {
		writeError(w, http.StatusUnauthorized, "missing device token")
		return
	}
	if req.Timestamp != "" {
		if _, err := time.Parse(time.RFC3339, req.Timestamp); err != nil {
			writeError(w, http.StatusBadRequest, "timestamp must be RFC3339")
			return
		}
	}

	auth, err := h.resolveDeviceAuth(r.Context(), req.Token)
	if err != nil {
		writeError(w, authErrorCode(err), err.Error())
		return
	}
	if auth.HiveID == "" {

		writeError(w, http.StatusForbidden, "device is not bound to a hive")
		return
	}

	cfg, err := h.resolveConfig(r.Context(), auth.DeviceID)
	if err != nil {
		log.Printf("get device config: %v", err)
		writeError(w, http.StatusBadGateway, "backend unavailable")
		return
	}
	_ = cfg

	msg := toKafkaMessage(req, auth)
	payload, err := json.Marshal(msg)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "encode event")
		return
	}

	if err := h.producer.WriteMessages(r.Context(), kafka.Message{
		Key:   []byte(msg.HiveID),
		Value: payload,
	}); err != nil {

		log.Printf("kafka write: %v", err)
		writeError(w, http.StatusServiceUnavailable, "telemetry queue unavailable")
		return
	}

	writeJSON(w, http.StatusAccepted, map[string]string{"status": "accepted"})
}

func (h *Handler) resolveDeviceAuth(ctx context.Context, token string) (DeviceAuth, error) {
	if auth, err := h.cache.GetDeviceAuth(ctx, token); err == nil {
		return auth, nil
	} else if !errors.Is(err, ErrCacheMiss) {
		return DeviceAuth{}, fmt.Errorf("cache read: %w", err)
	}

	resp, err := h.backend.ValidateDevice(ctx, &pb.ValidateDeviceRequest{Token: token})
	if err != nil {
		return DeviceAuth{}, fmt.Errorf("validate device: %w", err)
	}
	auth := DeviceAuth{
		DeviceID:   resp.GetDeviceId(),
		HiveID:     resp.GetHiveId(),
		DeviceType: resp.GetDeviceType(),
	}
	if !resp.GetValid() {
		return auth, errDeviceInvalid
	}

	_ = h.cache.SetDeviceAuth(ctx, token, auth)
	return auth, nil
}

func (h *Handler) resolveConfig(ctx context.Context, deviceID string) (HiveConfigJSON, error) {
	if cfg, err := h.cache.GetConfig(ctx, deviceID); err == nil {
		return cfg, nil
	} else if !errors.Is(err, ErrCacheMiss) {
		return HiveConfigJSON{}, fmt.Errorf("cache read: %w", err)
	}

	resp, err := h.backend.GetDeviceConfig(ctx, &pb.GetDeviceConfigRequest{DeviceId: deviceID})
	if err != nil {
		return HiveConfigJSON{}, err
	}
	cfg := HiveConfigJSON{
		HiveID:          resp.GetHiveId(),
		TempMinC:        resp.GetTempMinC(),
		TempMaxC:        resp.GetTempMaxC(),
		HumidityMinPct:  resp.GetHumidityMinPct(),
		HumidityMaxPct:  resp.GetHumidityMaxPct(),
		WeightDropKg:    resp.GetWeightDropKg(),
		SendIntervalSec: int(resp.GetSendIntervalSec()),
	}
	_ = h.cache.SetConfig(ctx, deviceID, cfg)
	return cfg, nil
}

var errDeviceInvalid = errors.New("invalid device token")

func authErrorCode(err error) int {
	switch {
	case errors.Is(err, errDeviceInvalid):
		return http.StatusUnauthorized
	case status.Code(err) == codes.Unavailable:
		return http.StatusBadGateway
	default:
		return http.StatusInternalServerError
	}
}
