package handlers

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/openmentor-io/openmentor/api/pkg/jwt"
	"github.com/stretchr/testify/require"
)

func TestVacancyIndustryChoicesExcludeLegacyWithoutDeletingIt(t *testing.T) {
	pool := vacancyIndustryTestPool(t)
	ctx := t.Context()
	suffix := uuid.NewString()
	legacyName := "Legacy industry " + suffix
	var legacyID, vacancyID, cityID string
	require.NoError(t, pool.QueryRow(ctx, `INSERT INTO vacancy_industries (slug,name) VALUES ($1,$2) RETURNING id`, "legacy-"+suffix, legacyName).Scan(&legacyID))
	t.Cleanup(func() { _, _ = pool.Exec(context.Background(), `DELETE FROM vacancy_industries WHERE id=$1`, legacyID) })
	require.NoError(t, pool.QueryRow(ctx, `INSERT INTO vacancy_cities (slug,name) VALUES ($1,'Test city') RETURNING id`, "city-"+suffix).Scan(&cityID))
	t.Cleanup(func() { _, _ = pool.Exec(context.Background(), `DELETE FROM vacancy_cities WHERE id=$1`, cityID) })
	require.NoError(t, pool.QueryRow(ctx, `INSERT INTO vacancies (slug,industry_id,city_id,status,payload) VALUES ($1,$2,$3,'published','{}') RETURNING id`, "job-"+suffix, legacyID, cityID).Scan(&vacancyID))
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), `DELETE FROM vacancies WHERE id=$1 OR slug=$2`, vacancyID, "new-job-"+suffix)
	})

	r, admin, _ := vacancyIndustryRoutes(t, pool)
	for _, route := range []struct{ path, key, token string }{
		{"/vacancies/dictionaries", "industries", ""},
		{"/admin/vacancy-industries", "items", admin},
	} {
		t.Run(route.key, func(t *testing.T) {
			var data map[string][]struct{ Name string }
			body := vacancyIndustryRequest(t, r, "GET", route.path, nil, "admin_session", route.token, 200)
			require.NoError(t, json.Unmarshal(body, &data))
			var names []string
			for _, item := range data[route.key] {
				names = append(names, item.Name)
			}
			require.ElementsMatch(t, vacancySheetIndustries, names)
		})
	}
	var detail struct {
		Vacancy struct{ Industry, IndustryID string }
	}
	require.NoError(t, json.Unmarshal(vacancyIndustryRequest(t, r, "GET", "/vacancies/job-"+suffix, nil, "", "", 200), &detail))
	require.Equal(t, legacyID, detail.Vacancy.IndustryID)
	require.Equal(t, legacyName, detail.Vacancy.Industry)

	write := gin.H{"slug": "job-" + suffix, "industryId": legacyID, "status": "draft", "version": 1}
	vacancyIndustryRequest(t, r, "PUT", "/admin/vacancies/"+vacancyID, write, "admin_session", admin, 200)
	var storedID string
	require.NoError(t, pool.QueryRow(ctx, `SELECT industry_id FROM vacancies WHERE id=$1`, vacancyID).Scan(&storedID))
	require.Equal(t, legacyID, storedID)
	write["slug"] = "new-job-" + suffix
	vacancyIndustryRequest(t, r, "POST", "/admin/vacancies", write, "admin_session", admin, 400)
}

func TestPublicVacancySubmissionCanOnlyAssignApprovedIndustry(t *testing.T) {
	pool := vacancyIndustryTestPool(t)
	ctx := t.Context()
	suffix := uuid.NewString()
	contact := suffix + "@example.test"
	var legacyID string
	require.NoError(t, pool.QueryRow(ctx, `INSERT INTO vacancy_industries (slug,name) VALUES ($1,'Legacy industry') RETURNING id`, "legacy-"+suffix).Scan(&legacyID))
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), `DELETE FROM vacancies WHERE id IN (SELECT vacancy_id FROM vacancy_applications WHERE contact=$1)`, contact)
		_, _ = pool.Exec(context.Background(), `DELETE FROM vacancy_industries WHERE id=$1`, legacyID)
	})
	r, _, mentor := vacancyIndustryRoutes(t, pool)
	for _, tc := range []struct{ name, token, industryID string }{
		{"anonymous without ID", "", ""},
		{"mentor with legacy ID", mentor, legacyID},
	} {
		t.Run(tc.name, func(t *testing.T) {
			vacancyIndustryRequest(t, r, "POST", "/vacancies/applications", gin.H{"industryId": tc.industryID, "industry": "Unapproved name", "contact": contact, "captchaToken": "test", "consent": true}, "mentor_session", tc.token, 400)
		})
	}
	var writes int
	require.NoError(t, pool.QueryRow(ctx, `SELECT count(*) FROM vacancy_applications WHERE contact=$1`, contact).Scan(&writes))
	require.Zero(t, writes)
}

func TestOnlyAdministratorCanCreateIndustryChoice(t *testing.T) {
	pool := vacancyIndustryTestPool(t)
	ctx := t.Context()
	r, admin, mentor := vacancyIndustryRoutes(t, pool)
	tm := jwt.NewTokenManager(strings.Repeat("t", 64), "vacancy-industry", 1)
	moderator, err := tm.GenerateTokenWithRole(uuid.NewString(), 0, "moderator@example.test", "Test moderator", "moderator", 1)
	require.NoError(t, err)
	slug := "approved-" + uuid.NewString()
	name := "New choice " + slug
	contact := slug + "@example.test"
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), `DELETE FROM vacancies WHERE id IN (SELECT vacancy_id FROM vacancy_applications WHERE contact=$1)`, contact)
		_, _ = pool.Exec(context.Background(), `DELETE FROM vacancy_industries WHERE slug=$1`, slug)
	})
	write := gin.H{"slug": slug, "name": name, "active": true}
	const adminPath = "/admin/vacancy-industries"
	vacancyIndustryRequest(t, r, "POST", adminPath, write, "", "", 401)
	vacancyIndustryRequest(t, r, "POST", adminPath, write, "mentor_session", mentor, 401)
	vacancyIndustryRequest(t, r, "POST", adminPath, write, "admin_session", mentor, 401)
	vacancyIndustryRequest(t, r, "POST", adminPath, write, "admin_session", moderator, 403)
	var count int
	require.NoError(t, pool.QueryRow(ctx, `SELECT count(*) FROM vacancy_industries WHERE slug=$1`, slug).Scan(&count))
	require.Zero(t, count)
	var created struct{ Item struct{ ID, Name string } }
	require.NoError(t, json.Unmarshal(vacancyIndustryRequest(t, r, "POST", adminPath, write, "admin_session", admin, 201), &created))
	require.NotEmpty(t, created.Item.ID)
	require.Equal(t, name, created.Item.Name)
	require.Contains(t, string(vacancyIndustryRequest(t, r, "GET", "/vacancies/dictionaries", nil, "", "", 200)), created.Item.ID)
	vacancyIndustryRequest(t, r, "POST", "/vacancies/applications", gin.H{"industryId": created.Item.ID, "contact": contact, "captchaToken": "test", "consent": true}, "mentor_session", mentor, 201)
	var savedID string
	require.NoError(t, pool.QueryRow(ctx, `SELECT v.industry_id FROM vacancies v JOIN vacancy_applications a ON a.vacancy_id=v.id WHERE a.contact=$1`, contact).Scan(&savedID))
	require.Equal(t, created.Item.ID, savedID)
}

func vacancyIndustryRoutes(t *testing.T, pool *pgxpool.Pool) (*gin.Engine, string, string) {
	t.Helper()
	r := gin.New()
	tm := jwt.NewTokenManager(strings.Repeat("t", 64), "vacancy-industry", 1)
	admin, err := tm.GenerateTokenWithRole(uuid.NewString(), 0, "admin@example.test", "Test admin", "admin", 1)
	require.NoError(t, err)
	mentor, err := tm.GenerateToken(uuid.NewString(), 0, "mentor@example.test", "Test mentor", 1)
	require.NoError(t, err)
	RegisterVacancyRoutes(r, pool, tm, nil, "", false, acceptedVacancyCaptcha{})
	return r, admin, mentor
}

func vacancyIndustryRequest(t *testing.T, r *gin.Engine, method, path string, payload gin.H, cookie, token string, status int) []byte {
	t.Helper()
	body, err := json.Marshal(payload)
	require.NoError(t, err)
	req := httptest.NewRequest(method, "/api/v1"+path, bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.AddCookie(&http.Cookie{Name: cookie, Value: token})
	}
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	require.Equal(t, status, w.Code, w.Body.String())
	return w.Body.Bytes()
}
