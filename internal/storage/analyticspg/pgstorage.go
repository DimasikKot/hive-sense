package analyticspg

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5/pgxpool"
)

type PGstorage struct {
	db *pgxpool.Pool
}

func NewPGStorage(ctx context.Context, connString string) (*PGstorage, error) {
	db, err := OpenPool(ctx, connString)
	if err != nil {
		return nil, err
	}
	storage := &PGstorage{db: db}
	if err := storage.initTables(ctx); err != nil {
		db.Close()
		return nil, fmt.Errorf("init analytics schema: %w", err)
	}
	return storage, nil
}

func OpenPool(ctx context.Context, connString string) (*pgxpool.Pool, error) {
	db, err := pgxpool.New(ctx, connString)
	if err != nil {
		return nil, fmt.Errorf("open PostgreSQL pool: %w", err)
	}
	if err := db.Ping(ctx); err != nil {
		db.Close()
		return nil, fmt.Errorf("connect to PostgreSQL: %w", err)
	}
	return db, nil
}

func (storage *PGstorage) Close() {
	storage.db.Close()
}

func (storage *PGstorage) DB() *pgxpool.Pool {
	return storage.db
}
