package gateway_test

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/segmentio/kafka-go"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/suite"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"hivesense/internal/gateway"
	"hivesense/internal/gateway/mocks"
	"hivesense/internal/pb"
)

type GatewayHandlerMockSuite struct {
	suite.Suite
	backend  *mocks.MockBackendClient
	cache    *mocks.MockCache
	producer *mocks.MockProducer
	handler  *gateway.Handler
}

func (s *GatewayHandlerMockSuite) SetupTest() {
	s.backend = mocks.NewMockBackendClient(s.T())
	s.cache = mocks.NewMockCache(s.T())
	s.producer = mocks.NewMockProducer(s.T())
	s.handler = gateway.NewHandler(s.backend, s.cache, s.producer)
}

func (s *GatewayHandlerMockSuite) post(body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodPost, "/api/v1/telemetry", strings.NewReader(body))
	rec := httptest.NewRecorder()
	s.handler.Telemetry(rec, req)
	return rec
}

func (s *GatewayHandlerMockSuite) cachedAuth() gateway.DeviceAuth {
	return gateway.DeviceAuth{DeviceID: "dev-1", HiveID: "hive-1", DeviceType: "combined"}
}

func (s *GatewayHandlerMockSuite) cachedConfig() gateway.HiveConfigJSON {
	return gateway.HiveConfigJSON{
		HiveID: "hive-1", TempMinC: 30, TempMaxC: 36,
		HumidityMinPct: 50, HumidityMaxPct: 80,
		WeightDropKg: 2, SendIntervalSec: 300,
	}
}

func (s *GatewayHandlerMockSuite) expectProduce() {
	s.producer.EXPECT().WriteMessages(mock.Anything, mock.MatchedBy(func(m kafka.Message) bool {
		return string(m.Key) == "hive-1"
	})).Return(nil)
}

func (s *GatewayHandlerMockSuite) TestTelemetry_CacheHit() {
	auth, cfg := s.cachedAuth(), s.cachedConfig()

	s.cache.EXPECT().GetDeviceAuth(mock.Anything, "tok-1").Return(auth, nil)
	s.cache.EXPECT().GetConfig(mock.Anything, "dev-1").Return(cfg, nil)
	s.expectProduce()

	rec := s.post(`{"token":"tok-1","timestamp":"2026-12-19T10:00:00Z","temperature_c":34.5}`)

	s.Equal(http.StatusAccepted, rec.Code)
}

func (s *GatewayHandlerMockSuite) TestTelemetry_CacheMiss_FullGRPCFlow() {
	auth, cfg := s.cachedAuth(), s.cachedConfig()

	s.cache.EXPECT().GetDeviceAuth(mock.Anything, "tok-1").Return(gateway.DeviceAuth{}, gateway.ErrCacheMiss)
	s.backend.EXPECT().ValidateDevice(mock.Anything, &pb.ValidateDeviceRequest{Token: "tok-1"}).
		Return(&pb.ValidateDeviceResponse{
			Valid: true, HiveId: auth.HiveID, DeviceId: auth.DeviceID, DeviceType: auth.DeviceType,
		}, nil)
	s.cache.EXPECT().SetDeviceAuth(mock.Anything, "tok-1", auth).Return(nil)
	s.cache.EXPECT().GetConfig(mock.Anything, "dev-1").Return(gateway.HiveConfigJSON{}, gateway.ErrCacheMiss)
	s.backend.EXPECT().GetDeviceConfig(mock.Anything, &pb.GetDeviceConfigRequest{DeviceId: "dev-1"}).
		Return(&pb.HiveConfig{
			HiveId: cfg.HiveID, TempMinC: cfg.TempMinC, TempMaxC: cfg.TempMaxC,
			HumidityMinPct: cfg.HumidityMinPct, HumidityMaxPct: cfg.HumidityMaxPct,
			WeightDropKg: cfg.WeightDropKg, SendIntervalSec: int32(cfg.SendIntervalSec),
		}, nil)
	s.cache.EXPECT().SetConfig(mock.Anything, "dev-1", cfg).Return(nil)
	s.expectProduce()

	rec := s.post(`{"token":"tok-1","temperature_c":34.5}`)

	s.Equal(http.StatusAccepted, rec.Code)
}

func (s *GatewayHandlerMockSuite) TestTelemetry_InvalidToken() {
	s.cache.EXPECT().GetDeviceAuth(mock.Anything, "bad").Return(gateway.DeviceAuth{}, gateway.ErrCacheMiss)
	s.backend.EXPECT().ValidateDevice(mock.Anything, &pb.ValidateDeviceRequest{Token: "bad"}).
		Return(&pb.ValidateDeviceResponse{Valid: false}, nil)

	rec := s.post(`{"token":"bad","temperature_c":34}`)

	s.Equal(http.StatusUnauthorized, rec.Code)
}

func (s *GatewayHandlerMockSuite) TestTelemetry_BackendUnavailable() {
	s.cache.EXPECT().GetDeviceAuth(mock.Anything, "tok-1").Return(gateway.DeviceAuth{}, gateway.ErrCacheMiss)
	s.backend.EXPECT().ValidateDevice(mock.Anything, mock.Anything).
		Return(nil, status.Error(codes.Unavailable, "backend down"))

	rec := s.post(`{"token":"tok-1","temperature_c":34}`)

	s.Equal(http.StatusBadGateway, rec.Code)
}

func (s *GatewayHandlerMockSuite) TestTelemetry_UnboundDevice() {
	auth := s.cachedAuth()
	auth.HiveID = ""

	s.cache.EXPECT().GetDeviceAuth(mock.Anything, "tok-1").Return(auth, nil)

	rec := s.post(`{"token":"tok-1","temperature_c":34}`)

	s.Equal(http.StatusForbidden, rec.Code)
}

func (s *GatewayHandlerMockSuite) TestTelemetry_KafkaFailure() {
	auth, cfg := s.cachedAuth(), s.cachedConfig()

	s.cache.EXPECT().GetDeviceAuth(mock.Anything, "tok-1").Return(auth, nil)
	s.cache.EXPECT().GetConfig(mock.Anything, "dev-1").Return(cfg, nil)
	s.producer.EXPECT().WriteMessages(mock.Anything, mock.Anything).
		Return(errors.New("kafka down"))

	rec := s.post(`{"token":"tok-1","temperature_c":34}`)

	s.Equal(http.StatusServiceUnavailable, rec.Code)
}

func (s *GatewayHandlerMockSuite) TestTelemetry_MissingToken() {
	rec := s.post(`{"temperature_c":34}`)
	s.Equal(http.StatusUnauthorized, rec.Code)
}

func TestGatewayHandlerMockSuite(t *testing.T) {
	suite.Run(t, new(GatewayHandlerMockSuite))
}
