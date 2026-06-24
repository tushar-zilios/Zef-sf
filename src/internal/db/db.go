package db

import (
	"context"
	"fmt"
	"math/rand"
	"sync"
	"time"

	"sf/src/internal/logger"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

var (
	pool     *pgxpool.Pool
	poolOnce sync.Once
)

func InitDB(ctx context.Context, dbURL string) (*pgxpool.Pool, error) {
	if dbURL == "" {
		logger.LogDB("DATABASE_URL not set; skipping DB initialization")
		return nil, nil
	}

	var err error
	poolOnce.Do(func() {
		logger.LogDB("Initializing Software Factory database pool...")

		config, parseErr := pgxpool.ParseConfig(dbURL)
		if parseErr != nil {
			err = fmt.Errorf("failed to parse database URL: %w", parseErr)
			return
		}
		config.ConnConfig.DefaultQueryExecMode = pgx.QueryExecModeSimpleProtocol

		retryErr := retry(ctx, 5, 1*time.Second, 30*time.Second, func() error {
			var connErr error
			pool, connErr = pgxpool.NewWithConfig(ctx, config)
			if connErr != nil {
				return connErr
			}
			if pingErr := pool.Ping(ctx); pingErr != nil {
				pool.Close()
				pool = nil
				return pingErr
			}
			return nil
		}, logger.LogDB)

		if retryErr != nil {
			err = fmt.Errorf("database initialization failed after retries: %w", retryErr)
			return
		}
		logger.LogDB("SF DB connection pool initialized successfully.")

		_, execErrServices := pool.Exec(ctx, `
			CREATE TABLE IF NOT EXISTS public.services (
				service_id      UUID        PRIMARY KEY DEFAULT gen_random_uuid(),
				project_id      UUID        NOT NULL,
				name            TEXT        NOT NULL,
				description     TEXT,
				github_repo_url TEXT,
				created_by      UUID,
				type            TEXT,
				created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
				updated_at      TIMESTAMPTZ
			);
		`)
		if execErrServices != nil {
			logger.LogDB("Warning: failed to create services table: %v", execErrServices)
		}

		_, execErrSummaries := pool.Exec(ctx, `
			CREATE TABLE IF NOT EXISTS public.summaries (
				summary_id        UUID        PRIMARY KEY DEFAULT gen_random_uuid(),
				service_id        UUID        NOT NULL REFERENCES public.services(service_id) ON DELETE CASCADE,
				content           TEXT        NOT NULL,
				version           SERIAL,
				status            TEXT        NOT NULL,
				is_active         BOOLEAN     NOT NULL DEFAULT TRUE,
				prompt_used       TEXT,
				total_tokens      INT,
				prompt_tokens     INT,
				completion_tokens INT,
				cost_usd          NUMERIC,
				model             TEXT,
				created_at        TIMESTAMPTZ NOT NULL DEFAULT NOW(),
				updated_at        TIMESTAMPTZ NOT NULL DEFAULT NOW(),
				is_approved       BOOLEAN     NOT NULL DEFAULT FALSE
			);
		`)
		if execErrSummaries != nil {
			logger.LogDB("Warning: failed to create summaries table: %v", execErrSummaries)
		}

		_, execErrComments := pool.Exec(ctx, `
			CREATE TABLE IF NOT EXISTS public.summary_comments (
				comment_id  UUID        PRIMARY KEY DEFAULT gen_random_uuid(),
				service_id  UUID        NOT NULL REFERENCES public.services(service_id) ON DELETE CASCADE,
				content     TEXT        NOT NULL,
				created_by  UUID,
				created_at  TIMESTAMPTZ NOT NULL DEFAULT NOW()
			);
		`)
		if execErrComments != nil {
			logger.LogDB("Warning: failed to create summary_comments table: %v", execErrComments)
		}
	})

	return pool, err
}

func GetPool() *pgxpool.Pool { return pool }
func PoolReady() bool        { return pool != nil }

func CloseDB() {
	if pool != nil {
		pool.Close()
	}
}

func retry(ctx context.Context, maxAttempts int, initial, max time.Duration, op func() error, log func(string, ...any)) error {
	backoff := initial
	var err error
	for i := 1; i <= maxAttempts; i++ {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		err = op()
		if err == nil {
			return nil
		}
		if i == maxAttempts {
			break
		}
		jitter := time.Duration(rand.Int63n(int64(backoff / 5)))
		sleep := backoff + jitter
		if sleep > max {
			sleep = max
		}
		log("Attempt %d failed: %v. Retrying in %v...", i, err, sleep)
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(sleep):
		}
		backoff *= 2
		if backoff > max {
			backoff = max
		}
	}
	return err
}
