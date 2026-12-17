package gateway

import (
	"context"
	"encoding/json"
	"time"

	"github.com/segmentio/kafka-go"
)

const Topic = "hive-telemetry-raw"

type TelemetryRequest struct {
	Token        string          `json:"token"`
	Timestamp    string          `json:"timestamp"`
	TemperatureC *float64        `json:"temperature_c,omitempty"`
	HumidityPct  *float64        `json:"humidity_pct,omitempty"`
	WeightKg     *float64        `json:"weight_kg,omitempty"`
	Acoustic     json.RawMessage `json:"acoustic,omitempty"`
}

type KafkaMessage struct {
	HiveID       string          `json:"hive_id"`
	DeviceID     string          `json:"device_id"`
	Timestamp    string          `json:"timestamp"`
	TemperatureC *float64        `json:"temperature_c,omitempty"`
	HumidityPct  *float64        `json:"humidity_pct,omitempty"`
	WeightKg     *float64        `json:"weight_kg,omitempty"`
	Acoustic     json.RawMessage `json:"acoustic,omitempty"`
}

type Producer interface {
	WriteMessages(ctx context.Context, msgs ...kafka.Message) error
	Close() error
}

func toKafkaMessage(req TelemetryRequest, auth DeviceAuth) KafkaMessage {
	ts := req.Timestamp
	if ts == "" {
		ts = time.Now().UTC().Format(time.RFC3339)
	}
	return KafkaMessage{
		HiveID:       auth.HiveID,
		DeviceID:     auth.DeviceID,
		Timestamp:    ts,
		TemperatureC: req.TemperatureC,
		HumidityPct:  req.HumidityPct,
		WeightKg:     req.WeightKg,
		Acoustic:     req.Acoustic,
	}
}
