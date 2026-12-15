package handlers

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/openmentor-io/openmentor/api/config"
	"github.com/openmentor-io/openmentor/api/internal/repository"
	"github.com/openmentor-io/openmentor/api/internal/services"
	"github.com/openmentor-io/openmentor/api/internal/worker"
	workermail "github.com/openmentor-io/openmentor/api/pkg/email"
	"github.com/openmentor-io/openmentor/api/pkg/httpclient"
	"github.com/openmentor-io/openmentor/api/pkg/jwt"
	"github.com/openmentor-io/openmentor/api/pkg/logger"
	"github.com/openmentor-io/openmentor/api/pkg/metrics"
	"github.com/openmentor-io/openmentor/api/test/dbtest"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
)

const staffTestPath = "/api/v1/admin/staff"

type staffFixture struct {
	pool   *pgxpool.Pool
	repo   *repository.ModeratorRepository
	tm     *jwt.TokenManager
	router *gin.Engine
}

func newStaffFixture(t *testing.T) staffFixture {
	t.Helper()
	pool := dbtest.StaffPool(t)
	cfg := pool.Config()
	cfg.ConnConfig.RuntimeParams["role"] = "om_api"
	runtimePool, err := pgxpool.NewWithConfig(t.Context(), cfg)
	require.NoError(t, err)
	t.Cleanup(runtimePool.Close)
	var runtimeRole string
	require.NoError(t, runtimePool.QueryRow(t.Context(), `SELECT current_user`).Scan(&runtimeRole))
	require.Equal(t, "om_api", runtimeRole)
	repo := repository.NewModeratorRepository(runtimePool)
	tm := jwt.NewTokenManager("test-secret", "test", 1)
	r := gin.New()
	RegisterStaffRoutes(r, runtimePool, tm, repo, "", false)
	return staffFixture{pool, repo, tm, r}
}

func (f staffFixture) seed(t *testing.T, name, role string) (id, email, token string) {
	t.Helper()
	id = uuid.NewString()
	email = id + "@example.invalid"
	_, err := f.pool.Exec(t.Context(), `INSERT INTO moderators(id,name,email,role) VALUES ($1,$2,$3,$4)`, id, name, email, role)
	require.NoError(t, err)
	t.Cleanup(func() {
		_, err := f.pool.Exec(context.Background(), `DELETE FROM staff_account_audit WHERE actor_id=$1 OR target_id=$1`, id)
		require.NoError(t, err)
		_, err = f.pool.Exec(context.Background(), `DELETE FROM moderators WHERE id=$1`, id)
		require.NoError(t, err)
	})
	token, err = f.tm.GenerateTokenWithRole(id, 0, email, name, role, 1)
	require.NoError(t, err)
	return id, email, token
}

func staffHTTP(r http.Handler, method, path, token, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.AddCookie(&http.Cookie{Name: "admin_session", Value: token})
	}
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	return w
}

type staffTestMailbox struct{ messages chan workermail.Message }

func (m staffTestMailbox) Send(ctx context.Context, msg workermail.Message) (string, error) {
	select {
	case m.messages <- msg:
		return "staff-login-test", nil
	case <-ctx.Done():
		return "", ctx.Err()
	}
}

func TestStaffBlockedEmailEditPreservesExistingMagicLinkEndToEnd(t *testing.T) {
	f := newStaffFixture(t)
	previousCounter := metrics.WorkerEmailSendsTotal
	metrics.WorkerEmailSendsTotal = prometheus.NewCounterVec(prometheus.CounterOpts{Name: "test_worker_mail"}, []string{"template", "outcome"})
	t.Cleanup(func() { metrics.WorkerEmailSendsTotal = previousCounter })
	finished := make(chan string, 1)
	previousLogger := logger.Log
	core := zapcore.NewCore(zapcore.NewJSONEncoder(zap.NewProductionEncoderConfig()), zapcore.AddSync(io.Discard), zap.InfoLevel)
	logger.Log = zap.New(core, zap.Hooks(func(entry zapcore.Entry) error {
		switch entry.Message {
		case "Trigger URL called successfully", "Trigger URL returned non-success status", "Failed to call trigger URL":
			finished <- entry.Message
		}
		return nil
	}))
	t.Cleanup(func() { logger.Log = previousLogger })
	id, oldEmail, admin := f.seed(t, "Administrator", "admin")
	cfg := &config.Config{}
	cfg.Server.BaseURL = "https://site.example.invalid"
	cfg.MentorSession.JWTSecret = "test-secret"
	cfg.MentorSession.JWTIssuer = "test"
	cfg.MentorSession.SessionTTLHours = 1
	cfg.MentorSession.LoginTokenTTLMinutes = 5
	cfg.Worker.AuthToken = uuid.NewString()
	workerConfig := f.pool.Config()
	workerConfig.ConnConfig.RuntimeParams["role"] = "om_worker"
	workerPool, err := pgxpool.NewWithConfig(t.Context(), workerConfig)
	require.NoError(t, err)
	t.Cleanup(workerPool.Close)
	mailbox := staffTestMailbox{messages: make(chan workermail.Message, 4)}
	jobs := worker.NewHandlers(worker.NewRepository(workerPool), mailbox, nil, cfg)
	workerRouter := gin.New()
	const jobPath = "/jobs/moderator-login-email"
	workerRouter.POST(jobPath, worker.AuthMiddleware(cfg.Worker.AuthToken), jobs.ModeratorLoginEmail)
	mailServer := httptest.NewServer(workerRouter)
	t.Cleanup(mailServer.Close)
	cfg.EventTriggers.ModeratorLoginEmailTriggerURL = mailServer.URL + jobPath
	auth := NewAdminAuthHandler(services.NewAdminAuthService(f.repo, cfg, httpclient.NewStandardClient(), nil))
	const authPath = "/api/v1/auth/admin"
	f.router.POST(authPath+"/request-login", auth.RequestLogin)
	f.router.POST(authPath+"/verify", auth.VerifyLogin)

	requestLogin := func(address string) *httptest.ResponseRecorder {
		return staffHTTP(f.router, http.MethodPost, authPath+"/request-login", "", `{"email":"`+address+`"}`)
	}
	original := requestLogin(oldEmail)
	require.Equal(t, 200, original.Code, original.Body.String())
	// Wait for the async trigger to report its actual worker response.
	select {
	case outcome := <-finished:
		require.Equal(t, "Trigger URL called successfully", outcome)
	case <-time.After(5 * time.Second):
		t.Fatal("the worker login trigger did not finish")
	}
	var mail workermail.Message
	select {
	case mail = <-mailbox.messages:
	default:
		t.Fatal("the worker sent no login message to the fake mailbox")
	}
	require.Equal(t, oldEmail, mail.Recipient)
	loginURL, err := url.Parse(mail.Props["login_url"].(string))
	require.NoError(t, err)
	require.Equal(t, "/admin/auth/callback", loginURL.Path)
	code := loginURL.Query().Get("token")
	require.NotEmpty(t, code)

	const newEmail = "staff-change@example.invalid"
	blocked := staffHTTP(f.router, http.MethodPut, staffTestPath+"/"+id, admin, `{"email":"`+newEmail+`"}`)
	require.Equal(t, 409, blocked.Code, blocked.Body.String())
	require.NotContains(t, blocked.Body.String(), code)
	unknown := requestLogin(newEmail)
	require.Equal(t, original.Code, unknown.Code)
	require.JSONEq(t, original.Body.String(), unknown.Body.String())

	verify := func() *httptest.ResponseRecorder {
		return staffHTTP(f.router, http.MethodPost, authPath+"/verify", "", `{"token":"`+code+`"}`)
	}
	verified := verify()
	require.Equal(t, 200, verified.Code, verified.Body.String())
	cookies := verified.Result().Cookies()
	require.Len(t, cookies, 1)
	require.Equal(t, "admin_session", cookies[0].Name)
	require.Equal(t, 200, staffHTTP(f.router, http.MethodGet, staffTestPath, cookies[0].Value, "").Code)
	require.Equal(t, 401, verify().Code)
}

func TestStaffEmailEditsFailClosedWithoutLookingUpMailboxOrTarget(t *testing.T) {
	f := newStaffFixture(t)
	actor, usedEmail, admin := f.seed(t, "Actor", "admin")
	target, oldEmail, moderator := f.seed(t, "Original name", "moderator")
	link := uuid.NewString()
	require.NoError(t, f.repo.SetLoginToken(t.Context(), target, link, time.Now().Add(time.Hour), 1))
	path := staffTestPath + "/" + target
	attempt := func(id, email string) *httptest.ResponseRecorder {
		return staffHTTP(f.router, http.MethodPut, staffTestPath+"/"+id, admin, `{"name":"Must not persist","email":"`+email+`"}`)
	}
	const unregistered = "unregistered@example.invalid"
	require.Equal(t, 401, staffHTTP(f.router, http.MethodPut, path, "", `{"email":"`+unregistered+`"}`).Code)
	require.Equal(t, 403, staffHTTP(f.router, http.MethodPut, path, moderator, `{"email":"`+usedEmail+`"}`).Code)
	first := attempt(target, unregistered)
	require.Equal(t, 409, first.Code, first.Body.String())
	require.Contains(t, first.Body.String(), `"code":"email_change_disabled"`)
	mixed := staffHTTP(f.router, http.MethodPut, path, admin, `{"email":"`+unregistered+`","role":"admin","active":true}`)
	for _, w := range []*httptest.ResponseRecorder{attempt(target, usedEmail), attempt(target, oldEmail), attempt(uuid.NewString(), usedEmail), attempt(actor, unregistered), mixed} {
		require.Equal(t, first.Code, w.Code)
		require.JSONEq(t, first.Body.String(), w.Body.String())
		require.Equal(t, "no-store", w.Header().Get("Cache-Control"))
	}
	unchanged, err := f.repo.GetByEmail(t.Context(), oldEmail)
	require.NoError(t, err)
	require.Equal(t, "Original name", unchanged.Name)
	require.EqualValues(t, "moderator", unchanged.Role)
	require.Equal(t, 1, unchanged.SessionVersion)
	_, err = f.repo.GetByEmail(t.Context(), unregistered)
	require.Error(t, err)
	require.Equal(t, 403, staffHTTP(f.router, http.MethodGet, staffTestPath, moderator, "").Code, "staff session must still be valid, but cannot list staff")
	consumed, err := f.repo.ConsumeLoginToken(t.Context(), link)
	require.NoError(t, err)
	require.Equal(t, target, consumed.ID)
	var audits int
	require.NoError(t, f.pool.QueryRow(t.Context(), `SELECT count(*) FROM staff_account_audit WHERE actor_id=$1`, actor).Scan(&audits))
	require.Zero(t, audits)

	renamed := staffHTTP(f.router, http.MethodPut, path, admin, `{"name":"New display name"}`)
	require.Equal(t, 200, renamed.Code, renamed.Body.String())
	updated, err := f.repo.GetByEmail(t.Context(), oldEmail)
	require.NoError(t, err)
	require.Equal(t, "New display name", updated.Name)
	require.Equal(t, 1, updated.SessionVersion)
}

func TestStaffAccessHandoffCannotRelyOnUnconfirmedBackupRecord(t *testing.T) {
	f := newStaffFixture(t)
	actor, actorEmail, admin := f.seed(t, "Signed-in administrator", "admin")
	backup, _, backupSession := f.seed(t, "Backup administrator", "admin")
	actorPath := staffTestPath + "/" + actor
	link := uuid.NewString()
	require.NoError(t, f.repo.SetLoginToken(t.Context(), actor, link, time.Now().Add(time.Hour), 1))
	for _, body := range []string{`{"role":"moderator","active":true}`, `{"role":"admin","active":false}`} {
		response := staffHTTP(f.router, http.MethodPut, actorPath, admin, body)
		require.Equal(t, 409, response.Code, response.Body.String())
		require.Contains(t, response.Body.String(), `"code":"admin_handoff_required"`)
	}
	response := staffHTTP(f.router, http.MethodPut, actorPath, admin, `{"role":"admin","active":true}`)
	require.Equal(t, 200, response.Code, response.Body.String())
	account, err := f.repo.GetByEmail(t.Context(), actorEmail)
	require.NoError(t, err)
	require.EqualValues(t, "admin", account.Role)
	require.Equal(t, 1, account.SessionVersion)
	require.Equal(t, 200, staffHTTP(f.router, http.MethodGet, staffTestPath, admin, "").Code)
	_, err = f.repo.ConsumeLoginToken(t.Context(), link)
	require.NoError(t, err)
	var audits int
	require.NoError(t, f.pool.QueryRow(t.Context(), `SELECT count(*) FROM staff_account_audit WHERE actor_id=$1`, actor).Scan(&audits))
	require.Zero(t, audits)
	response = staffHTTP(f.router, http.MethodPut, actorPath, backupSession, `{"role":"moderator","active":true}`)
	require.Equal(t, 200, response.Code, response.Body.String())
	current, err := f.repo.GetByEmail(t.Context(), actorEmail)
	require.NoError(t, err)
	require.EqualValues(t, "moderator", current.Role)
	require.Equal(t, 200, staffHTTP(f.router, http.MethodGet, staffTestPath, backupSession, "").Code)
	var remaining string
	require.NoError(t, f.pool.QueryRow(t.Context(), `SELECT id FROM moderators WHERE role='admin'`).Scan(&remaining))
	require.Equal(t, backup, remaining)
}

func TestStaffWithoutLoginAddressCannotRemoveAnotherAdministrator(t *testing.T) {
	f := newStaffFixture(t)
	actor, _, session := f.seed(t, "No login mailbox", "admin")
	a, _, _ := f.seed(t, "Login administrator", "admin")
	f.seed(t, "Another provisioned but unconfirmed admin", "admin")
	_, err := f.pool.Exec(t.Context(), `UPDATE moderators SET email=NULL WHERE id=$1`, actor)
	require.NoError(t, err)
	for _, method := range []string{http.MethodPut, http.MethodDelete} {
		response := staffHTTP(f.router, method, staffTestPath+"/"+a, session, `{"role":"admin","active":false}`)
		require.Equal(t, 409, response.Code, response.Body.String())
		require.Contains(t, response.Body.String(), `"code":"admin_handoff_required"`)
	}
}

func TestStaffSavingUnchangedAdminAccessPreservesLogin(t *testing.T) {
	f := newStaffFixture(t)
	actor, _, session := f.seed(t, "Legacy administrator", "admin")
	target, _, targetSession := f.seed(t, "Administrator with sign-in email", "admin")
	_, err := f.pool.Exec(t.Context(), `UPDATE moderators SET email=NULL WHERE id=$1`, actor)
	require.NoError(t, err)
	link := uuid.NewString()
	require.NoError(t, f.repo.SetLoginToken(t.Context(), target, link, time.Now().Add(time.Hour), 1))
	response := staffHTTP(f.router, http.MethodPut, staffTestPath+"/"+target, session, `{"role":"admin","active":true}`)
	require.Equal(t, 200, response.Code, response.Body.String())
	require.Equal(t, 200, staffHTTP(f.router, http.MethodGet, staffTestPath, targetSession, "").Code)
	_, err = f.repo.ConsumeLoginToken(t.Context(), link)
	require.NoError(t, err)
}

func TestStaffIdentityEditsWithLiveAuthorization(t *testing.T) {
	f := newStaffFixture(t)
	actor, _, admin := f.seed(t, "Actor", "admin")
	target, oldEmail, targetToken := f.seed(t, "Old Name", "moderator")
	path := staffTestPath + "/" + target
	edit := func(token, body string) *httptest.ResponseRecorder {
		return staffHTTP(f.router, "PUT", path, token, body)
	}

	valid := `{"name":"  New Name  "}`
	require.Equal(t, 401, edit("", valid).Code)
	require.Equal(t, 403, edit(targetToken, valid).Code)
	for _, invalid := range []string{`{"name":" "}`, `{"name":"New\nName"}`, `{"name":"New Name","role":"admin","active":true}`, `{"name":"New Name","role":null}`, `{"name":"New Name","password":"secret"}`, `{"name":null}`, `{"email":null}`, `{"email":true}`, `{"email":"valid@example.invalid","name":null}`, `{"Name":"New Name"}`, `{"name":"New Name","name":"Other Name"}`, `{"name":"New Name"} {}`} {
		require.Equal(t, 400, edit(admin, invalid).Code, invalid)
	}
	initial, err := f.repo.GetByEmail(t.Context(), oldEmail)
	require.NoError(t, err)
	require.Equal(t, "Old Name", initial.Name)

	link := uuid.NewString()
	expires := time.Now().Add(time.Hour)
	require.NoError(t, f.repo.SetLoginToken(t.Context(), target, link, expires, initial.SessionVersion))
	nameOnly := edit(admin, `{"name":"Name Only"}`)
	require.Equal(t, 200, nameOnly.Code, nameOnly.Body.String())
	require.Equal(t, 403, staffHTTP(f.router, "GET", staffTestPath, targetToken, "").Code)
	saved := edit(admin, valid)
	require.Equal(t, 200, saved.Code, saved.Body.String())
	require.NotContains(t, saved.Body.String(), link)
	updated, err := f.repo.GetByEmail(t.Context(), oldEmail)
	require.NoError(t, err)
	require.Equal(t, target, updated.ID)
	require.Equal(t, "New Name", updated.Name)
	require.EqualValues(t, "moderator", updated.Role)
	require.Equal(t, initial.SessionVersion, updated.SessionVersion)
	require.Equal(t, 403, staffHTTP(f.router, "GET", staffTestPath, targetToken, "").Code)
	consumed, err := f.repo.ConsumeLoginToken(t.Context(), link)
	require.NoError(t, err)
	require.Equal(t, oldEmail, consumed.Email)
	require.Equal(t, "New Name", consumed.Name)
	noop := edit(admin, valid)
	require.Equal(t, 200, noop.Code, noop.Body.String())
	_, version, err := f.repo.ModeratorSessionState(t.Context(), target)
	require.NoError(t, err)
	require.Equal(t, updated.SessionVersion, version)
	var count int
	require.NoError(t, f.pool.QueryRow(t.Context(), `SELECT count(*) FROM staff_account_audit WHERE actor_id=$1 AND target_id=$2 AND action='edit' AND new_role='moderator'`, actor, target).Scan(&count))
	require.Equal(t, 2, count)
}

func TestStaffDeletionErasesAccountAndRetainsAudit(t *testing.T) {
	f := newStaffFixture(t)
	actor, _, admin := f.seed(t, "Actor", "admin")
	target, email, mod := f.seed(t, "Target", "moderator")
	deleteAccount := func(id, token string) *httptest.ResponseRecorder {
		return staffHTTP(f.router, "DELETE", staffTestPath+"/"+id, token, "")
	}
	other, _, otherToken := f.seed(t, "Other admin", "admin")
	require.Equal(t, 401, deleteAccount(target, "").Code)
	require.Equal(t, 403, deleteAccount(target, mod).Code)
	require.Equal(t, 400, deleteAccount("not-a-uuid", admin).Code)
	require.Equal(t, 400, deleteAccount(strings.ReplaceAll(target, "-", ""), admin).Code)
	self := deleteAccount(actor, admin)
	require.Equal(t, 409, self.Code, self.Body.String())
	require.Contains(t, self.Body.String(), `"code":"self_delete"`)
	require.Equal(t, 200, deleteAccount(other, admin).Code)
	require.Equal(t, 401, deleteAccount(target, otherToken).Code)
	require.Equal(t, 409, deleteAccount(actor, admin).Code)
	require.Equal(t, 409, staffHTTP(f.router, "PUT", staffTestPath+"/"+actor, admin, `{"role":"admin","active":false}`).Code)

	link := uuid.NewString()
	require.NoError(t, f.repo.SetLoginToken(t.Context(), target, link, time.Now().Add(time.Hour), 1))
	// Preserve events where the deleted ID was either the actor or the target.
	_, err := f.pool.Exec(t.Context(), `INSERT INTO staff_account_audit(actor_id,target_id,action,new_role) VALUES ($1,$2,'create','moderator'),($2,$1,'update','admin')`, actor, target)
	require.NoError(t, err)
	removed := deleteAccount(target, admin)
	require.Equal(t, 200, removed.Code, removed.Body.String())
	require.Equal(t, 404, deleteAccount(target, admin).Code)
	require.Equal(t, 401, staffHTTP(f.router, "GET", staffTestPath, mod, "").Code)
	_, _, err = f.repo.ModeratorSessionState(t.Context(), target)
	require.ErrorIs(t, err, repository.ErrSessionSubjectGone)
	_, err = f.repo.ConsumeLoginToken(t.Context(), link)
	require.ErrorIs(t, err, repository.ErrTokenNotConsumable)
	var count int
	require.NoError(t, f.pool.QueryRow(t.Context(), `SELECT count(*) FROM staff_account_audit WHERE (actor_id=$1 AND target_id=$2 AND action IN ('create','delete')) OR (actor_id=$2 AND target_id=$1 AND action='update')`, actor, target).Scan(&count))
	require.Equal(t, 3, count)
	created := staffHTTP(f.router, "POST", staffTestPath, admin, `{"name":"New account","email":"`+email+`","role":"moderator"}`)
	require.Equal(t, 201, created.Code, created.Body.String())
	replacement, err := f.repo.GetByEmail(t.Context(), email)
	require.NoError(t, err)
	t.Cleanup(func() { _, _ = f.pool.Exec(context.Background(), `DELETE FROM moderators WHERE id=$1`, replacement.ID) })
	require.NotEqual(t, target, replacement.ID)
	require.Equal(t, 401, staffHTTP(f.router, "GET", staffTestPath, mod, "").Code)
}

func TestStaffDeletionRefusesToBreakReferences(t *testing.T) {
	f := newStaffFixture(t)
	actor, _, admin := f.seed(t, "Actor", "admin")
	target, email, _ := f.seed(t, "Referenced staff account", "moderator")
	var cascadingReferences int
	require.NoError(t, f.pool.QueryRow(t.Context(), `SELECT count(*) FROM pg_constraint
		WHERE contype='f' AND confrelid='moderators'::regclass AND confdeltype NOT IN ('a','r')
		AND conrelid<>'staff_email_change'::regclass`).Scan(&cascadingReferences))
	require.Zero(t, cascadingReferences, "a foreign key must not change or delete history when staff is removed")
	_, err := f.pool.Exec(t.Context(), `CREATE TABLE staff_test_reference (staff_id uuid REFERENCES moderators(id) ON DELETE RESTRICT)`)
	require.NoError(t, err)
	t.Cleanup(func() {
		_, err := f.pool.Exec(context.Background(), `DROP TABLE staff_test_reference`)
		require.NoError(t, err)
	})
	_, err = f.pool.Exec(t.Context(), `INSERT INTO staff_test_reference(staff_id) VALUES ($1)`, target)
	require.NoError(t, err)
	response := staffHTTP(f.router, "DELETE", staffTestPath+"/"+target, admin, "")
	require.Equal(t, 409, response.Code, response.Body.String())
	require.Contains(t, response.Body.String(), `"code":"account_in_use"`)
	require.NotContains(t, response.Body.String(), "staff_test_reference")
	remaining, err := f.repo.GetByEmail(t.Context(), email)
	require.NoError(t, err)
	require.Equal(t, target, remaining.ID)
	var seen string
	require.NoError(t, f.pool.QueryRow(t.Context(), `SELECT staff_id FROM staff_test_reference`).Scan(&seen))
	require.Equal(t, target, seen)
	var auditCount int
	require.NoError(t, f.pool.QueryRow(t.Context(), `SELECT count(*) FROM staff_account_audit WHERE actor_id=$1 AND target_id=$2`, actor, target).Scan(&auditCount))
	require.Zero(t, auditCount)
}

func TestStaffEditAndDeleteNeverReinstateRevokedAccount(t *testing.T) {
	f := newStaffFixture(t)
	actor, _, admin := f.seed(t, "Actor", "admin")
	target, _, priorToken := f.seed(t, "Revoked administrator", "admin")
	path := staffTestPath + "/" + target
	revoked := staffHTTP(f.router, "PUT", path, admin, `{"role":"admin","active":false}`)
	require.Equal(t, 200, revoked.Code, revoked.Body.String())
	edited := staffHTTP(f.router, "PUT", path, admin, `{"name":"Renamed administrator"}`)
	require.Equal(t, 200, edited.Code, edited.Body.String())
	var liveRole, restoredRole string
	require.NoError(t, f.pool.QueryRow(t.Context(), `SELECT role, revoked_role FROM moderators WHERE id=$1`, target).Scan(&liveRole, &restoredRole))
	require.Equal(t, "revoked", liveRole)
	require.Equal(t, "admin", restoredRole)
	require.ErrorIs(t, f.repo.SetLoginToken(t.Context(), target, uuid.NewString(), time.Now().Add(time.Hour), 2), repository.ErrTokenNotConsumable)
	require.Equal(t, 401, staffHTTP(f.router, "DELETE", staffTestPath+"/"+actor, priorToken, "").Code)
	deleted := staffHTTP(f.router, "DELETE", path, admin, "")
	require.Equal(t, 200, deleted.Code, deleted.Body.String())
	_, _, err := f.repo.ModeratorSessionState(t.Context(), target)
	require.ErrorIs(t, err, repository.ErrSessionSubjectGone)
}

func TestStaffChangesRollBackWhenAuditCannotBeWritten(t *testing.T) {
	f := newStaffFixture(t)
	actor, _, admin := f.seed(t, "Actor", "admin")
	target, email, token := f.seed(t, "Target", "moderator")
	link := uuid.NewString()
	require.NoError(t, f.repo.SetLoginToken(t.Context(), target, link, time.Now().Add(time.Hour), 1))
	_, err := f.pool.Exec(t.Context(), `INSERT INTO staff_account_audit(actor_id,target_id,action,new_role) VALUES ($1,$2,'create','moderator')`, actor, target)
	require.NoError(t, err)
	_, err = f.pool.Exec(t.Context(), `REVOKE INSERT ON staff_account_audit FROM om_api`)
	require.NoError(t, err)
	path := staffTestPath + "/" + target
	for _, req := range []struct{ method, body string }{
		{"PUT", `{"name":"Must not persist"}`},
		{"DELETE", ""},
	} {
		response := staffHTTP(f.router, req.method, path, admin, req.body)
		require.Equal(t, 500, response.Code, response.Body.String())
		require.NotContains(t, response.Body.String(), "staff_account_audit")
	}
	remaining, err := f.repo.GetByEmail(t.Context(), email)
	require.NoError(t, err)
	require.Equal(t, "Target", remaining.Name)
	require.Equal(t, 1, remaining.SessionVersion)
	require.Equal(t, 403, staffHTTP(f.router, "GET", staffTestPath, token, "").Code)
	consumed, err := f.repo.ConsumeLoginToken(t.Context(), link)
	require.NoError(t, err)
	require.Equal(t, target, consumed.ID)
	var action string
	require.NoError(t, f.pool.QueryRow(t.Context(), `SELECT string_agg(action,',') FROM staff_account_audit WHERE actor_id=$1 AND target_id=$2`, actor, target).Scan(&action))
	require.Equal(t, "create", action)
}

func TestStaffConcurrentDeletesKeepOneAdministrator(t *testing.T) {
	f := newStaffFixture(t)
	a, _, aToken := f.seed(t, "A", "admin")
	b, _, bToken := f.seed(t, "B", "admin")
	start, done := make(chan struct{}), make(chan int, 2)
	for id, token := range map[string]string{a: bToken, b: aToken} {
		go func() {
			<-start
			done <- staffHTTP(f.router, "DELETE", staffTestPath+"/"+id, token, "").Code
		}()
	}
	close(start)
	codes := []int{<-done, <-done}
	require.Contains(t, codes, 200)
	require.True(t, (codes[0] == 200 && (codes[1] == 401 || codes[1] == 403)) || (codes[1] == 200 && (codes[0] == 401 || codes[0] == 403)), "%v", codes)
	var admins, audits int
	require.NoError(t, f.pool.QueryRow(t.Context(), `SELECT count(*) FROM moderators WHERE id IN ($1,$2) AND role='admin'`, a, b).Scan(&admins))
	require.NoError(t, f.pool.QueryRow(t.Context(), `SELECT count(*) FROM staff_account_audit WHERE actor_id IN ($1,$2) AND target_id IN ($1,$2) AND action='delete'`, a, b).Scan(&audits))
	require.Equal(t, 1, admins)
	require.Equal(t, 1, audits)
}

func TestStaffStaleInflightEditAndDeleteFailAfterRevocation(t *testing.T) {
	for _, method := range []string{"PUT", "DELETE"} {
		t.Run(method, func(t *testing.T) {
			f := newStaffFixture(t)
			actor, _, actorToken := f.seed(t, "Actor", "admin")
			_, _, otherToken := f.seed(t, "Other", "admin")
			target, email, _ := f.seed(t, "Target", "moderator")
			gate := pausedStaffChecker{f.repo, make(chan struct{}), make(chan struct{})}
			paused := gin.New()
			RegisterStaffRoutes(paused, f.pool, f.tm, gate, "", false)
			done := make(chan int, 1)
			go func() {
				done <- staffHTTP(paused, method, staffTestPath+"/"+target, actorToken, `{"name":"Stale change"}`).Code
			}()
			defer close(gate.resume)
			select {
			case <-gate.read:
			case code := <-done:
				t.Fatalf("request returned %d before middleware read", code)
			case <-time.After(5 * time.Second):
				t.Fatal("request did not reach middleware")
			}
			revoked := staffHTTP(f.router, "PUT", staffTestPath+"/"+actor, otherToken, `{"role":"admin","active":false}`)
			require.Equal(t, 200, revoked.Code, revoked.Body.String())
			gate.resume <- struct{}{}
			require.Equal(t, 403, <-done)
			unchanged, err := f.repo.GetByEmail(t.Context(), email)
			require.NoError(t, err)
			require.Equal(t, "Target", unchanged.Name)
			var audits int
			require.NoError(t, f.pool.QueryRow(t.Context(), `SELECT count(*) FROM staff_account_audit WHERE actor_id=$1`, actor).Scan(&audits))
			require.Zero(t, audits)
		})
	}
}

func TestStaffHandoffUsesFreshSnapshotAfterWaiting(t *testing.T) {
	f := newStaffFixture(t)
	a, _, _ := f.seed(t, "A", "admin")
	b, _, _ := f.seed(t, "B", "admin")
	cfg := f.pool.Config()
	cfg.ConnConfig.RuntimeParams["default_transaction_isolation"] = "repeatable read"
	pool, err := pgxpool.NewWithConfig(t.Context(), cfg)
	require.NoError(t, err)
	t.Cleanup(pool.Close)
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	blocker, err := f.pool.Begin(ctx)
	require.NoError(t, err)
	defer func() { _ = blocker.Rollback(context.Background()) }()
	_, err = blocker.Exec(ctx, `SELECT pg_advisory_xact_lock(728304918)`)
	require.NoError(t, err)
	done := make(chan error, 2)
	for actor, target := range map[string]string{a: b, b: a} {
		go func() { done <- (staffDB{pool}).Update(ctx, actor, 1, target, "admin", false) }()
	}
	require.Eventually(t, func() bool {
		var waiting int
		err := f.pool.QueryRow(ctx, `SELECT count(*) FROM pg_locks
			WHERE locktype='advisory' AND objid=728304918 AND NOT granted
			AND database=(SELECT oid FROM pg_database WHERE datname=current_database())`).Scan(&waiting)
		return err == nil && waiting == 2
	}, 5*time.Second, 20*time.Millisecond, "both administrators must wait on the same staff lock")
	require.NoError(t, blocker.Commit(ctx))
	results := []error{<-done, <-done}
	require.ElementsMatch(t, []error{nil, errStaffForbidden}, results)
	var admins int
	require.NoError(t, f.pool.QueryRow(ctx, `SELECT count(*) FROM moderators WHERE id IN ($1,$2) AND role='admin'`, a, b).Scan(&admins))
	require.Equal(t, 1, admins)
}

func TestStaffListDoesNotDiscloseAccountsAfterInflightRevocation(t *testing.T) {
	f := newStaffFixture(t)
	actor, _, actorToken := f.seed(t, "Revoked reader", "admin")
	_, _, otherToken := f.seed(t, "Active administrator", "admin")
	gate := pausedStaffChecker{f.repo, make(chan struct{}), make(chan struct{})}
	paused := gin.New()
	RegisterStaffRoutes(paused, f.pool, f.tm, gate, "", false)
	done := make(chan *httptest.ResponseRecorder, 1)
	go func() {
		done <- staffHTTP(paused, "GET", staffTestPath, actorToken, "")
	}()
	defer close(gate.resume)
	select {
	case <-gate.read:
	case <-time.After(5 * time.Second):
		t.Fatal("request did not reach middleware")
	}
	revoked := staffHTTP(f.router, "PUT", staffTestPath+"/"+actor, otherToken, `{"role":"admin","active":false}`)
	require.Equal(t, 200, revoked.Code, revoked.Body.String())
	gate.resume <- struct{}{}
	response := <-done
	require.Equal(t, 403, response.Code)
	require.NotContains(t, response.Body.String(), "accounts")
	allowed := staffHTTP(f.router, "GET", staffTestPath, otherToken, "")
	require.Equal(t, 200, allowed.Code)
	require.Equal(t, "no-store", allowed.Header().Get("Cache-Control"))
}

func TestStaffCannotLeaveOnlyAnAdminWithoutLoginEmail(t *testing.T) {
	f := newStaffFixture(t)
	actor, _, actorToken := f.seed(t, "Login administrator", "admin")
	legacy, _, _ := f.seed(t, "Legacy administrator", "admin")
	_, err := f.pool.Exec(t.Context(), `UPDATE moderators SET email=NULL WHERE id=$1`, legacy)
	require.NoError(t, err)
	change := staffHTTP(f.router, "PUT", staffTestPath+"/"+actor, actorToken, `{"role":"moderator","active":true}`)
	require.Equal(t, 409, change.Code, change.Body.String())
	removeLegacy := staffHTTP(f.router, "DELETE", staffTestPath+"/"+legacy, actorToken, "")
	require.Equal(t, 200, removeLegacy.Code, removeLegacy.Body.String())
}

func TestStaffCannotChangeOnlyLoginCapableAdministratorEmail(t *testing.T) {
	f := newStaffFixture(t)
	id, oldEmail, token := f.seed(t, "Only login administrator", "admin")
	legacy, _, _ := f.seed(t, "Administrator without a login email", "admin")
	revoked, _, _ := f.seed(t, "Revoked administrator", "admin")
	_, err := f.pool.Exec(t.Context(), `UPDATE moderators SET email=NULL WHERE id=$1`, legacy)
	require.NoError(t, err)
	require.Equal(t, 200, staffHTTP(f.router, "PUT", staffTestPath+"/"+revoked, token, `{"role":"admin","active":false}`).Code)
	path := staffTestPath + "/" + id
	link := uuid.NewString()
	require.NoError(t, f.repo.SetLoginToken(t.Context(), id, link, time.Now().Add(time.Hour), 1))

	newEmail := id + "@changed.invalid"
	response := staffHTTP(f.router, "PUT", path, token, `{"name":"Must not persist","email":"`+newEmail+`"}`)
	require.Equal(t, 409, response.Code, response.Body.String())
	require.Contains(t, response.Body.String(), `"code":"email_change_disabled"`)
	unchanged, err := f.repo.GetByEmail(t.Context(), oldEmail)
	require.NoError(t, err)
	require.Equal(t, "Only login administrator", unchanged.Name)
	require.Equal(t, 1, unchanged.SessionVersion)
	_, err = f.repo.GetByEmail(t.Context(), newEmail)
	require.Error(t, err)
	var auditCount int
	require.NoError(t, f.pool.QueryRow(t.Context(), `SELECT count(*) FROM staff_account_audit WHERE target_id=$1`, id).Scan(&auditCount))
	require.Zero(t, auditCount)

	renamed := staffHTTP(f.router, "PUT", path, token, `{"name":"New display name"}`)
	require.Equal(t, 200, renamed.Code, renamed.Body.String())

	require.Equal(t, 200, staffHTTP(f.router, "GET", staffTestPath, token, "").Code)
	consumed, err := f.repo.ConsumeLoginToken(t.Context(), link)
	require.NoError(t, err)
	require.Equal(t, oldEmail, consumed.Email)
	require.Equal(t, "New display name", consumed.Name)
	require.Equal(t, 1, consumed.SessionVersion)
}

func TestStaffEmailEditStaysBlockedDuringConcurrentDemotion(t *testing.T) {
	f := newStaffFixture(t)
	survivor, oldEmail, survivorToken := f.seed(t, "Remaining administrator", "admin")
	demoted, _, demotedToken := f.seed(t, "Departing administrator", "admin")
	link := uuid.NewString()
	require.NoError(t, f.repo.SetLoginToken(t.Context(), survivor, link, time.Now().Add(time.Hour), 1))
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	blocker, err := f.pool.Begin(ctx)
	require.NoError(t, err)
	defer func() { _ = blocker.Rollback(context.Background()) }()
	_, err = blocker.Exec(ctx, `SELECT 1 FROM moderators WHERE id=$1 FOR UPDATE`, demoted)
	require.NoError(t, err)

	// Hold the demotion after it acquires the staff lock. The disabled email
	// path must not wait for it (or inspect the other administrator).
	mutate := func(id, token, body string) <-chan *httptest.ResponseRecorder {
		done := make(chan *httptest.ResponseRecorder, 1)
		go func() {
			req := httptest.NewRequestWithContext(ctx, http.MethodPut, staffTestPath+"/"+id, strings.NewReader(body))
			req.AddCookie(&http.Cookie{Name: "admin_session", Value: token})
			response := httptest.NewRecorder()
			f.router.ServeHTTP(response, req)
			done <- response
		}()
		return done
	}
	demotion := mutate(demoted, survivorToken, `{"role":"moderator","active":true}`)
	require.Eventually(t, func() bool {
		var held int
		err := f.pool.QueryRow(ctx, `SELECT count(*) FROM pg_locks
			WHERE locktype='advisory' AND objid=728304918 AND granted
			AND database=(SELECT oid FROM pg_database WHERE datname=current_database())`).Scan(&held)
		return err == nil && held == 1
	}, 5*time.Second, 20*time.Millisecond, "demotion must hold the staff lock")
	edit := mutate(survivor, survivorToken, `{"email":"`+survivor+`@changed.invalid"}`)
	select {
	case result := <-edit:
		require.Equal(t, 409, result.Code, result.Body.String())
		require.Contains(t, result.Body.String(), `"code":"email_change_disabled"`)
	case <-time.After(5 * time.Second):
		t.Fatal("disabled email edit waited for the staff write lock")
	}
	require.NoError(t, blocker.Commit(ctx))
	result := <-demotion
	require.Equal(t, 200, result.Code, result.Body.String())
	require.Equal(t, 401, staffHTTP(f.router, "GET", staffTestPath, demotedToken, "").Code)

	account, err := f.repo.GetByEmail(t.Context(), oldEmail)
	require.NoError(t, err)
	require.Equal(t, survivor, account.ID)
	require.Equal(t, 1, account.SessionVersion)
	require.Equal(t, 200, staffHTTP(f.router, "GET", staffTestPath, survivorToken, "").Code)
	consumed, err := f.repo.ConsumeLoginToken(t.Context(), link)
	require.NoError(t, err)
	require.Equal(t, oldEmail, consumed.Email)
}

func TestStaffCannotChangeAdministratorEmailEvenWithSignedInBackup(t *testing.T) {
	f := newStaffFixture(t)
	_, _, backupToken := f.seed(t, "Backup administrator", "admin")
	id, oldEmail, token := f.seed(t, "Editing administrator", "admin")
	link := uuid.NewString()
	require.NoError(t, f.repo.SetLoginToken(t.Context(), id, link, time.Now().Add(time.Hour), 1))
	newEmail := id + "@changed.invalid"
	response := staffHTTP(f.router, "PUT", staffTestPath+"/"+id, token, `{"email":"`+newEmail+`"}`)
	require.Equal(t, 409, response.Code, response.Body.String())
	require.Contains(t, response.Body.String(), `"code":"email_change_disabled"`)
	require.Equal(t, 200, staffHTTP(f.router, "GET", staffTestPath, token, "").Code)
	require.Equal(t, 200, staffHTTP(f.router, "GET", staffTestPath, backupToken, "").Code)
	_, err := f.repo.ConsumeLoginToken(t.Context(), link)
	require.NoError(t, err)
	saved, err := f.repo.GetByEmail(t.Context(), oldEmail)
	require.NoError(t, err)
	require.Equal(t, id, saved.ID)
	require.Equal(t, 1, saved.SessionVersion)
	_, err = f.repo.GetByEmail(t.Context(), newEmail)
	require.Error(t, err)
}
