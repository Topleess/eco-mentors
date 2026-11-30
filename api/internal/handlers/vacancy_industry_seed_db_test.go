package handlers

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/openmentor-io/openmentor/api/test/dbtest"
	"github.com/stretchr/testify/require"
)

// Row 2 of the client spreadsheet, excluding the top-left row label.
var vacancySheetIndustries = []string{
	"Добывающая, Нефть и газ",
	"Нефть и газ",
	"Металургия",
	"Тяжелое машиностроение,промышленное оборудование",
	"Сельское хозяйство, продукты питания",
	"ESG",
	"Химическое производство, удобрения, медицина",
	"Строительство, недвижимость, эксплуатация, проектирование",
	"Логистика",
	"Энергетика, ЖКХ",
	"Услуги для бизнеса",
	"Государственные организации и образовательные учереждения",
}

func TestVacancyIndustryDictionaryIncludesSpreadsheetHeaders(t *testing.T) {
	pool := vacancyIndustryTestPool(t)
	r := gin.New()
	RegisterVacancyRoutes(r, pool, nil, nil, "", false)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/v1/vacancies/dictionaries", http.NoBody))
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	var result struct {
		Industries []struct {
			ID     string
			Name   string
			Active bool
		}
	}
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &result))
	for _, name := range vacancySheetIndustries {
		matches := 0
		for _, item := range result.Industries {
			if item.Name == name {
				require.NotEmpty(t, item.ID)
				require.True(t, item.Active)
				matches++
			}
		}
		require.Equal(t, 1, matches, "spreadsheet industry %q", name)
	}
}

func TestVacancyIndustryMigrationKeepsInactiveReferencesAndAddsActiveChoices(t *testing.T) {
	pool := vacancyIndustryTestPool(t)
	ctx := t.Context()
	tx, err := pool.Begin(ctx)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, tx.Rollback(context.Background())) })

	// Turn seeded entries into legacy fixtures without changing shared test state.
	const exact = "Добывающая, Нефть и газ"
	const normalized = "Нефть и газ"
	const inactiveVariant = "	Нефть  и	газ "
	const activeVariant = "	esg "
	setLegacy := func(seed, legacy string, active bool) string {
		t.Helper()
		var id string
		require.NoError(t, tx.QueryRow(ctx, `UPDATE vacancy_industries
			SET name=$2, active=$3 WHERE name=$1 AND active RETURNING id`, seed, legacy, active).Scan(&id))
		return id
	}
	exactID := setLegacy(exact, exact, false)
	variantID := setLegacy(normalized, inactiveVariant, false)
	activeID := setLegacy("ESG", activeVariant, true)
	var vacancyID string
	require.NoError(t, tx.QueryRow(ctx, `INSERT INTO vacancies (slug, industry_id, status, payload)
		VALUES ('industry-regression-' || gen_random_uuid()::text, $1, 'draft', '{}') RETURNING id`, exactID).Scan(&vacancyID))

	up, err := os.ReadFile("../../migrations/000032_vacancy_industry_dictionary.up.sql")
	require.NoError(t, err)
	down, err := os.ReadFile("../../migrations/000032_vacancy_industry_dictionary.down.sql")
	require.NoError(t, err)

	// Mirror a bootstrap through 31: vacancy_industries was created after 000012
	// transferred the then-existing objects to om_migrate.
	var ownedByBootstrap, elevated bool
	require.NoError(t, tx.QueryRow(ctx, `SELECT c.relowner = CURRENT_USER::regrole, r.rolsuper
		FROM pg_class c CROSS JOIN pg_roles r
		WHERE c.oid = 'public.vacancy_industries'::regclass AND r.rolname = 'om_migrate'`).Scan(&ownedByBootstrap, &elevated))
	require.True(t, ownedByBootstrap)
	require.False(t, elevated)
	probe, err := tx.Begin(ctx)
	require.NoError(t, err)
	_, err = probe.Exec(ctx, `SET LOCAL ROLE om_migrate`)
	require.NoError(t, err)
	_, denied := probe.Exec(ctx, string(up))
	require.NoError(t, probe.Rollback(ctx))
	var pgErr *pgconn.PgError
	require.ErrorAs(t, denied, &pgErr)
	require.Equal(t, "42501", pgErr.Code)
	require.Contains(t, pgErr.Message, "database-identities.md")
	require.Contains(t, pgErr.Hint, "SELECT (name, active) and INSERT (slug, name, active)")

	_, err = tx.Exec(ctx, `GRANT SELECT (name, active), INSERT (slug, name, active)
		ON public.vacancy_industries TO om_migrate`)
	require.NoError(t, err)
	apply := func(sql []byte) {
		t.Helper()
		_, err := tx.Exec(ctx, `SET LOCAL ROLE om_migrate`)
		require.NoError(t, err)
		_, err = tx.Exec(ctx, string(sql))
		require.NoError(t, err)
		_, err = tx.Exec(ctx, `RESET ROLE`)
		require.NoError(t, err)
	}
	assertEntry := func(id, wantName string, wantActive bool) {
		t.Helper()
		var name string
		var active bool
		require.NoError(t, tx.QueryRow(ctx, `SELECT name, active FROM vacancy_industries WHERE id=$1`, id).Scan(&name, &active))
		require.Equal(t, wantName, name)
		require.Equal(t, wantActive, active)
	}
	activeChoices := func(name string) []string {
		t.Helper()
		var ids []string
		require.NoError(t, tx.QueryRow(ctx, `SELECT COALESCE(array_agg(id ORDER BY id), ARRAY[]::text[])
			FROM vacancy_industries WHERE active AND name=$1`, name).Scan(&ids))
		return ids
	}

	apply(up)
	exactChoices := activeChoices(exact)
	normalizedChoices := activeChoices(normalized)
	require.Len(t, exactChoices, 1, "an exact inactive match must not suppress an active choice")
	require.Len(t, normalizedChoices, 1, "a normalized inactive match must not suppress an active choice")
	require.NotEqual(t, exactID, exactChoices[0])
	require.NotEqual(t, variantID, normalizedChoices[0])
	require.Empty(t, activeChoices("ESG"), "an active normalized match must not be duplicated")
	assertEntry(activeID, activeVariant, true)

	// Reapplying the seed, including after a rollback, preserves IDs and references.
	for _, sql := range [][]byte{up, down, up} {
		apply(sql)
		require.Equal(t, exactChoices, activeChoices(exact))
		require.Equal(t, normalizedChoices, activeChoices(normalized))
		require.Empty(t, activeChoices("ESG"))
		assertEntry(activeID, activeVariant, true)
		assertEntry(exactID, exact, false)
		assertEntry(variantID, inactiveVariant, false)
		var industryID string
		require.NoError(t, tx.QueryRow(ctx, `SELECT industry_id FROM vacancies WHERE id=$1`, vacancyID).Scan(&industryID))
		require.Equal(t, exactID, industryID)
	}
}

func vacancyIndustryTestPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	// Check the effective pgx destination before dbtest.Pool can bootstrap it.
	dsn := os.Getenv(dbtest.URLEnv)
	if dsn == "" {
		t.Skipf("%s is not set", dbtest.URLEnv)
	}
	config, err := pgxpool.ParseConfig(dsn)
	if err != nil || config.ConnConfig.Host != "127.0.0.1" || len(config.ConnConfig.Fallbacks) != 0 {
		t.Skip("requires the disposable vacancy industry test database")
	}
	c := config.ConnConfig
	local := c.Port == 5546 && c.Database == "openmentor_research_test"
	ci := c.Port == 5432 && c.Database == "openmentor_test" // CI / API service container.
	if !local && !ci {
		t.Skip("requires 127.0.0.1:5546/openmentor_research_test or CI's 127.0.0.1:5432/openmentor_test")
	}
	return dbtest.Pool(t)
}
