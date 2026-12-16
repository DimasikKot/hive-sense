package analyticspg

import (
	"context"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

func (storage *PGstorage) initTables(ctx context.Context) error {
	return CreateTables(ctx, storage.db, `
CREATE TABLE IF NOT EXISTS metrics (
    id          BIGINT GENERATED ALWAYS AS IDENTITY,
    hive_id     UUID NOT NULL,
    device_id   UUID NOT NULL,
    ts          TIMESTAMPTZ NOT NULL,
    temperature NUMERIC(5,2),
    humidity    NUMERIC(5,2),
    weight_kg   NUMERIC(8,2),
    acoustic    JSONB,
    PRIMARY KEY (hive_id, device_id, ts)
);
CREATE INDEX IF NOT EXISTS idx_metrics_hive_ts ON metrics (hive_id, ts DESC);

CREATE TABLE IF NOT EXISTS alerts (
    id         BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    hive_id    UUID NOT NULL,
    device_id  UUID,
    type       VARCHAR(32) NOT NULL,
    severity   VARCHAR(16) NOT NULL CHECK (severity IN ('warning', 'critical')),
    message    TEXT NOT NULL,
    status     VARCHAR(16) NOT NULL DEFAULT 'new' CHECK (status IN ('new', 'acknowledged', 'sent')),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS idx_alerts_hive_created ON alerts (hive_id, created_at DESC);
CREATE INDEX IF NOT EXISTS idx_alerts_status ON alerts (status) WHERE status = 'new';
`)
}

func CreateTables(ctx context.Context, db *pgxpool.Pool, schema string) error {
	return pgx.BeginFunc(ctx, db, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock(383371422)"); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, schema, pgx.QueryExecModeSimpleProtocol)
		return err
	})
}
