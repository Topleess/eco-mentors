package handlers

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

func TestPublicVacancyListCarriesPersistedLegacyIndustry(t *testing.T) {
	pool := vacancyIndustryTestPool(t)
	ctx := t.Context()
	suffix := uuid.NewString()
	var industry, city string
	require.NoError(t, pool.QueryRow(ctx, `INSERT INTO vacancy_industries(slug,name,active) VALUES($1,'Historical industry',false) RETURNING id`, "legacy-"+suffix).Scan(&industry))
	require.NoError(t, pool.QueryRow(ctx, `INSERT INTO vacancy_cities(slug,name) VALUES($1,'City') RETURNING id`, "city-"+suffix).Scan(&city))
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), `DELETE FROM vacancies WHERE industry_id=$1`, industry)
		_, _ = pool.Exec(context.Background(), `DELETE FROM vacancy_industries WHERE id=$1`, industry)
		_, _ = pool.Exec(context.Background(), `DELETE FROM vacancy_cities WHERE id=$1`, city)
	})
	for _, status := range []string{"published", "archived", "draft"} {
		_, err := pool.Exec(ctx, `INSERT INTO vacancies(slug,industry_id,city_id,status,payload) VALUES($1,$2,$3,$4,'{}')`, status+"-"+suffix, industry, city, status)
		require.NoError(t, err)
	}
	r, _, _ := vacancyIndustryRoutes(t, pool)
	var result struct {
		Vacancies []struct{ Slug, Industry, IndustryID, Status string }
	}
	require.NoError(t, json.Unmarshal(vacancyIndustryRequest(t, r, "GET", "/vacancies", nil, "", "", 200), &result))
	found := map[string]bool{}
	for _, v := range result.Vacancies {
		if v.IndustryID == industry {
			require.Equal(t, "Historical industry", v.Industry)
			found[v.Status] = true
		}
	}
	require.Equal(t, map[string]bool{"published": true, "archived": true}, found)
	require.NotContains(t, string(vacancyIndustryRequest(t, r, "GET", "/vacancies/dictionaries", nil, "", "", 200)), industry)
}
