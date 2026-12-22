package analyticspg

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/Masterminds/squirrel"
	"github.com/google/uuid"
)

var ErrNotFound = errors.New("record not found")

type MetricPoint struct {
	HiveID      uuid.UUID       `db:"hive_id"`
	DeviceID    uuid.UUID       `db:"device_id"`
	Ts          time.Time       `db:"ts"`
	Temperature *float64        `db:"temperature"`
	Humidity    *float64        `db:"humidity"`
	WeightKg    *float64        `db:"weight_kg"`
	Acoustic    json.RawMessage `db:"acoustic"`
}

type Alert struct {
	ID        int64      `db:"id"`
	HiveID    uuid.UUID  `db:"hive_id"`
	DeviceID  *uuid.UUID `db:"device_id"`
	Type      string     `db:"type"`
	Severity  string     `db:"severity"`
	Message   string     `db:"message"`
	Status    string     `db:"status"`
	CreatedAt time.Time  `db:"created_at"`
}

const (
	metricsTable = "metrics"
	alertsTable  = "alerts"

	idColumn          = "id"
	hiveIDColumn      = "hive_id"
	deviceIDColumn    = "device_id"
	tsColumn          = "ts"
	temperatureColumn = "temperature"
	humidityColumn    = "humidity"
	weightKgColumn    = "weight_kg"
	acousticColumn    = "acoustic"

	typeColumn      = "type"
	severityColumn  = "severity"
	messageColumn   = "message"
	statusColumn    = "status"
	createdAtColumn = "created_at"
)

func (storage *PGstorage) InsertMetric(ctx context.Context, point MetricPoint) error {
	query := squirrel.Insert(metricsTable).
		Columns(hiveIDColumn, deviceIDColumn, tsColumn,
			temperatureColumn, humidityColumn, weightKgColumn, acousticColumn).
		Values(point.HiveID, point.DeviceID, point.Ts,
			point.Temperature, point.Humidity, point.WeightKg, acousticValue(point.Acoustic)).
		PlaceholderFormat(squirrel.Dollar)

	queryText, args, err := query.ToSql()
	if err != nil {
		return fmt.Errorf("build metric insert: %w", err)
	}

	queryText += " ON CONFLICT (" + hiveIDColumn + ", " + deviceIDColumn + ", " + tsColumn + ") DO NOTHING"
	if _, err := storage.db.Exec(ctx, queryText, args...); err != nil {
		return fmt.Errorf("insert metric: %w", err)
	}
	return nil
}

func acousticValue(raw json.RawMessage) any {
	if len(raw) == 0 {
		return nil
	}
	return raw
}

func (storage *PGstorage) LatestMetrics(ctx context.Context, hiveID uuid.UUID, limit int) ([]MetricPoint, error) {
	query := squirrel.Select(hiveIDColumn, deviceIDColumn, tsColumn,
		temperatureColumn, humidityColumn, weightKgColumn, acousticColumn).
		From(metricsTable).
		Where(squirrel.Eq{hiveIDColumn: hiveID}).
		OrderBy(tsColumn + " DESC").
		Limit(uint64(limit)).
		PlaceholderFormat(squirrel.Dollar)

	queryText, args, err := query.ToSql()
	if err != nil {
		return nil, fmt.Errorf("build latest metrics select: %w", err)
	}
	rows, err := storage.db.Query(ctx, queryText, args...)
	if err != nil {
		return nil, fmt.Errorf("latest metrics: %w", err)
	}
	defer rows.Close()

	var points []MetricPoint
	for rows.Next() {
		var point MetricPoint
		var acoustic []byte
		if err := rows.Scan(&point.HiveID, &point.DeviceID, &point.Ts,
			&point.Temperature, &point.Humidity, &point.WeightKg, &acoustic); err != nil {
			return nil, fmt.Errorf("scan metric: %w", err)
		}
		if len(acoustic) > 0 {
			point.Acoustic = json.RawMessage(acoustic)
		}
		points = append(points, point)
	}
	return points, rows.Err()
}

func (storage *PGstorage) InsertAlert(ctx context.Context, alert Alert) (Alert, error) {
	query := squirrel.Insert(alertsTable).
		Columns(hiveIDColumn, deviceIDColumn, typeColumn, severityColumn, messageColumn).
		Values(alert.HiveID, alert.DeviceID, alert.Type, alert.Severity, alert.Message).
		Suffix("RETURNING " + idColumn + ", " + hiveIDColumn + ", " + deviceIDColumn + ", " +
			typeColumn + ", " + severityColumn + ", " + messageColumn + ", " + statusColumn + ", " + createdAtColumn).
		PlaceholderFormat(squirrel.Dollar)

	queryText, args, err := query.ToSql()
	if err != nil {
		return Alert{}, fmt.Errorf("build alert insert: %w", err)
	}
	row := storage.db.QueryRow(ctx, queryText, args...)
	if err := row.Scan(&alert.ID, &alert.HiveID, &alert.DeviceID, &alert.Type,
		&alert.Severity, &alert.Message, &alert.Status, &alert.CreatedAt); err != nil {
		return Alert{}, fmt.Errorf("insert alert: %w", err)
	}
	return alert, nil
}

func (storage *PGstorage) HasRecentAlert(ctx context.Context, hiveID uuid.UUID, alertType string, dedupeWindow time.Duration) (bool, error) {
	since := time.Now().Add(-dedupeWindow)
	var exists bool
	err := storage.db.QueryRow(ctx,
		"SELECT EXISTS(SELECT 1 FROM "+alertsTable+
			" WHERE "+hiveIDColumn+" = $1 AND "+typeColumn+" = $2 AND "+createdAtColumn+" > $3)",
		hiveID, alertType, since,
	).Scan(&exists)
	if err != nil {
		return false, fmt.Errorf("check recent alert: %w", err)
	}
	return exists, nil
}

func (storage *PGstorage) ListAlertsByHive(ctx context.Context, hiveID uuid.UUID, limit int) ([]Alert, error) {
	query := squirrel.Select(idColumn, hiveIDColumn, deviceIDColumn, typeColumn,
		severityColumn, messageColumn, statusColumn, createdAtColumn).
		From(alertsTable).
		Where(squirrel.Eq{hiveIDColumn: hiveID}).
		OrderBy(createdAtColumn + " DESC").
		Limit(uint64(limit)).
		PlaceholderFormat(squirrel.Dollar)

	queryText, args, err := query.ToSql()
	if err != nil {
		return nil, fmt.Errorf("build alerts select: %w", err)
	}
	rows, err := storage.db.Query(ctx, queryText, args...)
	if err != nil {
		return nil, fmt.Errorf("list alerts: %w", err)
	}
	defer rows.Close()

	var alerts []Alert
	for rows.Next() {
		var alert Alert
		if err := rows.Scan(&alert.ID, &alert.HiveID, &alert.DeviceID, &alert.Type,
			&alert.Severity, &alert.Message, &alert.Status, &alert.CreatedAt); err != nil {
			return nil, fmt.Errorf("scan alert: %w", err)
		}
		alerts = append(alerts, alert)
	}
	return alerts, rows.Err()
}
