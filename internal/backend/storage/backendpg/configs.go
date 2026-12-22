package backendpg

import (
	"context"
	"errors"
	"fmt"

	"github.com/Masterminds/squirrel"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"hivesense/internal/models"
)

func insertDefaultConfigQuery(hiveID uuid.UUID) squirrel.Sqlizer {
	return squirrel.Insert(hiveConfigsTable).
		Columns(hiveIDColumn).
		Values(hiveID).
		PlaceholderFormat(squirrel.Dollar)
}

func (storage *PGstorage) GetHiveConfig(ctx context.Context, hiveID uuid.UUID) (models.HiveConfig, error) {
	query := selectConfigQuery().Where(squirrel.Eq{hiveIDColumn: hiveID})
	queryText, args, err := query.ToSql()
	if err != nil {
		return models.HiveConfig{}, fmt.Errorf("build config select: %w", err)
	}
	var config models.HiveConfig
	err = storage.db.QueryRow(ctx, queryText, args...).Scan(
		&config.HiveID, &config.TempMinC, &config.TempMaxC,
		&config.HumidityMinPct, &config.HumidityMaxPct,
		&config.WeightDropKg, &config.SendIntervalSec, &config.UpdatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return models.HiveConfig{}, ErrNotFound
		}
		return models.HiveConfig{}, fmt.Errorf("get hive config: %w", err)
	}
	return config, nil
}

func (storage *PGstorage) UpsertHiveConfig(ctx context.Context, config models.HiveConfig) (models.HiveConfig, error) {
	query := squirrel.Insert(hiveConfigsTable).
		Columns(hiveIDColumn, tempMinCColumn, tempMaxCColumn, humidityMinPctColumn,
			humidityMaxPctColumn, weightDropKgColumn, sendIntervalSecColumn).
		Values(config.HiveID, config.TempMinC, config.TempMaxC,
			config.HumidityMinPct, config.HumidityMaxPct, config.WeightDropKg, config.SendIntervalSec).
		Suffix("ON CONFLICT (" + hiveIDColumn + ") DO UPDATE SET " +
			tempMinCColumn + " = EXCLUDED." + tempMinCColumn + ", " +
			tempMaxCColumn + " = EXCLUDED." + tempMaxCColumn + ", " +
			humidityMinPctColumn + " = EXCLUDED." + humidityMinPctColumn + ", " +
			humidityMaxPctColumn + " = EXCLUDED." + humidityMaxPctColumn + ", " +
			weightDropKgColumn + " = EXCLUDED." + weightDropKgColumn + ", " +
			sendIntervalSecColumn + " = EXCLUDED." + sendIntervalSecColumn + ", " +
			updatedAtColumn + " = now() " +
			"RETURNING " + hiveIDColumn + ", " + tempMinCColumn + ", " + tempMaxCColumn + ", " +
			humidityMinPctColumn + ", " + humidityMaxPctColumn + ", " + weightDropKgColumn + ", " +
			sendIntervalSecColumn + ", " + updatedAtColumn).
		PlaceholderFormat(squirrel.Dollar)

	queryText, args, err := query.ToSql()
	if err != nil {
		return models.HiveConfig{}, fmt.Errorf("build config upsert: %w", err)
	}
	var updated models.HiveConfig
	err = storage.db.QueryRow(ctx, queryText, args...).Scan(
		&updated.HiveID, &updated.TempMinC, &updated.TempMaxC,
		&updated.HumidityMinPct, &updated.HumidityMaxPct,
		&updated.WeightDropKg, &updated.SendIntervalSec, &updated.UpdatedAt,
	)
	if err != nil {
		return models.HiveConfig{}, fmt.Errorf("upsert hive config: %w", err)
	}
	return updated, nil
}

func selectConfigQuery() squirrel.SelectBuilder {
	return squirrel.Select(hiveIDColumn, tempMinCColumn, tempMaxCColumn,
		humidityMinPctColumn, humidityMaxPctColumn, weightDropKgColumn,
		sendIntervalSecColumn, updatedAtColumn).
		From(hiveConfigsTable).
		PlaceholderFormat(squirrel.Dollar)
}
