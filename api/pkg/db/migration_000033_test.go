package db

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/stretchr/testify/require"
)

const (
	m33Up    = "000033_vacancy_industry_choices.up.sql"
	m33Down  = "000033_vacancy_industry_choices.down.sql"
	m33Grant = `GRANT SELECT (id, name, active), INSERT (slug, name, active), REFERENCES (id)
ON public.vacancy_industries TO om_migrate`
	m33Revoke = `REVOKE SELECT (id, name, active), INSERT (slug, name, active), REFERENCES (id)
ON public.vacancy_industries FROM om_migrate`
)

type m33DB interface {
	Exec(context.Context, string, ...any) (pgconn.CommandTag, error)
	QueryRow(context.Context, string, ...any) pgx.Row
}

func TestMigration33OuterRollback(t *testing.T) {
	admin, config := m33Baseline(t, "000031")
	scoped := m33Scoped(t, admin, config)
	before := m33Dictionary(t, admin)
	ctx := t.Context()
	outer, err := scoped.Begin(ctx)
	require.NoError(t, err)
	t.Cleanup(func() { _ = outer.Rollback(context.Background()) })
	nested, err := outer.Begin(ctx)
	require.NoError(t, err)
	m33Exec(t, nested, m33SQL(t, m33Up))
	m33Ledger(t, nested, 31, false) // SQL leaves version bookkeeping to the caller.
	m33Exec(t, nested, `UPDATE public.schema_migrations SET version = 33`)
	m33AssertChoices(t, nested)
	m33AssertChoiceTableMissing(t, admin) // A second connection must not see the uncommitted DDL.
	m33Ledger(t, admin, 31, false)
	require.NoError(t, nested.Commit(ctx))
	require.NoError(t, outer.Rollback(ctx))

	m33Ledger(t, admin, 31, false)
	m33AssertChoiceTableMissing(t, admin)
	require.Equal(t, before, m33Dictionary(t, admin), "rollback must undo fallback dictionary inserts too")
	m33AssertLegacyVacancy(t, admin)
}

func TestMigration33ScopedUpgrade(t *testing.T) {
	admin, config := m33Baseline(t, "000031")
	scoped := m33Scoped(t, admin, config)
	stage := m33Stage(t, "000033", "")
	require.NoError(t, m33Run(t, stage, scoped.Config()))
	m33Ledger(t, admin, 33, false)
	m33AssertChoices(t, admin)
	m33AssertLegacyVacancy(t, admin)
	m33Row(t, admin, `SELECT name = E'	esg  ' AND active FROM public.vacancy_industries WHERE id = 'm33-normalized'`, true)
	m33Row(t, admin, `SELECT name = E' логистика	 ' AND active FROM public.vacancy_industries WHERE id = 'm33-logistics'`, true)
	m33Exec(t, admin, m33Revoke)
	m33Row(t, scoped, `SELECT has_any_column_privilege('public.vacancy_industries', 'SELECT, INSERT, REFERENCES')`, false)
	require.NoError(t, m33Run(t, stage, scoped.Config()), "a no-op rerun needs no transient seed grants")
	m33Ledger(t, admin, 33, false)

	// The default grants must exist on other tables, but not leak to the new allowlist.
	m33Row(t, admin, `SELECT
		has_table_privilege('om_worker', 'public.vacancies', 'SELECT')
		AND has_table_privilege('om_worker', 'public.vacancies', 'UPDATE')`, true)
	m33Row(t, admin, `SELECT (SELECT relowner FROM pg_class
		WHERE oid = 'public.vacancy_industry_choices'::regclass) = 'om_migrate'::regrole`, true)
	m33Row(t, admin, `SELECT
		has_table_privilege('om_api', 'public.vacancy_industry_choices', 'SELECT')
		AND has_column_privilege('om_api', 'public.vacancy_industry_choices', 'industry_id', 'INSERT')
		AND NOT has_column_privilege('om_api', 'public.vacancy_industry_choices', 'sheet_name', 'INSERT')
		AND NOT has_table_privilege('om_api', 'public.vacancy_industry_choices', 'UPDATE, DELETE, TRUNCATE, REFERENCES, TRIGGER')
		AND NOT has_any_column_privilege('om_api', 'public.vacancy_industry_choices', 'UPDATE, REFERENCES')
		AND NOT has_table_privilege('om_worker', 'public.vacancy_industry_choices', 'SELECT, INSERT, UPDATE, DELETE, TRUNCATE, REFERENCES, TRIGGER')
		AND NOT has_any_column_privilege('om_worker', 'public.vacancy_industry_choices', 'SELECT, INSERT, UPDATE, REFERENCES')`, true)

	// Exercise the API's actual dictionary-and-choice insert shape under its runtime role.
	tx, err := admin.Begin(t.Context())
	require.NoError(t, err)
	t.Cleanup(func() { _ = tx.Rollback(context.Background()) })
	m33Exec(t, tx, `SET LOCAL ROLE om_api`)
	m33Row(t, tx, `WITH created AS (
		INSERT INTO public.vacancy_industries (slug, name, active)
		VALUES ('m33-created-by-api', 'API choice', true) RETURNING id)
		INSERT INTO public.vacancy_industry_choices (industry_id) SELECT id FROM created RETURNING industry_id <> ''`, true)
	m33Row(t, tx, `SELECT count(*) = 1 FROM public.vacancy_industry_choices c
		JOIN public.vacancy_industries i ON i.id = c.industry_id
		WHERE i.slug = 'm33-created-by-api' AND c.sheet_name IS NULL`, true)
	require.NoError(t, tx.Rollback(t.Context()))

	// Down removes only the choice table and remains safe inside an outer transaction.
	before := m33Dictionary(t, admin)
	downTx, err := scoped.Begin(t.Context())
	require.NoError(t, err)
	t.Cleanup(func() { _ = downTx.Rollback(context.Background()) })
	m33Exec(t, downTx, m33SQL(t, m33Down))
	m33AssertChoiceTableMissing(t, downTx)
	require.NoError(t, downTx.Rollback(t.Context()))
	m33AssertChoices(t, admin)
	require.Equal(t, before, m33Dictionary(t, admin))
	m33AssertLegacyVacancy(t, admin)
}

func TestMigration33LateFailure(t *testing.T) {
	admin, config := m33Baseline(t, "000032")
	// Make the final statement insert another dictionary entry as well as choices.
	result, err := admin.Exec(t.Context(), `UPDATE public.vacancy_industries SET active = false WHERE name = 'Энергетика, ЖКХ'`)
	require.NoError(t, err)
	require.EqualValues(t, 1, result.RowsAffected())
	scoped := m33Scoped(t, admin, config)
	before := m33Dictionary(t, admin)
	stage := m33Stage(t, "000033", "\nSELECT 1 / 0;\n")
	require.ErrorContains(t, m33Run(t, stage, scoped.Config()), "division by zero")
	// golang-migrate persists a dirty marker independently, never a clean 33.
	m33Ledger(t, admin, 33, true)
	m33AssertChoiceTableMissing(t, admin)
	require.Equal(t, before, m33Dictionary(t, admin))
	m33AssertLegacyVacancy(t, admin)
	require.ErrorContains(t, m33Run(t, m33Stage(t, "000033", ""), scoped.Config()), "Dirty database version 33")
}

func m33Baseline(t *testing.T, version string) (*pgx.Conn, *pgx.ConnConfig) {
	t.Helper()
	dsn := os.Getenv("OPENMENTOR_MIGRATION_33_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("run api/scripts/migration-000033-test.sh for an isolated PostgreSQL fixture")
	}
	config, err := pgx.ParseConfig(dsn)
	require.NoError(t, err)
	require.Equal(t, "127.0.0.1", config.Host)
	require.EqualValues(t, 5432, config.Port)
	require.Equal(t, "openmentor_m33_test", config.Database)
	require.Empty(t, config.Fallbacks)
	admin := m33Connect(t, config)
	m33Row(t, admin, `SELECT to_regclass('public.schema_migrations') IS NULL
		AND NOT EXISTS (SELECT FROM pg_roles WHERE rolname IN ('om_api','om_worker','om_backup','om_migrate','om_monitor_ro'))`, true)
	require.NoError(t, m33Run(t, m33Stage(t, version, ""), config))
	m33Exec(t, admin, `INSERT INTO public.vacancy_industries (id, slug, name, active) VALUES
		('m33-legacy', 'm33-legacy', 'Нефть и газ', false), ('m33-exact', 'm33-exact', 'ESG', true),
		('m33-normalized', 'm33-normalized', E'	esg  ', true),
		('m33-logistics', 'm33-logistics', E' логистика	 ', true);
		INSERT INTO public.vacancy_cities (id, slug, name) VALUES ('m33-city', 'm33-city', 'Fixture City');
		INSERT INTO public.vacancies (id, slug, industry_id, city_id, status, payload)
		VALUES ('m33-job', 'm33-job', 'm33-legacy', 'm33-city', 'draft', '{}')`)
	return admin, config
}

func m33Scoped(t *testing.T, admin *pgx.Conn, config *pgx.ConnConfig) *pgx.Conn {
	t.Helper()
	m33Row(t, admin, `SELECT (SELECT relowner FROM pg_class
		WHERE oid = 'public.vacancy_industries'::regclass) = current_user::regrole`, true)
	m33Row(t, admin, `SELECT NOT has_any_column_privilege('om_migrate', 'public.vacancy_industries', 'SELECT, INSERT, REFERENCES')`, true)
	m33Exec(t, admin, `ALTER ROLE om_migrate LOGIN`)
	m33Exec(t, admin, m33Grant)
	scoped := config.Copy()
	scoped.User = "om_migrate"
	scoped.Password = ""
	conn := m33Connect(t, scoped)
	m33Row(t, conn, `SELECT session_user = 'om_migrate' AND NOT rolsuper AND NOT rolcreaterole
		AND NOT has_table_privilege('public.vacancy_industries', 'SELECT, INSERT, UPDATE, DELETE, REFERENCES')
		FROM pg_roles WHERE rolname = current_user`, true)
	return conn
}

func m33Connect(t *testing.T, config *pgx.ConnConfig) *pgx.Conn {
	t.Helper()
	conn, err := pgx.ConnectConfig(t.Context(), config)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, conn.Close(context.Background())) })
	return conn
}

func m33Stage(t *testing.T, through, suffix string) string {
	t.Helper()
	stage := t.TempDir()
	dir := filepath.Join(stage, "migrations")
	require.NoError(t, os.Mkdir(dir, 0700))
	files, err := filepath.Glob("../../migrations/*.sql")
	require.NoError(t, err)
	require.NotEmpty(t, files)
	for _, file := range files {
		name := filepath.Base(file)
		version, _, ok := strings.Cut(name, "_")
		if !ok || version > through {
			continue
		}
		sql := m33SQL(t, name)
		if name == m33Up {
			sql += suffix
		}
		require.NoError(t, os.WriteFile(filepath.Join(dir, name), []byte(sql), 0600))
	}
	return stage
}

func m33Run(t *testing.T, stage string, config *pgx.ConnConfig) error {
	t.Helper()
	binary := os.Getenv("OPENMENTOR_MIGRATION_33_TEST_BINARY")
	require.True(t, filepath.IsAbs(binary), "requires absolute path to the real cmd/migrate binary")
	cmd := exec.CommandContext(t.Context(), binary)
	cmd.Dir = stage
	cmd.Env = append(os.Environ(), "DATABASE_URL=postgres://"+config.User+"@127.0.0.1:5432/openmentor_m33_test?sslmode=disable")
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("cmd/migrate: %w: %s", err, out)
	}
	return nil
}

func m33SQL(t *testing.T, name string) string {
	t.Helper()
	sql, err := os.ReadFile(filepath.Join("..", "..", "migrations", name))
	require.NoError(t, err)
	return string(sql)
}

func m33Exec(t *testing.T, q m33DB, sql string) {
	t.Helper()
	_, err := q.Exec(t.Context(), sql)
	require.NoError(t, err)
}

func m33Row(t *testing.T, q m33DB, sql string, expected bool) {
	t.Helper()
	var got bool
	require.NoError(t, q.QueryRow(t.Context(), sql).Scan(&got))
	require.Equal(t, expected, got, "%s", sql)
}

func m33Dictionary(t *testing.T, q m33DB) string {
	t.Helper()
	var got string
	require.NoError(t, q.QueryRow(t.Context(), `SELECT jsonb_agg(to_jsonb(i) ORDER BY id)::text FROM public.vacancy_industries i`).Scan(&got))
	return got
}

func m33AssertLegacyVacancy(t *testing.T, q m33DB) {
	t.Helper()
	m33Row(t, q, `SELECT industry_id = 'm33-legacy' AND i.name = 'Нефть и газ' AND NOT i.active
		FROM public.vacancies v JOIN public.vacancy_industries i ON i.id = v.industry_id WHERE v.id = 'm33-job'`, true)
}

func m33AssertChoices(t *testing.T, q m33DB) {
	t.Helper()
	m33Row(t, q, `SELECT count(*) = 12 AND count(DISTINCT sheet_name) = 12
		AND bool_and(i.active) AND bool_or(c.sheet_name = 'ESG' AND c.industry_id = 'm33-exact')
		AND bool_or(c.sheet_name = 'Логистика' AND c.industry_id = 'm33-logistics')
		FROM public.vacancy_industry_choices c JOIN public.vacancy_industries i ON i.id = c.industry_id`, true)
}

func m33AssertChoiceTableMissing(t *testing.T, q m33DB) {
	t.Helper()
	m33Row(t, q, `SELECT to_regclass('public.vacancy_industry_choices') IS NULL`, true)
}

func m33Ledger(t *testing.T, q m33DB, version int, dirty bool) {
	t.Helper()
	var gotVersion int
	var gotDirty bool
	require.NoError(t, q.QueryRow(t.Context(), `SELECT version, dirty FROM public.schema_migrations`).Scan(&gotVersion, &gotDirty))
	require.Equal(t, version, gotVersion)
	require.Equal(t, dirty, gotDirty)
}
