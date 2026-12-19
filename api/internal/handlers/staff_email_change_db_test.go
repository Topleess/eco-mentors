package handlers

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/sesv2"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/openmentor-io/openmentor/api/config"
	"github.com/openmentor-io/openmentor/api/internal/middleware"
	"github.com/openmentor-io/openmentor/api/internal/repository"
	"github.com/openmentor-io/openmentor/api/internal/services"
	"github.com/openmentor-io/openmentor/api/internal/staffemail"
	"github.com/openmentor-io/openmentor/api/internal/worker"
	workermail "github.com/openmentor-io/openmentor/api/pkg/email"
	"github.com/openmentor-io/openmentor/api/pkg/httpclient"
	"github.com/openmentor-io/openmentor/api/pkg/logger"
	"github.com/openmentor-io/openmentor/api/pkg/metrics"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
)

const changeOrigin = "https://site.example.invalid"
const changeConfirm = staffTestPath + "/email-change/confirm"

type staffChangeTest struct {
	staffFixture
	cfg     *config.Config
	apiPool *pgxpool.Pool
	router  *gin.Engine
	mail    *staffChangeSES
}

type staffChangeSES struct {
	messages chan *sesv2.SendEmailInput
	fail     atomic.Bool
}

func (s *staffChangeSES) SendEmail(ctx context.Context, input *sesv2.SendEmailInput, _ ...func(*sesv2.Options)) (*sesv2.SendEmailOutput, error) {
	select {
	case s.messages <- input:
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	if s.fail.Load() {
		return nil, fmt.Errorf("test provider did not acknowledge delivery")
	}
	return &sesv2.SendEmailOutput{MessageId: aws.String("synthetic-mail")}, nil
}

func (s *staffChangeSES) receive(t *testing.T, address string) string {
	t.Helper()
	select {
	case mail := <-s.messages:
		require.Equal(t, []string{address}, mail.Destination.ToAddresses)
		require.Empty(t, mail.Destination.CcAddresses)
		require.Empty(t, mail.Destination.BccAddresses)
		return aws.ToString(mail.Content.Simple.Body.Text.Data)
	case <-time.After(4 * time.Second):
		t.Fatal("fake SES did not receive message")
		return ""
	}
}

var staffChangeCode = regexp.MustCompile(`sec_[0-9a-f]{64}`)

func receiveStaffChangeCode(t *testing.T, s *staffChangeSES, address, origin string) string {
	t.Helper()
	text := s.receive(t, address)
	code := staffChangeCode.FindString(text)
	require.NotEmpty(t, code)
	require.Contains(t, text, origin+staffemail.ConfirmationPath+"\n")
	require.NotContains(t, text, staffemail.ConfirmationPath+"?")
	return code
}

func staffChangeRuntimePool(t *testing.T, f staffFixture, role string) *pgxpool.Pool {
	t.Helper()
	cfg := f.pool.Config()
	cfg.ConnConfig.RuntimeParams["role"] = role
	pool, err := pgxpool.NewWithConfig(t.Context(), cfg)
	require.NoError(t, err)
	t.Cleanup(pool.Close)
	var current string
	require.NoError(t, pool.QueryRow(t.Context(), `SELECT current_user`).Scan(&current))
	require.Equal(t, role, current)
	return pool
}

func newStaffChangeTest(t *testing.T, origin, override string) staffChangeTest {
	t.Helper()
	previousCounter, previousLogger := metrics.WorkerEmailSendsTotal, logger.Log
	previousRegistry, previousActive, previousTotal, previousDuration := metrics.Registry, metrics.ActiveRequests, metrics.HTTPRequestTotal, metrics.HTTPRequestDuration
	metrics.Registry = prometheus.NewRegistry()
	metrics.ActiveRequests = prometheus.NewGaugeVec(prometheus.GaugeOpts{Name: "test_worker_active"}, []string{"method"})
	metrics.HTTPRequestTotal = prometheus.NewCounterVec(prometheus.CounterOpts{Name: "test_worker_requests"}, []string{"method", "path", "status"})
	metrics.HTTPRequestDuration = prometheus.NewHistogramVec(prometheus.HistogramOpts{Name: "test_worker_duration"}, []string{"method", "path", "status"})
	metrics.WorkerEmailSendsTotal = prometheus.NewCounterVec(prometheus.CounterOpts{Name: "test_staff_change"}, []string{"template", "outcome"})
	logger.Log = zap.NewNop()
	t.Cleanup(func() {
		metrics.WorkerEmailSendsTotal, logger.Log = previousCounter, previousLogger
		metrics.Registry, metrics.ActiveRequests, metrics.HTTPRequestTotal, metrics.HTTPRequestDuration = previousRegistry, previousActive, previousTotal, previousDuration
	})
	f := newStaffFixture(t)
	apiPool := staffChangeRuntimePool(t, f, "om_api")
	workerPool := staffChangeRuntimePool(t, f, "om_worker")
	cfg := &config.Config{}
	cfg.Server.BaseURL = origin
	cfg.Server.GinMode = gin.ReleaseMode
	cfg.MentorSession.JWTSecret = "test-secret"
	cfg.MentorSession.JWTIssuer = "test"
	cfg.MentorSession.SessionTTLHours = 1
	cfg.MentorSession.LoginTokenTTLMinutes = 15
	cfg.Worker.AuthToken = uuid.NewString()
	mail := &staffChangeSES{messages: make(chan *sesv2.SendEmailInput, 10)}
	sender := workermail.NewSenderWithClient(mail, "development", override)
	jobs := worker.NewHandlers(worker.NewRepository(workerPool), sender, nil, cfg)
	workerServer := worker.NewServer(cfg, workerPool)
	workerServer.RegisterJobRoutes(jobs)
	const jobPath = "/jobs/moderator-login-email"
	mailServer := httptest.NewServer(workerServer.Engine())
	t.Cleanup(mailServer.Close)
	cfg.EventTriggers.ModeratorLoginEmailTriggerURL = mailServer.URL + jobPath
	apiRouter := gin.New()
	auth := NewAdminAuthHandler(services.NewAdminAuthService(f.repo, cfg, httpclient.NewStandardClient(), nil))
	apiRouter.POST("/api/v1/auth/admin/request-login", auth.RequestLogin)
	apiRouter.POST("/api/v1/auth/admin/verify", auth.VerifyLogin)
	apiRouter.GET("/api/v1/auth/admin/session", middleware.AdminSessionMiddleware(f.tm, f.repo, "", false), auth.GetSession)
	RegisterStaffRoutes(apiRouter, apiPool, f.tm, f.repo, "", false)
	RegisterStaffEmailRoutes(apiRouter, apiPool, f.tm, repository.NewModeratorRepository(apiPool), cfg)
	return staffChangeTest{staffFixture: f, cfg: cfg, apiPool: apiPool, router: apiRouter, mail: mail}
}

func (f staffChangeTest) login(t *testing.T, id string, version int) (string, string) {
	t.Helper()
	// This fixture represents a newly issued mailbox credential; the BFF test exercises actual delivery.
	code := fmt.Sprintf("atk_%s_%d_mailbox", strings.ReplaceAll(uuid.NewString()+uuid.NewString(), "-", ""), time.Now().Unix())
	require.NoError(t, f.repo.SetLoginToken(t.Context(), id, code, time.Now().Add(time.Hour), version))
	res := staffHTTP(f.router, http.MethodPost, "/api/v1/auth/admin/verify", "", `{"token":"`+code+`"}`)
	require.Equal(t, http.StatusOK, res.Code)
	return res.Result().Cookies()[0].Value, code
}

func changeRequest(r http.Handler, path, session, origin, key, value string) *httptest.ResponseRecorder {
	data, _ := json.Marshal(map[string]string{key: value})
	req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(string(data)))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Origin", origin)
	if session != "" {
		req.AddCookie(&http.Cookie{Name: "admin_session", Value: session})
	}
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	return w
}

func TestStaffVerifiedEmailChange(t *testing.T) {
	f := newStaffChangeTest(t, changeOrigin, "")
	actor, _, _ := f.seed(t, "Approving administrator", "admin")
	target, oldEmail, _ := f.seed(t, "Target moderator", "moderator")
	admin, _ := f.login(t, actor, 1)
	staff, _ := f.login(t, target, 1)
	const replacement = "staff-verified@example.invalid"
	start := staffTestPath + "/" + target + "/email-change"
	res := changeRequest(f.router, start, admin, changeOrigin, "email", replacement)
	require.Equal(t, http.StatusAccepted, res.Code, res.Body.String())
	var stored string
	readAddress := func() string {
		require.NoError(t, f.pool.QueryRow(context.Background(), `SELECT email::text FROM moderators WHERE id=$1`, target).Scan(&stored))
		return stored
	}
	require.Equal(t, oldEmail, readAddress())
	code := receiveStaffChangeCode(t, f.mail, replacement, changeOrigin)
	var storedHash []byte
	require.NoError(t, f.pool.QueryRow(t.Context(), `SELECT code_hash FROM staff_email_change WHERE target_id=$1`, target).Scan(&storedHash))
	computedHash, ok := staffemail.Hash(code)
	require.True(t, ok)
	require.Equal(t, computedHash, storedHash)
	require.NotContains(t, res.Body.String(), code)
	require.Equal(t, http.StatusUnauthorized, changeRequest(f.router, changeConfirm, "", changeOrigin, "token", code).Code)
	require.Equal(t, http.StatusConflict, changeRequest(f.router, changeConfirm, admin, changeOrigin, "token", code).Code)
	require.Equal(t, oldEmail, readAddress())
	require.Equal(t, http.StatusOK, changeRequest(f.router, changeConfirm, staff, changeOrigin, "token", code).Code)
	require.Equal(t, replacement, readAddress())
	require.Equal(t, http.StatusUnauthorized, changeRequest(f.router, changeConfirm, staff, changeOrigin, "token", code).Code)
	newSession, _ := f.login(t, target, 2)
	require.Equal(t, http.StatusConflict, changeRequest(f.router, changeConfirm, newSession, changeOrigin, "token", code).Code)
}

func TestStaffEmailChangeRejectsUntrustedRequests(t *testing.T) {
	f := newStaffChangeTest(t, changeOrigin, "")
	actor, _, nonMailboxAdmin := f.seed(t, "Approver", "admin")
	target, old, _ := f.seed(t, "Account owner", "moderator")
	_, taken, _ := f.seed(t, "Occupied address", "moderator")
	admin, _ := f.login(t, actor, 1)
	staff, _ := f.login(t, target, 1)
	start := staffTestPath + "/" + target + "/email-change"
	const replacement = "replacement@example.invalid"
	for _, c := range []struct {
		name, path, cookie, origin, email string
		status                            int
	}{
		{"no session", start, "", changeOrigin, replacement, 401},
		{"wrong origin", start, admin, "https://evil.example.invalid", replacement, 403},
		{"missing origin", start, admin, "", replacement, 403},
		{"non-mailbox login", start, nonMailboxAdmin, changeOrigin, replacement, 403},
		{"moderator has no approval authority", start, staff, changeOrigin, replacement, 403},
		{"last administrator cannot self-approve", staffTestPath + "/" + actor + "/email-change", admin, changeOrigin, replacement, 409},
		{"address in use is case-insensitive", start, admin, changeOrigin, strings.ToUpper(taken), 409},
		{"current address is unchanged", start, admin, changeOrigin, old, 409},
	} {
		t.Run(c.name, func(t *testing.T) {
			res := changeRequest(f.router, c.path, c.cookie, c.origin, "email", c.email)
			require.Equal(t, c.status, res.Code, res.Body.String())
		})
	}
	require.Empty(t, f.mail.messages)
}

func TestStaffEmailChangeProviderFailureInvalidatesCodeAndAllowsExplicitRetry(t *testing.T) {
	f := newStaffChangeTest(t, changeOrigin, "")
	actor, _, _ := f.seed(t, "Approver", "admin")
	target, old, _ := f.seed(t, "Account owner", "moderator")
	admin, _ := f.login(t, actor, 1)
	staff, _ := f.login(t, target, 1)
	start := staffTestPath + "/" + target + "/email-change"
	const replacement = "replacement@example.invalid"
	f.mail.fail.Store(true)
	require.Equal(t, 503, changeRequest(f.router, start, admin, changeOrigin, "email", replacement).Code)
	failed := receiveStaffChangeCode(t, f.mail, replacement, changeOrigin)
	require.Equal(t, 409, changeRequest(f.router, changeConfirm, staff, changeOrigin, "token", failed).Code)
	var email, state string
	require.NoError(t, f.pool.QueryRow(t.Context(), `SELECT moderators.email::text, change.state FROM staff_email_change change JOIN moderators ON moderators.id=change.target_id WHERE target_id=$1`, target).Scan(&email, &state))
	require.Equal(t, old, email)
	require.Equal(t, "failed", state)
	require.Equal(t, 429, changeRequest(f.router, start, admin, changeOrigin, "email", replacement).Code)
	require.Empty(t, f.mail.messages)
	_, err := f.pool.Exec(t.Context(), `UPDATE staff_email_change SET created_at=clock_timestamp()-interval '61 seconds' WHERE target_id=$1`, target)
	require.NoError(t, err)
	f.mail.fail.Store(false)
	require.Equal(t, 202, changeRequest(f.router, start, admin, changeOrigin, "email", replacement).Code)
	valid := receiveStaffChangeCode(t, f.mail, replacement, changeOrigin)
	require.Equal(t, 409, changeRequest(f.router, changeConfirm, staff, changeOrigin, "token", failed).Code)
	require.Equal(t, 200, changeRequest(f.router, changeConfirm, staff, changeOrigin, "token", valid).Code)
}

func TestStaffEmailChangeOverrideSendsNoMail(t *testing.T) {
	f := newStaffChangeTest(t, changeOrigin, "override@example.invalid")
	actor, _, _ := f.seed(t, "Approver", "admin")
	target, old, _ := f.seed(t, "Account owner", "moderator")
	admin, _ := f.login(t, actor, 1)
	start := staffTestPath + "/" + target + "/email-change"
	res := changeRequest(f.router, start, admin, changeOrigin, "email", "replacement@example.invalid")
	require.Equal(t, 503, res.Code)
	require.Empty(t, f.mail.messages)
	require.NotContains(t, res.Body.String(), "example.invalid")
	var email, state string
	require.NoError(t, f.pool.QueryRow(t.Context(), `SELECT moderators.email::text, change.state FROM staff_email_change change JOIN moderators ON moderators.id=change.target_id WHERE target_id=$1`, target).Scan(&email, &state))
	require.Equal(t, old, email)
	require.Equal(t, "failed", state)
}

func TestStaffEmailChangeRevalidatesBeforeApplying(t *testing.T) {
	for _, mode := range []string{"expired", "approver logged out", "approver demoted", "target logs out", "address subsequently taken", "too many guesses"} {
		t.Run(mode, func(t *testing.T) {
			f := newStaffChangeTest(t, changeOrigin, "")
			actor, _, _ := f.seed(t, "Approver", "admin")
			target, old, _ := f.seed(t, "Account owner", "moderator")
			admin, _ := f.login(t, actor, 1)
			staff, _ := f.login(t, target, 1)
			start := staffTestPath + "/" + target + "/email-change"
			const replacement = "replacement@example.invalid"
			require.Equal(t, 202, changeRequest(f.router, start, admin, changeOrigin, "email", replacement).Code)
			code := receiveStaffChangeCode(t, f.mail, replacement, changeOrigin)
			switch mode {
			case "expired":
				_, err := f.pool.Exec(t.Context(), `UPDATE staff_email_change SET expires_at=clock_timestamp()-interval '1 second' WHERE target_id=$1`, target)
				require.NoError(t, err)
			case "approver logged out":
				require.NoError(t, f.repo.BumpModeratorSessionVersionIfCurrent(t.Context(), actor, 1))
			case "approver demoted":
				_, _, otherAdmin := f.seed(t, "Remaining administrator", "admin")
				res := staffHTTP(f.router, http.MethodPut, staffTestPath+"/"+actor, otherAdmin, `{"role":"moderator","active":true}`)
				require.Equal(t, 200, res.Code)
			case "target logs out":
				require.NoError(t, f.repo.BumpModeratorSessionVersionIfCurrent(t.Context(), target, 1))
				require.Equal(t, 401, changeRequest(f.router, changeConfirm, staff, changeOrigin, "token", code).Code)
				staff, _ = f.login(t, target, 2)
			case "address subsequently taken":
				res := staffHTTP(f.router, http.MethodPost, staffTestPath, admin, `{"name":"New owner","email":"`+replacement+`","role":"moderator"}`)
				require.Equal(t, 201, res.Code)
			case "too many guesses":
				for range 5 {
					require.Equal(t, 409, changeRequest(f.router, changeConfirm, staff, changeOrigin, "token", staffemail.NewCode()).Code)
				}
			}
			require.Equal(t, 409, changeRequest(f.router, changeConfirm, staff, changeOrigin, "token", code).Code)
			var email string
			require.NoError(t, f.pool.QueryRow(t.Context(), `SELECT email::text FROM moderators WHERE id=$1`, target).Scan(&email))
			require.Equal(t, old, email)
		})
	}
}

func TestStaffEmailChangeConcurrentConfirmationsAndAdminHandoff(t *testing.T) {
	f := newStaffChangeTest(t, changeOrigin, "")
	id1, old1, _ := f.seed(t, "First administrator", "admin")
	id2, _, _ := f.seed(t, "Second administrator", "admin")
	a, _ := f.login(t, id1, 1)
	b, _ := f.login(t, id2, 1)
	const new1, new2 = "first@example.invalid", "second@example.invalid"
	require.Equal(t, 202, changeRequest(f.router, staffTestPath+"/"+id1+"/email-change", b, changeOrigin, "email", new1).Code)
	code1 := receiveStaffChangeCode(t, f.mail, new1, changeOrigin)
	require.Equal(t, 202, changeRequest(f.router, staffTestPath+"/"+id2+"/email-change", a, changeOrigin, "email", new2).Code)
	code2 := receiveStaffChangeCode(t, f.mail, new2, changeOrigin)
	results := make(chan int, 2)
	for range 2 {
		go func() { results <- changeRequest(f.router, changeConfirm, b, changeOrigin, "token", code2).Code }()
	}
	got := []int{<-results, <-results}
	require.Contains(t, got, 200)
	for _, status := range got {
		require.Contains(t, []int{200, 401, 403, 409}, status)
	}
	require.True(t, (got[0] == 200) != (got[1] == 200), "only one successful commit: %v", got)
	require.Equal(t, 409, changeRequest(f.router, changeConfirm, a, changeOrigin, "token", code1).Code)
	var addr1, addr2 string
	require.NoError(t, f.pool.QueryRow(t.Context(), `SELECT email::text FROM moderators WHERE id=$1`, id1).Scan(&addr1))
	require.NoError(t, f.pool.QueryRow(t.Context(), `SELECT email::text FROM moderators WHERE id=$1`, id2).Scan(&addr2))
	require.Equal(t, old1, addr1)
	require.Equal(t, new2, addr2)
}

func TestStaffEmailChangeRateLimitsPersistAcrossRequests(t *testing.T) {
	f := newStaffChangeTest(t, changeOrigin, "")
	actor, _, _ := f.seed(t, "Approver", "admin")
	target, _, _ := f.seed(t, "Account owner", "moderator")
	other, _, _ := f.seed(t, "Another account owner", "moderator")
	admin, _ := f.login(t, actor, 1)
	start := staffTestPath + "/" + target + "/email-change"
	const replacement = "replacement@example.invalid"
	for i := range 3 {
		require.Equal(t, 202, changeRequest(f.router, start, admin, changeOrigin, "email", replacement).Code)
		_ = receiveStaffChangeCode(t, f.mail, replacement, changeOrigin)
		if i == 0 {
			res := changeRequest(f.router, staffTestPath+"/"+other+"/email-change", admin, changeOrigin, "email", replacement)
			require.Equal(t, 429, res.Code)
		}
		_, err := f.pool.Exec(t.Context(), `UPDATE staff_email_change SET created_at=clock_timestamp()-interval '61 seconds' WHERE target_id=$1`, target)
		require.NoError(t, err)
	}
	require.Equal(t, 429, changeRequest(f.router, start, admin, changeOrigin, "email", replacement).Code)
	for range 2 {
		another, _, _ := f.seed(t, "Another staff member", "moderator")
		address := uuid.NewString() + "@example.invalid"
		require.Equal(t, 202, changeRequest(f.router, staffTestPath+"/"+another+"/email-change", admin, changeOrigin, "email", address).Code)
		_ = receiveStaffChangeCode(t, f.mail, address, changeOrigin)
	}
	require.Equal(t, 429, changeRequest(f.router, staffTestPath+"/"+other+"/email-change", admin, changeOrigin, "email", "sixth@example.invalid").Code)
	require.Empty(t, f.mail.messages)
}

func TestStaffEmailChangeDeletionPurgesPendingProofButPreservesAudit(t *testing.T) {
	for _, deleteActor := range []bool{false, true} {
		f := newStaffChangeTest(t, changeOrigin, "")
		actor, _, _ := f.seed(t, "Approver", "admin")
		_, _, another := f.seed(t, "Backup administrator", "admin")
		target, _, _ := f.seed(t, "Account owner", "moderator")
		admin, _ := f.login(t, actor, 1)
		start := staffTestPath + "/" + target + "/email-change"
		const replacement = "replacement@example.invalid"
		require.Equal(t, 202, changeRequest(f.router, start, admin, changeOrigin, "email", replacement).Code)
		id := target
		if deleteActor {
			id = actor
		}
		res := staffHTTP(f.router, http.MethodDelete, staffTestPath+"/"+id, another, "")
		require.Equal(t, 200, res.Code)
		var pending, audited bool
		require.NoError(t, f.pool.QueryRow(t.Context(), `SELECT EXISTS(SELECT 1 FROM staff_email_change WHERE target_id=$1),
			EXISTS(SELECT 1 FROM staff_account_audit WHERE target_id=$1 AND actor_id=$2 AND action='email_change_requested')`, target, actor).Scan(&pending, &audited))
		require.False(t, pending)
		require.True(t, audited)
	}
}
