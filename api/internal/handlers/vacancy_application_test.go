package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestVacancyApplicationRejectsMissingCaptcha(t *testing.T) {
	r := gin.New()
	RegisterVacancyRoutes(r, nil, nil, nil, "", false)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest("POST", "/api/v1/vacancies/applications", strings.NewReader(`{"captchaToken":""}`)))
	if w.Code != 400 {
		t.Fatalf("missing captcha: got %d, want 400", w.Code)
	}
}

type rejectedVacancyCaptcha struct{ calls int }

func (v *rejectedVacancyCaptcha) Verify(_ context.Context, _ string) error {
	v.calls++
	return errors.New("rejected")
}
func TestVacancyApplicationRejectsInvalidCaptchaBeforeDatabase(t *testing.T) {
	v := &rejectedVacancyCaptcha{}
	r := gin.New()
	RegisterVacancyRoutes(r, nil, nil, nil, "", false, v)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest("POST", "/api/v1/vacancies/applications", strings.NewReader(`{"captchaToken":"invalid","contact":"private@example.org","consent":true}`)))
	if w.Code != 400 || v.calls != 1 {
		t.Fatalf("got status %d, calls %d", w.Code, v.calls)
	}
	if strings.Contains(w.Body.String(), "private@example.org") {
		t.Fatal("response disclosed contact")
	}
}
func TestVacancyApplicationRateLimit(t *testing.T) {
	r := gin.New()
	RegisterVacancyRoutes(r, nil, nil, nil, "", false)
	for i := 0; i < 6; i++ {
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest("POST", "/api/v1/vacancies/applications", strings.NewReader(`{}`)))
		if i == 5 && w.Code != 429 {
			t.Fatalf("sixth request: got %d", w.Code)
		}
	}
}

func TestVacancyApplicationRequiresConsentBeforeCaptcha(t *testing.T) {
	v := &rejectedVacancyCaptcha{}
	r := gin.New()
	RegisterVacancyRoutes(r, nil, nil, nil, "", false, v)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest("POST", "/api/v1/vacancies/applications", strings.NewReader(`{"captchaToken":"token","contact":"private@example.org"}`)))
	if w.Code != 400 || v.calls != 0 {
		t.Fatalf("missing consent: status %d captcha calls %d", w.Code, v.calls)
	}
}

func TestVacancyApplicationRetainsPublicSourceURL(t *testing.T) {
	var application vacancyApplication
	if err := json.Unmarshal([]byte(`{"sourceUrl":"https://example.org/apply","contact":"private@example.org"}`), &application); err != nil {
		t.Fatal(err)
	}
	data, err := json.Marshal(application.vacancyWrite)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), `"sourceUrl":"https://example.org/apply"`) {
		t.Fatalf("public source missing: %s", data)
	}
	if strings.Contains(string(data), "private@example.org") {
		t.Fatal("private contact leaked")
	}
}

func TestVacancySourceURLValidation(t *testing.T) {
	for _, tc := range []struct {
		value string
		want  bool
	}{{"", true}, {"https://example.org/job", true}, {"http://example.org", true}, {"javascript:alert(1)", false}, {"//example.org", false}, {"https://user:pass@example.org", false}, {"https://", false}} {
		if got := validVacancySourceURL(tc.value); got != tc.want {
			t.Errorf("%q: got %v", tc.value, got)
		}
	}
}
