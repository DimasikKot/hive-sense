package backendpg

import (
	"context"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

func (storage *PGstorage) initTables(ctx context.Context) error {
	return CreateTables(ctx, storage.db, `
CREATE TABLE IF NOT EXISTS users (
    id            BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    email         VARCHAR(255) NOT NULL UNIQUE CHECK (btrim(email) <> ''),
    password_hash VARCHAR(255) NOT NULL,
    full_name     VARCHAR(255) NOT NULL CHECK (btrim(full_name) <> ''),
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS hives (
    id         UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id    BIGINT NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    name       VARCHAR(255) NOT NULL CHECK (btrim(name) <> ''),
    location   VARCHAR(500) NOT NULL DEFAULT '',
    is_active  BOOLEAN NOT NULL DEFAULT true,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS idx_hives_user_id ON hives (user_id);

CREATE TABLE IF NOT EXISTS devices (
    id           UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    serial       VARCHAR(128) NOT NULL UNIQUE CHECK (btrim(serial) <> ''),
    token_hash   VARCHAR(255) NOT NULL UNIQUE,
    type         VARCHAR(32) NOT NULL,
    hive_id      UUID REFERENCES hives (id) ON DELETE SET NULL,
    status       VARCHAR(16) NOT NULL DEFAULT 'pending',
    last_seen_at TIMESTAMPTZ,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS idx_devices_hive_id ON devices (hive_id);

CREATE TABLE IF NOT EXISTS hive_configs (
    hive_id            UUID PRIMARY KEY REFERENCES hives (id) ON DELETE CASCADE,
    temp_min_c         NUMERIC(5,2)  NOT NULL DEFAULT 30.0,
    temp_max_c         NUMERIC(5,2)  NOT NULL DEFAULT 36.0,
    humidity_min_pct   NUMERIC(5,2)  NOT NULL DEFAULT 50.0,
    humidity_max_pct   NUMERIC(5,2)  NOT NULL DEFAULT 80.0,
    weight_drop_kg     NUMERIC(6,2)  NOT NULL DEFAULT 2.0,
    send_interval_sec  INTEGER       NOT NULL DEFAULT 300 CHECK (send_interval_sec > 0),
    updated_at         TIMESTAMPTZ   NOT NULL DEFAULT now()
);
`)
}

func CreateTables(ctx context.Context, db *pgxpool.Pool, schema string) error {
	return pgx.BeginFunc(ctx, db, func(tx pgx.Tx) error {

		if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock(383371421)"); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, schema, pgx.QueryExecModeSimpleProtocol)
		return err
	})
}
