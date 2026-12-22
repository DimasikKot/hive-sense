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

func (storage *PGstorage) CreateHive(ctx context.Context, hive models.Hive) (models.Hive, error) {
	query := squirrel.Insert(hivesTable).
		Columns(userIDColumn, nameColumn, locationColumn).
		Values(hive.UserID, hive.Name, hive.Location).
		Suffix("RETURNING " + idColumn + ", " + userIDColumn + ", " + nameColumn + ", " + locationColumn + ", " + isActiveColumn + ", " + createdAtColumn).
		PlaceholderFormat(squirrel.Dollar)

	queryText, args, err := query.ToSql()
	if err != nil {
		return models.Hive{}, fmt.Errorf("build hive insert: %w", err)
	}
	row := storage.db.QueryRow(ctx, queryText, args...)
	if err := scanHive(row, &hive); err != nil {
		return models.Hive{}, fmt.Errorf("insert hive: %w", err)
	}

	configQuery := insertDefaultConfigQuery(hive.ID)
	queryText, args, err = configQuery.ToSql()
	if err != nil {
		return models.Hive{}, fmt.Errorf("build config insert: %w", err)
	}
	if _, err := storage.db.Exec(ctx, queryText, args...); err != nil {
		return models.Hive{}, fmt.Errorf("insert default hive config: %w", err)
	}
	return hive, nil
}

func (storage *PGstorage) GetHive(ctx context.Context, id uuid.UUID) (models.Hive, error) {
	query := selectHiveQuery().Where(squirrel.Eq{idColumn: id})
	return storage.getHive(ctx, query)
}

func (storage *PGstorage) ListHivesByUser(ctx context.Context, userID int64) ([]models.Hive, error) {
	query := selectHiveQuery().Where(squirrel.Eq{userIDColumn: userID}).OrderBy(nameColumn)
	queryText, args, err := query.ToSql()
	if err != nil {
		return nil, fmt.Errorf("build hives select: %w", err)
	}
	rows, err := storage.db.Query(ctx, queryText, args...)
	if err != nil {
		return nil, fmt.Errorf("list hives: %w", err)
	}
	defer rows.Close()

	var hives []models.Hive
	for rows.Next() {
		var hive models.Hive
		if err := scanHive(rows, &hive); err != nil {
			return nil, fmt.Errorf("scan hive: %w", err)
		}
		hives = append(hives, hive)
	}
	return hives, rows.Err()
}

func (storage *PGstorage) SetHiveActive(ctx context.Context, id uuid.UUID, active bool) error {
	query := squirrel.Update(hivesTable).
		Set(isActiveColumn, active).
		Where(squirrel.Eq{idColumn: id}).
		PlaceholderFormat(squirrel.Dollar)
	queryText, args, err := query.ToSql()
	if err != nil {
		return fmt.Errorf("build hive update: %w", err)
	}
	tag, err := storage.db.Exec(ctx, queryText, args...)
	if err != nil {
		return fmt.Errorf("update hive: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func selectHiveQuery() squirrel.SelectBuilder {
	return squirrel.Select(idColumn, userIDColumn, nameColumn, locationColumn, isActiveColumn, createdAtColumn).
		From(hivesTable).
		PlaceholderFormat(squirrel.Dollar)
}

func (storage *PGstorage) getHive(ctx context.Context, query squirrel.SelectBuilder) (models.Hive, error) {
	queryText, args, err := query.ToSql()
	if err != nil {
		return models.Hive{}, fmt.Errorf("build hive select: %w", err)
	}
	var hive models.Hive
	if err := scanHive(storage.db.QueryRow(ctx, queryText, args...), &hive); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return models.Hive{}, ErrNotFound
		}
		return models.Hive{}, fmt.Errorf("get hive: %w", err)
	}
	return hive, nil
}

type hiveScanner interface {
	Scan(dest ...any) error
}

func scanHive(row hiveScanner, hive *models.Hive) error {
	return row.Scan(&hive.ID, &hive.UserID, &hive.Name, &hive.Location, &hive.IsActive, &hive.CreatedAt)
}
