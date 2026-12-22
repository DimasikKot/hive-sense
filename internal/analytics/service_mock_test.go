package analytics_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/suite"

	"hivesense/internal/analytics"
	"hivesense/internal/analytics/mocks"
	"hivesense/internal/analytics/storage/analyticspg"
)

type AnalyticsServiceMockSuite struct {
	suite.Suite
	ctx    context.Context
	store  *mocks.MockMetricsStore
	config *mocks.MockConfigResolver
	svc    *analytics.Service
}

func (s *AnalyticsServiceMockSuite) SetupTest() {
	s.ctx = context.Background()
	s.store = mocks.NewMockMetricsStore(s.T())
	s.config = mocks.NewMockConfigResolver(s.T())
	s.svc = analytics.NewService(s.store, s.config)
}

func (s *AnalyticsServiceMockSuite) validConfig() analytics.Config {
	return analytics.Config{
		TempMinC:        30,
		TempMaxC:        36,
		HumidityMinPct:  50,
		HumidityMaxPct:  80,
		WeightDropKg:    2,
		SendIntervalSec: 300,
	}
}

func (s *AnalyticsServiceMockSuite) event(hiveID, deviceID uuid.UUID) analytics.TelemetryEvent {
	temp := 34.5
	humidity := 60.0
	return analytics.TelemetryEvent{
		HiveID:       hiveID.String(),
		DeviceID:     deviceID.String(),
		Timestamp:    time.Date(2026, 12, 19, 10, 0, 0, 0, time.UTC).Format(time.RFC3339),
		TemperatureC: &temp,
		HumidityPct:  &humidity,
	}
}

func (s *AnalyticsServiceMockSuite) expectResolveAndInsert(event analytics.TelemetryEvent) {
	s.config.EXPECT().ResolveConfig(s.ctx, event.DeviceID).Return(s.validConfig(), nil)
	s.store.EXPECT().LatestMetrics(s.ctx, uuid.MustParse(event.HiveID), 1).
		Return([]analyticspg.MetricPoint{}, nil)
	s.store.EXPECT().InsertMetric(s.ctx, mock.MatchedBy(func(p analyticspg.MetricPoint) bool {
		return p.HiveID.String() == event.HiveID && p.DeviceID.String() == event.DeviceID &&
			p.Temperature != nil && *p.Temperature == *event.TemperatureC
	})).Return(nil)
}

func (s *AnalyticsServiceMockSuite) TestProcessEvent_Success_NoAlerts() {
	hiveID, deviceID := uuid.New(), uuid.New()
	event := s.event(hiveID, deviceID)
	s.expectResolveAndInsert(event)

	err := s.svc.ProcessEvent(s.ctx, event)
	s.Require().NoError(err)
}

func (s *AnalyticsServiceMockSuite) TestProcessEvent_TempOutOfRange_CreatesAlert() {
	hiveID, deviceID := uuid.New(), uuid.New()
	event := s.event(hiveID, deviceID)
	critical := 41.0
	event.TemperatureC = &critical

	s.config.EXPECT().ResolveConfig(s.ctx, event.DeviceID).Return(s.validConfig(), nil)
	s.store.EXPECT().LatestMetrics(s.ctx, hiveID, 1).Return([]analyticspg.MetricPoint{}, nil)
	s.store.EXPECT().InsertMetric(s.ctx, mock.Anything).Return(nil)
	s.store.EXPECT().HasRecentAlert(s.ctx, hiveID, analytics.AlertTempOutOfRange, analytics.AlertDedupeWindow).
		Return(false, nil)
	s.store.EXPECT().InsertAlert(s.ctx, mock.MatchedBy(func(a analyticspg.Alert) bool {
		return a.HiveID == hiveID && a.Type == analytics.AlertTempOutOfRange &&
			a.Severity == analytics.SeverityCritical && a.DeviceID != nil && *a.DeviceID == deviceID
	})).Return(analyticspg.Alert{HiveID: hiveID, Type: analytics.AlertTempOutOfRange, Severity: analytics.SeverityCritical}, nil)

	err := s.svc.ProcessEvent(s.ctx, event)
	s.Require().NoError(err)
}

func (s *AnalyticsServiceMockSuite) TestProcessEvent_AlertDeduped() {
	hiveID, deviceID := uuid.New(), uuid.New()
	event := s.event(hiveID, deviceID)
	high := 40.0
	event.TemperatureC = &high

	s.config.EXPECT().ResolveConfig(s.ctx, event.DeviceID).Return(s.validConfig(), nil)
	s.store.EXPECT().LatestMetrics(s.ctx, hiveID, 1).Return([]analyticspg.MetricPoint{}, nil)
	s.store.EXPECT().InsertMetric(s.ctx, mock.Anything).Return(nil)
	s.store.EXPECT().HasRecentAlert(s.ctx, hiveID, analytics.AlertTempOutOfRange, analytics.AlertDedupeWindow).
		Return(true, nil)

	err := s.svc.ProcessEvent(s.ctx, event)
	s.Require().NoError(err)
}

func (s *AnalyticsServiceMockSuite) TestProcessEvent_WeightDrop_Alert() {
	hiveID, deviceID := uuid.New(), uuid.New()
	event := s.event(hiveID, deviceID)
	event.TemperatureC = nil
	event.HumidityPct = nil
	prev, curr := 30.0, 20.0
	event.WeightKg = &curr

	s.config.EXPECT().ResolveConfig(s.ctx, event.DeviceID).Return(s.validConfig(), nil)
	s.store.EXPECT().LatestMetrics(s.ctx, hiveID, 1).Return([]analyticspg.MetricPoint{
		{HiveID: hiveID, DeviceID: deviceID, WeightKg: &prev},
	}, nil)
	s.store.EXPECT().InsertMetric(s.ctx, mock.Anything).Return(nil)
	s.store.EXPECT().HasRecentAlert(s.ctx, hiveID, analytics.AlertWeightDrop, analytics.AlertDedupeWindow).
		Return(false, nil)
	s.store.EXPECT().InsertAlert(s.ctx, mock.MatchedBy(func(a analyticspg.Alert) bool {
		return a.Type == analytics.AlertWeightDrop && a.Severity == analytics.SeverityWarning
	})).Return(analyticspg.Alert{Type: analytics.AlertWeightDrop, Severity: analytics.SeverityWarning}, nil)

	err := s.svc.ProcessEvent(s.ctx, event)
	s.Require().NoError(err)
}

func (s *AnalyticsServiceMockSuite) TestProcessEvent_InvalidHiveID() {
	event := s.event(uuid.New(), uuid.New())
	event.HiveID = "not-a-uuid"

	err := s.svc.ProcessEvent(s.ctx, event)
	s.ErrorIs(err, analytics.ErrInvalidEvent)
}

func (s *AnalyticsServiceMockSuite) TestProcessEvent_InvalidTimestamp() {
	hiveID, deviceID := uuid.New(), uuid.New()
	event := s.event(hiveID, deviceID)
	event.Timestamp = "yesterday"

	err := s.svc.ProcessEvent(s.ctx, event)
	s.ErrorIs(err, analytics.ErrInvalidEvent)
}

func (s *AnalyticsServiceMockSuite) TestProcessEvent_ResolveConfigError() {
	hiveID, deviceID := uuid.New(), uuid.New()
	event := s.event(hiveID, deviceID)

	s.config.EXPECT().ResolveConfig(s.ctx, event.DeviceID).
		Return(analytics.Config{}, errors.New("backend down"))

	err := s.svc.ProcessEvent(s.ctx, event)
	s.Error(err)
}

func (s *AnalyticsServiceMockSuite) TestProcessEvent_InsertMetricError() {
	hiveID, deviceID := uuid.New(), uuid.New()
	event := s.event(hiveID, deviceID)

	s.config.EXPECT().ResolveConfig(s.ctx, event.DeviceID).Return(s.validConfig(), nil)
	s.store.EXPECT().LatestMetrics(s.ctx, hiveID, 1).Return([]analyticspg.MetricPoint{}, nil)
	s.store.EXPECT().InsertMetric(s.ctx, mock.Anything).Return(errors.New("db down"))

	err := s.svc.ProcessEvent(s.ctx, event)
	s.Error(err)
}

func TestAnalyticsServiceMockSuite(t *testing.T) {
	suite.Run(t, new(AnalyticsServiceMockSuite))
}
