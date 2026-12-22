package backendpg

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/Masterminds/squirrel"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"hivesense/internal/models"
)

func (storage *PGstorage) CreateDevice(ctx context.Context, device models.Device) (models.Device, error) {
	query := squirrel.Insert(devicesTable).
		Columns(serialColumn, tokenHashColumn, typeColumn, hiveIDColumn).
		Values(device.Serial, device.TokenHash, device.Type, device.HiveID).
		Suffix("RETURNING " + idColumn + ", " + serialColumn + ", " + tokenHashColumn + ", " + typeColumn + ", " + hiveIDColumn + ", " + statusColumn + ", " + lastSeenColumn + ", " + createdAtColumn).
		PlaceholderFormat(squirrel.Dollar)

	queryText, args, err := query.ToSql()
	if err != nil {
		return models.Device{}, fmt.Errorf("build device insert: %w", err)
	}
	if err := scanDevice(storage.db.QueryRow(ctx, queryText, args...), &device); err != nil {
		return models.Device{}, fmt.Errorf("insert device: %w", err)
	}
	return device, nil
}

func (storage *PGstorage) GetDeviceByTokenHash(ctx context.Context, tokenHash string) (models.Device, error) {
	query := selectDeviceQuery().Where(squirrel.Eq{tokenHashColumn: tokenHash})
	return storage.getDevice(ctx, query)
}

func (storage *PGstorage) GetDevice(ctx context.Context, id uuid.UUID) (models.Device, error) {
	query := selectDeviceQuery().Where(squirrel.Eq{idColumn: id})
	return storage.getDevice(ctx, query)
}

func (storage *PGstorage) GetDeviceBySerial(ctx context.Context, serial string) (models.Device, error) {
	query := selectDeviceQuery().Where(squirrel.Eq{serialColumn: serial})
	return storage.getDevice(ctx, query)
}

func (storage *PGstorage) ListDevicesByHive(ctx context.Context, hiveID uuid.UUID) ([]models.Device, error) {
	query := selectDeviceQuery().Where(squirrel.Eq{hiveIDColumn: hiveID})
	queryText, args, err := query.ToSql()
	if err != nil {
		return nil, fmt.Errorf("build devices select: %w", err)
	}
	rows, err := storage.db.Query(ctx, queryText, args...)
	if err != nil {
		return nil, fmt.Errorf("list devices: %w", err)
	}
	defer rows.Close()

	var devices []models.Device
	for rows.Next() {
		var device models.Device
		if err := scanDevice(rows, &device); err != nil {
			return nil, fmt.Errorf("scan device: %w", err)
		}
		devices = append(devices, device)
	}
	return devices, rows.Err()
}

func (storage *PGstorage) BindDeviceToHive(ctx context.Context, deviceID, hiveID uuid.UUID) (models.Device, error) {
	var device models.Device
	err := pgx.BeginFunc(ctx, storage.db, func(tx pgx.Tx) error {
		var hiveActive bool
		err := tx.QueryRow(ctx,
			"SELECT is_active FROM "+hivesTable+" WHERE "+idColumn+" = $1", hiveID,
		).Scan(&hiveActive)
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return ErrNotFound
			}
			return fmt.Errorf("check hive: %w", err)
		}
		if !hiveActive {
			return fmt.Errorf("hive is not active")
		}

		query := squirrel.Update(devicesTable).
			Set(hiveIDColumn, hiveID).
			Set(statusColumn, models.DeviceStatusActive).
			Where(squirrel.Eq{idColumn: deviceID}).
			Suffix("RETURNING " + idColumn + ", " + serialColumn + ", " + tokenHashColumn + ", " + typeColumn + ", " + hiveIDColumn + ", " + statusColumn + ", " + lastSeenColumn + ", " + createdAtColumn).
			PlaceholderFormat(squirrel.Dollar)
		queryText, args, err := query.ToSql()
		if err != nil {
			return fmt.Errorf("build device bind: %w", err)
		}
		if err := scanDevice(tx.QueryRow(ctx, queryText, args...), &device); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return ErrNotFound
			}
			return err
		}
		return nil
	})
	if err != nil {
		return models.Device{}, fmt.Errorf("bind device transaction: %w", err)
	}
	return device, nil
}

func (storage *PGstorage) UpdateDeviceLastSeen(ctx context.Context, id uuid.UUID, seenAt time.Time) error {
	query := squirrel.Update(devicesTable).
		Set(lastSeenColumn, seenAt).
		Where(squirrel.Eq{idColumn: id}).
		PlaceholderFormat(squirrel.Dollar)
	queryText, args, err := query.ToSql()
	if err != nil {
		return fmt.Errorf("build last_seen update: %w", err)
	}
	if _, err := storage.db.Exec(ctx, queryText, args...); err != nil {
		return fmt.Errorf("update last_seen: %w", err)
	}
	return nil
}

func selectDeviceQuery() squirrel.SelectBuilder {
	return squirrel.Select(idColumn, serialColumn, tokenHashColumn, typeColumn, hiveIDColumn, statusColumn, lastSeenColumn, createdAtColumn).
		From(devicesTable).
		PlaceholderFormat(squirrel.Dollar)
}

func (storage *PGstorage) getDevice(ctx context.Context, query squirrel.SelectBuilder) (models.Device, error) {
	queryText, args, err := query.ToSql()
	if err != nil {
		return models.Device{}, fmt.Errorf("build device select: %w", err)
	}
	var device models.Device
	if err := scanDevice(storage.db.QueryRow(ctx, queryText, args...), &device); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return models.Device{}, ErrNotFound
		}
		return models.Device{}, fmt.Errorf("get device: %w", err)
	}
	return device, nil
}

type deviceScanner interface {
	Scan(dest ...any) error
}

func scanDevice(row deviceScanner, device *models.Device) error {
	return row.Scan(&device.ID, &device.Serial, &device.TokenHash, &device.Type,
		&device.HiveID, &device.Status, &device.LastSeenAt, &device.CreatedAt)
}
