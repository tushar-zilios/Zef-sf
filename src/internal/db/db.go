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

		_, _ = pool.Exec(ctx, `
			CREATE TABLE IF NOT EXISTS public.feature_lists (
				feature_list_id UUID        PRIMARY KEY DEFAULT gen_random_uuid(),
				project_id      UUID        NOT NULL,
				version         INT         NOT NULL DEFAULT 1,
				snapshot        JSONB       NOT NULL DEFAULT '{"features":[]}',
				status          TEXT        NOT NULL DEFAULT 'pending',
				prompt_used     TEXT,
				total_tokens    INT,
				cost_usd        NUMERIC,
				model           TEXT,
				created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
				updated_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
				is_approved     BOOLEAN     NOT NULL DEFAULT FALSE
			);
		`)

		// Drop is_active from feature_lists (moved to feature_list_versions)
		_, _ = pool.Exec(ctx, `ALTER TABLE public.feature_lists DROP COLUMN IF EXISTS is_active;`)

		// Deduplicate: keep only latest version per project before adding unique constraint
		_, _ = pool.Exec(ctx, `
			DELETE FROM public.feature_lists
			WHERE feature_list_id NOT IN (
				SELECT DISTINCT ON (project_id) feature_list_id
				FROM public.feature_lists
				ORDER BY project_id, version DESC
			);
		`)

		_, _ = pool.Exec(ctx, `
			CREATE UNIQUE INDEX IF NOT EXISTS feature_lists_project_id_uidx
			ON public.feature_lists(project_id);
		`)

		_, _ = pool.Exec(ctx, `
			CREATE TABLE IF NOT EXISTS public.feature_list_versions (
				feature_list_version_id UUID        PRIMARY KEY DEFAULT gen_random_uuid(),
				feature_list_id         UUID        NOT NULL REFERENCES public.feature_lists(feature_list_id) ON DELETE CASCADE,
				project_id              UUID        NOT NULL,
				snapshot                JSONB       NOT NULL DEFAULT '{"features":[]}',
				version                 INT         NOT NULL,
				change_reason           TEXT,
				prompt_used             TEXT,
				total_tokens            INT,
				cost_usd                NUMERIC,
				model                   TEXT,
				created_at              TIMESTAMPTZ NOT NULL DEFAULT NOW(),
				is_approved             BOOLEAN     NOT NULL DEFAULT FALSE,
				is_active               BOOLEAN     NOT NULL DEFAULT FALSE
			);
		`)

		_, _ = pool.Exec(ctx, `ALTER TABLE public.feature_list_versions ADD COLUMN IF NOT EXISTS is_active BOOLEAN NOT NULL DEFAULT false;`)

		_, _ = pool.Exec(ctx, `
			CREATE TABLE IF NOT EXISTS public.coding_conventions (
				coding_convention_id uuid DEFAULT gen_random_uuid() NOT NULL,
				project_id           uuid NOT NULL,
				version              int  NOT NULL DEFAULT 1,
				status               public.generation_status DEFAULT 'pending' NOT NULL,
				prompt_used          text,
				total_tokens         int,
				cost_usd             numeric(10,6),
				model                text,
				created_at           timestamptz DEFAULT now() NOT NULL,
				updated_at           timestamptz DEFAULT now() NOT NULL,
				is_approved          bool DEFAULT false,
				CONSTRAINT coding_conventions_pkey PRIMARY KEY (coding_convention_id)
			);
		`)

		_, _ = pool.Exec(ctx, `ALTER TABLE public.coding_conventions DROP COLUMN IF EXISTS is_active;`)

		_, _ = pool.Exec(ctx, `
			DELETE FROM public.coding_conventions
			WHERE coding_convention_id NOT IN (
				SELECT DISTINCT ON (project_id) coding_convention_id
				FROM public.coding_conventions
				ORDER BY project_id, version DESC
			);
		`)

		_, _ = pool.Exec(ctx, `
			CREATE UNIQUE INDEX IF NOT EXISTS coding_conventions_project_id_uidx
			ON public.coding_conventions(project_id);
		`)

		_, _ = pool.Exec(ctx, `
			CREATE TABLE IF NOT EXISTS public.coding_conventions_content (
				coding_convention_content_id uuid NOT NULL,
				coding_convention_id         uuid,
				tech_stack                   jsonb,
				architecture                 jsonb,
				folder_structure             jsonb,
				naming_conventions           jsonb,
				api_design                   jsonb,
				data_modeling                jsonb,
				error_handling               jsonb,
				logging                      jsonb,
				testing_strategy             jsonb,
				linting_and_formatting       jsonb,
				security_guidelines          jsonb,
				performance_rules            jsonb,
				environment_and_secrets      jsonb,
				dependency_management        jsonb,
				cicd                         jsonb,
				branching_strategy           jsonb,
				documentation_rules          jsonb,
				code_review_guidelines       jsonb,
				CONSTRAINT coding_conventions_content_pkey PRIMARY KEY (coding_convention_content_id)
			);
		`)

		_, _ = pool.Exec(ctx, `
			CREATE UNIQUE INDEX IF NOT EXISTS coding_conventions_content_conv_id_uidx
			ON public.coding_conventions_content(coding_convention_id);
		`)

		_, _ = pool.Exec(ctx, `
			CREATE TABLE IF NOT EXISTS public.modules (
				module_id          UUID         PRIMARY KEY DEFAULT gen_random_uuid(),
				service_id         UUID         NOT NULL REFERENCES public.services(service_id) ON DELETE CASCADE,
				name               TEXT         NOT NULL,
				description        TEXT,
				module_type        TEXT         NOT NULL DEFAULT 'independent',
				is_optimized       BOOLEAN      NOT NULL DEFAULT false,
				optimization_notes TEXT,
				version            INT          NOT NULL DEFAULT 1,
				status             TEXT         NOT NULL DEFAULT 'pending',
				total_tokens       INT,
				cost_usd           NUMERIC(10,6),
				model              TEXT,
				created_at         TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
				updated_at         TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
				is_approved        BOOLEAN      NOT NULL DEFAULT false,
				prompt_used        TEXT
			);
		`)

		_, _ = pool.Exec(ctx, `
			CREATE UNIQUE INDEX IF NOT EXISTS modules_service_id_name_uidx ON public.modules(service_id, name);
		`)

		_, _ = pool.Exec(ctx, `
			CREATE INDEX IF NOT EXISTS idx_modules_service ON public.modules(service_id);
		`)

		_, _ = pool.Exec(ctx, `
			CREATE TABLE IF NOT EXISTS public.module_features (
				module_feature_id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
				module_id         UUID NOT NULL REFERENCES public.modules(module_id) ON DELETE CASCADE,
				feature_id        TEXT NOT NULL,
				service_id        UUID NOT NULL
			);
		`)

		_, _ = pool.Exec(ctx, `
			CREATE UNIQUE INDEX IF NOT EXISTS module_features_module_feature_uidx ON public.module_features(module_id, feature_id);
		`)

		_, _ = pool.Exec(ctx, `
			CREATE TABLE IF NOT EXISTS public.module_versions (
				module_version_id UUID        PRIMARY KEY DEFAULT gen_random_uuid(),
				module_id         UUID        NOT NULL REFERENCES public.modules(module_id) ON DELETE CASCADE,
				service_id        UUID        NOT NULL,
				content           JSONB       NOT NULL,
				version           INT         NOT NULL,
				change_reason     TEXT,
				total_tokens      INT,
				cost_usd          NUMERIC(10,6),
				model             TEXT,
				created_at        TIMESTAMPTZ NOT NULL DEFAULT NOW(),
				is_approved       BOOLEAN     NOT NULL DEFAULT false,
				is_active         BOOLEAN     NOT NULL DEFAULT false
			);
		`)

		_, _ = pool.Exec(ctx, `
			CREATE TABLE IF NOT EXISTS public.coding_convention_versions (
				coding_convention_version_id uuid DEFAULT gen_random_uuid() NOT NULL,
				coding_convention_id         uuid NOT NULL,
				project_id                   uuid NOT NULL,
				content                      jsonb NOT NULL,
				version                      int  NOT NULL,
				change_reason                text,
				total_tokens                 int,
				cost_usd                     numeric(10,6),
				model                        text,
				created_at                   timestamptz DEFAULT now() NOT NULL,
				is_approved                  bool DEFAULT false,
				is_active                    bool DEFAULT false NOT NULL,
				CONSTRAINT coding_convention_versions_pkey PRIMARY KEY (coding_convention_version_id)
			);
		`)

		_, _ = pool.Exec(ctx, `
			CREATE TABLE IF NOT EXISTS public.db_tables (
				db_table_id  UUID        PRIMARY KEY DEFAULT gen_random_uuid(),
				service_id   UUID        NOT NULL,
				table_name   TEXT        NOT NULL,
				description  TEXT,
				version      INT         NOT NULL DEFAULT 1,
				status       TEXT        NOT NULL DEFAULT 'pending',
				is_active    BOOLEAN     NOT NULL DEFAULT true,
				total_tokens INT,
				cost_usd     NUMERIC(10,6),
				model        TEXT,
				created_at   TIMESTAMPTZ NOT NULL DEFAULT NOW(),
				updated_at   TIMESTAMPTZ NOT NULL DEFAULT NOW(),
				is_approved  BOOLEAN     DEFAULT false,
				prompt_used  TEXT
			);
			CREATE INDEX IF NOT EXISTS idx_dbtables_service ON public.db_tables(service_id, is_active);
		`)

		_, _ = pool.Exec(ctx, `
			CREATE TABLE IF NOT EXISTS public.db_columns (
				db_column_id      UUID    PRIMARY KEY DEFAULT gen_random_uuid(),
				db_table_id       UUID    NOT NULL,
				service_id        UUID    NOT NULL,
				column_name       TEXT    NOT NULL,
				column_type       TEXT    NOT NULL,
				custom_type       TEXT,
				is_nullable       BOOLEAN NOT NULL DEFAULT true,
				is_primary_key    BOOLEAN NOT NULL DEFAULT false,
				is_unique         BOOLEAN NOT NULL DEFAULT false,
				is_indexed        BOOLEAN NOT NULL DEFAULT false,
				default_value     TEXT,
				foreign_key_table TEXT,
				foreign_key_col   TEXT,
				description       TEXT,
				sort_order        INT,
				created_at        TIMESTAMPTZ NOT NULL DEFAULT NOW()
			);
		`)

		_, _ = pool.Exec(ctx, `
			CREATE TABLE IF NOT EXISTS public.db_table_versions (
				db_table_version_id UUID        PRIMARY KEY DEFAULT gen_random_uuid(),
				db_table_id         UUID        NOT NULL,
				service_id          UUID        NOT NULL,
				snapshot            JSONB       NOT NULL,
				version             INT         NOT NULL,
				change_reason       TEXT,
				total_tokens        INT,
				cost_usd            NUMERIC(10,6),
				created_at          TIMESTAMPTZ NOT NULL DEFAULT NOW(),
				is_approved         BOOLEAN     DEFAULT false
			);
		`)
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
