package backendpg

import (
	"context"
	"errors"
	"fmt"

	"github.com/Masterminds/squirrel"
	"github.com/jackc/pgx/v5"

	"hivesense/internal/models"
)

var ErrNotFound = errors.New("record not found")

func (storage *PGstorage) CreateUser(ctx context.Context, user models.User) (models.User, error) {
	query := squirrel.Insert(usersTable).
		Columns(emailColumn, passwordHashColumn, fullNameColumn).
		Values(user.Email, user.PasswordHash, user.FullName).
		Suffix("RETURNING " + idColumn + ", " + emailColumn + ", " + passwordHashColumn + ", " + fullNameColumn + ", " + createdAtColumn).
		PlaceholderFormat(squirrel.Dollar)

	queryText, args, err := query.ToSql()
	if err != nil {
		return models.User{}, fmt.Errorf("build user insert: %w", err)
	}
	row := storage.db.QueryRow(ctx, queryText, args...)
	if err := scanUser(row, &user); err != nil {
		return models.User{}, fmt.Errorf("insert user: %w", err)
	}
	return user, nil
}

func (storage *PGstorage) GetUserByEmail(ctx context.Context, email string) (models.User, error) {
	query := squirrel.Select(idColumn, emailColumn, passwordHashColumn, fullNameColumn, createdAtColumn).
		From(usersTable).
		Where(squirrel.Eq{emailColumn: email}).
		PlaceholderFormat(squirrel.Dollar)

	queryText, args, err := query.ToSql()
	if err != nil {
		return models.User{}, fmt.Errorf("build user select: %w", err)
	}
	var user models.User
	if err := scanUser(storage.db.QueryRow(ctx, queryText, args...), &user); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return models.User{}, ErrNotFound
		}
		return models.User{}, fmt.Errorf("get user by email: %w", err)
	}
	return user, nil
}

func (storage *PGstorage) GetUserByID(ctx context.Context, id int64) (models.User, error) {
	query := squirrel.Select(idColumn, emailColumn, passwordHashColumn, fullNameColumn, createdAtColumn).
		From(usersTable).
		Where(squirrel.Eq{idColumn: id}).
		PlaceholderFormat(squirrel.Dollar)

	queryText, args, err := query.ToSql()
	if err != nil {
		return models.User{}, fmt.Errorf("build user select: %w", err)
	}
	var user models.User
	if err := scanUser(storage.db.QueryRow(ctx, queryText, args...), &user); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return models.User{}, ErrNotFound
		}
		return models.User{}, fmt.Errorf("get user by id: %w", err)
	}
	return user, nil
}

type userScanner interface {
	Scan(dest ...any) error
}

func scanUser(row userScanner, user *models.User) error {
	return row.Scan(&user.ID, &user.Email, &user.PasswordHash, &user.FullName, &user.CreatedAt)
}
