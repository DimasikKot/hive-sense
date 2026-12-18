package gateway

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/segmentio/kafka-go"
	"google.golang.org/grpc"

	"hivesense/internal/pb"
)

type fakeBackend struct {
	mu            sync.Mutex
	validateResp  *pb.ValidateDeviceResponse
	validateErr   error
	configResp    *pb.HiveConfig
	configErr     error
	validateCalls int
	configCalls   int
}

func (f *fakeBackend) ValidateDevice(_ context.Context, _ *pb.ValidateDeviceRequest, _ ...grpc.CallOption) (*pb.ValidateDeviceResponse, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.validateCalls++
	if f.validateErr != nil {
		return nil, f.validateErr
	}
	return f.validateResp, nil
}

func (f *fakeBackend) GetDeviceConfig(_ context.Context, _ *pb.GetDeviceConfigRequest, _ ...grpc.CallOption) (*pb.HiveConfig, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.configCalls++
	if f.configErr != nil {
		return nil, f.configErr
	}
	return f.configResp, nil
}

type fakeCache struct {
	mu     sync.Mutex
	auth   map[string]DeviceAuth
	config map[string]HiveConfigJSON
	miss   bool
}

func newFakeCache() *fakeCache {
	return &fakeCache{auth: map[string]DeviceAuth{}, config: map[string]HiveConfigJSON{}}
}

func (c *fakeCache) GetDeviceAuth(_ context.Context, token string) (DeviceAuth, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.miss {
		return DeviceAuth{}, ErrCacheMiss
	}
	a, ok := c.auth[token]
	if !ok {
		return DeviceAuth{}, ErrCacheMiss
	}
	return a, nil
}

func (c *fakeCache) SetDeviceAuth(_ context.Context, token string, auth DeviceAuth) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.auth[token] = auth
	return nil
}

func (c *fakeCache) GetConfig(_ context.Context, deviceID string) (HiveConfigJSON, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.miss {
		return HiveConfigJSON{}, ErrCacheMiss
	}
	cfg, ok := c.config[deviceID]
	if !ok {
		return HiveConfigJSON{}, ErrCacheMiss
	}
	return cfg, nil
}

func (c *fakeCache) SetConfig(_ context.Context, deviceID string, cfg HiveConfigJSON) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.config[deviceID] = cfg
	return nil
}

type fakeProducer struct {
	mu       sync.Mutex
	messages []kafka.Message
	err      error
}

func (f *fakeProducer) WriteMessages(_ context.Context, msgs ...kafka.Message) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.err != nil {
		return f.err
	}
	f.messages = append(f.messages, msgs...)
	return nil
}

func (f *fakeProducer) Close() error { return nil }

func validBackend() *fakeBackend {
	return &fakeBackend{
		validateResp: &pb.ValidateDeviceResponse{
			Valid:      true,
			HiveId:     "hive-1",
			DeviceId:   "dev-1",
			DeviceType: "combined",
		},
		configResp: &pb.HiveConfig{
			HiveId: "hive-1", TempMinC: 30, TempMaxC: 36,
			HumidityMinPct: 50, HumidityMaxPct: 80, WeightDropKg: 2, SendIntervalSec: 300,
		},
	}
}

func postTelemetry(t *testing.T, h *Handler, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, "/api/v1/telemetry", strings.NewReader(body))
	rec := httptest.NewRecorder()
	h.Telemetry(rec, req)
	return rec
}

func TestTelemetry_Success(t *testing.T) {
	backend := validBackend()
	cache := newFakeCache()
	producer := &fakeProducer{}
	h := NewHandler(backend, cache, producer)

	rec := postTelemetry(t, h, `{"token":"tok-1","timestamp":"2026-12-18T10:00:00Z","temperature_c":34.5,"weight_kg":30.1}`)
	if rec.Code != http.StatusAccepted {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
	}
	if len(producer.messages) != 1 {
		t.Fatalf("expected 1 kafka message, got %d", len(producer.messages))
	}
	msg := producer.messages[0]
	if string(msg.Key) != "hive-1" {
		t.Errorf("kafka key = %q, want hive-1", msg.Key)
	}
	var event KafkaMessage
	if err := json.Unmarshal(msg.Value, &event); err != nil {
		t.Fatalf("unmarshal event: %v", err)
	}
	if event.HiveID != "hive-1" || event.DeviceID != "dev-1" || event.TemperatureC == nil {
		t.Errorf("unexpected event: %+v", event)
	}
}

func TestTelemetry_CacheHit_NoGRPCCalls(t *testing.T) {
	backend := validBackend()
	cache := newFakeCache()

	postTelemetry(t, NewHandler(backend, cache, &fakeProducer{}),
		`{"token":"tok-1","temperature_c":34}`)
	v1, c1 := backend.validateCalls, backend.configCalls

	h := NewHandler(backend, cache, &fakeProducer{})
	rec := postTelemetry(t, h, `{"token":"tok-1","humidity_pct":60}`)
	if rec.Code != http.StatusAccepted {
		t.Fatalf("status = %d", rec.Code)
	}
	if backend.validateCalls != v1 || backend.configCalls != c1 {
		t.Errorf("cache miss caused gRPC calls: validate %d→%d, config %d→%d",
			v1, backend.validateCalls, c1, backend.configCalls)
	}
}

func TestTelemetry_InvalidToken(t *testing.T) {
	backend := validBackend()
	backend.validateResp = &pb.ValidateDeviceResponse{Valid: false}
	h := NewHandler(backend, newFakeCache(), &fakeProducer{})

	rec := postTelemetry(t, h, `{"token":"bad","temperature_c":34}`)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want 401", rec.Code)
	}
}

func TestTelemetry_UnboundDevice(t *testing.T) {
	backend := validBackend()
	backend.validateResp = &pb.ValidateDeviceResponse{Valid: true, DeviceId: "dev-1"}
	h := NewHandler(backend, newFakeCache(), &fakeProducer{})

	rec := postTelemetry(t, h, `{"token":"tok","temperature_c":34}`)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("status = %d, want 403", rec.Code)
	}
}

func TestTelemetry_MissingToken(t *testing.T) {
	h := NewHandler(validBackend(), newFakeCache(), &fakeProducer{})
	rec := postTelemetry(t, h, `{"temperature_c":34}`)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want 401", rec.Code)
	}
}

func TestTelemetry_BadJSON(t *testing.T) {
	h := NewHandler(validBackend(), newFakeCache(), &fakeProducer{})
	rec := postTelemetry(t, h, `{not json`)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400", rec.Code)
	}
}

func TestTelemetry_BadTimestamp(t *testing.T) {
	h := NewHandler(validBackend(), newFakeCache(), &fakeProducer{})
	rec := postTelemetry(t, h, `{"token":"tok","timestamp":"yesterday"}`)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400", rec.Code)
	}
}

func TestTelemetry_KafkaFailure(t *testing.T) {
	producer := &fakeProducer{err: errors.New("kafka down")}
	h := NewHandler(validBackend(), newFakeCache(), producer)
	rec := postTelemetry(t, h, `{"token":"tok","temperature_c":34}`)
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("status = %d, want 503", rec.Code)
	}
}

func TestTelemetry_GETNotAllowed(t *testing.T) {
	h := NewHandler(validBackend(), newFakeCache(), &fakeProducer{})
	req := httptest.NewRequest(http.MethodGet, "/api/v1/telemetry", nil)
	rec := httptest.NewRecorder()
	h.Telemetry(rec, req)
	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("status = %d, want 405", rec.Code)
	}
}

func TestTelemetry_BackendDown(t *testing.T) {
	backend := validBackend()
	backend.validateErr = errors.New("connection refused")
	h := NewHandler(backend, newFakeCache(), &fakeProducer{})
	rec := postTelemetry(t, h, `{"token":"tok","temperature_c":34}`)
	if rec.Code == http.StatusAccepted {
		t.Fatal("expected error status")
	}
}
