package models

import (
	"errors"
	"time"

	"github.com/google/uuid"
)

var ErrSnapshotMiss = errors.New("snapshot cache miss")

type HiveSnapshot struct {
	HiveID       uuid.UUID `json:"hive_id"`
	TemperatureC *float64  `json:"temperature_c,omitempty"`
	HumidityPct  *float64  `json:"humidity_pct,omitempty"`
	WeightKg     *float64  `json:"weight_kg,omitempty"`
	UpdatedAt    time.Time `json:"updated_at"`
}
