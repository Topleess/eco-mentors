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
	"github.com/openmentor-io/openmentor/api/pkg/jwt"
	"github.com/openmentor-io/openmentor/api/test/dbtest"
	"github.com/stretchr/testify/require"
)

func TestVacancyUpdatePublicLink(t *testing.T) {
	pool := dbtest.Pool(t)
	ctx := t.Context()
	slug := "link-test-" + uuid.NewString()
	var industry, city, id string
	require.NoError(t, pool.QueryRow(ctx, `INSERT INTO vacancy_industries(slug,name) VALUES ($1,'Test industry') RETURNING id`, slug).Scan(&industry))
	t.Cleanup(func() { _, _ = pool.Exec(context.Background(), `DELETE FROM vacancy_industries WHERE id=$1`, industry) })
	require.NoError(t, pool.QueryRow(ctx, `INSERT INTO vacancy_cities(slug,name) VALUES ($1,'Test city') RETURNING id`, slug).Scan(&city))
	t.Cleanup(func() { _, _ = pool.Exec(context.Background(), `DELETE FROM vacancy_cities WHERE id=$1`, city) })

	// A pre-link record, as stored before sourceUrl was added to vacancy writes.
	payload := gin.H{"slug": slug, "title": "Fictional vacancy", "company": "Fictional company", "workFormat": "remote", "employment": "fullTime", "experience": "middle", "industryId": industry, "cityId": city, "status": "published", "description": "Synthetic role", "provenance": "manual"}
	require.NoError(t, pool.QueryRow(ctx, `INSERT INTO vacancies (slug,industry_id,city_id,status,payload) VALUES ($1,$2,$3,'published',$4) RETURNING id`, slug, industry, city, payload).Scan(&id))
	t.Cleanup(func() { _, _ = pool.Exec(context.Background(), `DELETE FROM vacancies WHERE id=$1`, id) })

	r := gin.New()
	tm := jwt.NewTokenManager(strings.Repeat("t", 64), "vacancy-tests", 1)
	RegisterVacancyRoutes(r, pool, tm, nil, "", false)
	token, err := tm.GenerateTokenWithRole(uuid.NewString(), 0, "admin@example.test", "Synthetic admin", "admin", 1)
	require.NoError(t, err)
	request := func(method, path string, value gin.H, authorized bool, code int) map[string]any {
		t.Helper()
		body, err := json.Marshal(value)
		require.NoError(t, err)
		req := httptest.NewRequest(method, "/api/v1"+path, bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		if authorized {
			req.AddCookie(&http.Cookie{Name: "admin_session", Value: token})
		}
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		require.Equal(t, code, w.Code, w.Body.String())
		var result map[string]any
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &result))
		return result
	}
	adminPath := "/admin/vacancies/" + id
	publicPath := "/vacancies/" + slug
	payload["version"] = 1
	link := "https://example.org/jobs/42?ref=eco&from=web#apply"
	payload["sourceUrl"] = " " + link + " "
	saved := request(http.MethodPut, adminPath, payload, true, http.StatusOK)["vacancy"].(map[string]any)
	require.Equal(t, link, saved["sourceUrl"])
	for _, read := range []struct {
		path string
		auth bool
	}{{adminPath, true}, {publicPath, false}} {
		got := request(http.MethodGet, read.path, nil, read.auth, http.StatusOK)["vacancy"].(map[string]any)
		require.Equal(t, link, got["sourceUrl"])
		require.Equal(t, slug, got["slug"])
		require.Equal(t, id, got["id"])
	}

	payload["version"] = saved["version"]
	for _, invalid := range []string{"example.org/jobs/42", "https://name:password@example.org/jobs/42", "https://example.org/bad%path", "javascript:alert(1)"} {
		payload["sourceUrl"] = invalid
		failure := request(http.MethodPut, adminPath, payload, true, http.StatusBadRequest)
		require.Equal(t, "invalid_vacancy_source_url", failure["code"])
	}
	got := request(http.MethodGet, adminPath, nil, true, http.StatusOK)["vacancy"].(map[string]any)
	require.Equal(t, saved["version"], got["version"])
	require.Equal(t, link, got["sourceUrl"])

	payload["sourceUrl"] = ""
	request(http.MethodPut, adminPath, payload, true, http.StatusOK)
	got = request(http.MethodGet, publicPath, nil, false, http.StatusOK)["vacancy"].(map[string]any)
	require.Empty(t, got["sourceUrl"])
}
