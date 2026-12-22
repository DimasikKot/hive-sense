package analytics

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"time"

	"github.com/google/uuid"

	"hivesense/internal/analytics/storage/analyticspg"
)

const AlertDedupeWindow = time.Hour

var ErrInvalidEvent = errors.New("invalid telemetry event")

type MetricsStore interface {
	InsertMetric(ctx context.Context, point analyticspg.MetricPoint) error
	LatestMetrics(ctx context.Context, hiveID uuid.UUID, limit int) ([]analyticspg.MetricPoint, error)
	InsertAlert(ctx context.Context, alert analyticspg.Alert) (analyticspg.Alert, error)
	HasRecentAlert(ctx context.Context, hiveID uuid.UUID, alertType string, window time.Duration) (bool, error)
}

type TelemetryEvent struct {
	HiveID       string          `json:"hive_id"`
	DeviceID     string          `json:"device_id"`
	Timestamp    string          `json:"timestamp"`
	TemperatureC *float64        `json:"temperature_c,omitempty"`
	HumidityPct  *float64        `json:"humidity_pct,omitempty"`
	WeightKg     *float64        `json:"weight_kg,omitempty"`
	Acoustic     json.RawMessage `json:"acoustic,omitempty"`
}

type ConfigResolver interface {
	ResolveConfig(ctx context.Context, deviceID string) (Config, error)
}

type Service struct {
	store  MetricsStore
	config ConfigResolver
}

func NewService(store MetricsStore, config ConfigResolver) *Service {
	return &Service{store: store, config: config}
}

func (s *Service) ProcessEvent(ctx context.Context, event TelemetryEvent) error {
	hiveID, err := uuid.Parse(event.HiveID)
	if err != nil {
		return fmt.Errorf("invalid hive_id %q: %w", event.HiveID, ErrInvalidEvent)
	}
	deviceID, err := uuid.Parse(event.DeviceID)
	if err != nil {
		return fmt.Errorf("invalid device_id %q: %w", event.DeviceID, ErrInvalidEvent)
	}
	ts, err := time.Parse(time.RFC3339, event.Timestamp)
	if err != nil {
		return fmt.Errorf("invalid timestamp %q: %w", event.Timestamp, ErrInvalidEvent)
	}

	cfg, err := s.config.ResolveConfig(ctx, deviceID.String())
	if err != nil {
		return fmt.Errorf("resolve config: %w", err)
	}

	var prevWeight *float64
	if latest, err := s.store.LatestMetrics(ctx, hiveID, 1); err == nil && len(latest) > 0 {
		prevWeight = latest[0].WeightKg
	}

	point := analyticspg.MetricPoint{
		HiveID:      hiveID,
		DeviceID:    deviceID,
		Ts:          ts,
		Temperature: event.TemperatureC,
		Humidity:    event.HumidityPct,
		WeightKg:    event.WeightKg,
	}
	if len(event.Acoustic) > 0 {
		point.Acoustic = event.Acoustic
	}
	if err := s.store.InsertMetric(ctx, point); err != nil {
		return fmt.Errorf("insert metric: %w", err)
	}

	reading := Reading{
		Ts:           ts,
		TemperatureC: event.TemperatureC,
		HumidityPct:  event.HumidityPct,
		WeightKg:     event.WeightKg,
	}
	for _, draft := range Evaluate(reading, cfg, prevWeight) {
		recent, err := s.store.HasRecentAlert(ctx, hiveID, draft.Type, AlertDedupeWindow)
		if err != nil {
			log.Printf("check recent alert: %v", err)
			continue
		}
		if recent {
			continue
		}
		deviceIDCopy := deviceID
		alert, err := s.store.InsertAlert(ctx, analyticspg.Alert{
			HiveID:   hiveID,
			DeviceID: &deviceIDCopy,
			Type:     draft.Type,
			Severity: draft.Severity,
			Message:  draft.Message,
		})
		if err != nil {
			log.Printf("insert alert: %v", err)
			continue
		}

		log.Printf("ALERT [email] hive=%s type=%s severity=%s: %s",
			hiveID, alert.Type, alert.Severity, alert.Message)
	}
	return nil
}
