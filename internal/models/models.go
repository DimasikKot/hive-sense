package models

import (
	"time"

	"github.com/google/uuid"
)

type User struct {
	ID           int64     `db:"id"`
	Email        string    `db:"email"`
	PasswordHash string    `db:"password_hash"`
	FullName     string    `db:"full_name"`
	CreatedAt    time.Time `db:"created_at"`
}

type Hive struct {
	ID        uuid.UUID `db:"id"`
	UserID    int64     `db:"user_id"`
	Name      string    `db:"name"`
	Location  string    `db:"location"`
	IsActive  bool      `db:"is_active"`
	CreatedAt time.Time `db:"created_at"`
}

const (
	DeviceStatusPending = "pending"
	DeviceStatusActive  = "active"
	DeviceStatusBlocked = "blocked"
)

const (
	DeviceTypeCombined     = "combined"
	DeviceTypeMicroclimate = "microclimate"
	DeviceTypeWeight       = "weight"
	DeviceTypeAcoustic     = "acoustic"
)

type Device struct {
	ID         uuid.UUID  `db:"id"`
	Serial     string     `db:"serial"`
	TokenHash  string     `db:"token_hash"`
	Type       string     `db:"type"`
	HiveID     *uuid.UUID `db:"hive_id"`
	Status     string     `db:"status"`
	LastSeenAt *time.Time `db:"last_seen_at"`
	CreatedAt  time.Time  `db:"created_at"`
}

type HiveConfig struct {
	HiveID          uuid.UUID `db:"hive_id"`
	TempMinC        float64   `db:"temp_min_c"`
	TempMaxC        float64   `db:"temp_max_c"`
	HumidityMinPct  float64   `db:"humidity_min_pct"`
	HumidityMaxPct  float64   `db:"humidity_max_pct"`
	WeightDropKg    float64   `db:"weight_drop_kg"`
	SendIntervalSec int       `db:"send_interval_sec"`
	UpdatedAt       time.Time `db:"updated_at"`
}
