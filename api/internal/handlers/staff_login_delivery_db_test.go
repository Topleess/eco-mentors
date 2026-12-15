package handlers

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/openmentor-io/openmentor/api/config"
	"github.com/openmentor-io/openmentor/api/internal/repository"
	"github.com/openmentor-io/openmentor/api/internal/services"
	"github.com/openmentor-io/openmentor/api/internal/worker"
	workermail "github.com/openmentor-io/openmentor/api/pkg/email"
	"github.com/openmentor-io/openmentor/api/pkg/logger"
	"github.com/openmentor-io/openmentor/api/pkg/metrics"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
)

func staffLoginAuth(t *testing.T, f staffFixture, cfg *config.Config) *services.AdminAuthService {
	t.Helper()
	previousLogger := logger.Log
	logger.Log = zap.NewNop()
	t.Cleanup(func() { logger.Log = previousLogger })
	cfg.Server.BaseURL = "https://site.example.invalid"
	cfg.MentorSession.JWTSecret = "test-secret"
	cfg.MentorSession.JWTIssuer = "test"
	cfg.MentorSession.SessionTTLHours = 1
	cfg.MentorSession.LoginTokenTTLMinutes = 5
	return services.NewAdminAuthService(f.repo, cfg, nil, nil)
}

func TestStaffLegacyLoginTokenCannotEstablishMailboxProof(t *testing.T) {
	f := newStaffFixture(t)
	id, _, existing := f.seed(t, "Legacy staff account", "admin")
	auth := staffLoginAuth(t, f, &config.Config{})
	const oldCode = "atk_0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef_1700000000"
	// This is the old API's exact write shape: no delivery provenance.
	_, err := f.pool.Exec(t.Context(), `UPDATE moderators SET login_token=$2, login_token_expires_at=NOW()+INTERVAL '1 hour' WHERE id=$1`, id, repository.HashOneTimeToken(oldCode))
	require.NoError(t, err)
	_, session, err := auth.VerifyLogin(t.Context(), oldCode)
	require.NoError(t, err)
	claims, err := f.tm.ValidateAdminToken(session)
	require.NoError(t, err)
	require.False(t, claims.StaffMailboxVerified)
	claims, err = f.tm.ValidateAdminToken(existing)
	require.NoError(t, err)
	require.False(t, claims.StaffMailboxVerified)

	// The marker is part of the issued credential's hash, not a caller option.
	require.NoError(t, f.repo.SetLoginToken(t.Context(), id, oldCode, time.Now().Add(time.Hour), 1))
	_, _, err = auth.VerifyLogin(t.Context(), oldCode+"_mailbox")
	require.ErrorIs(t, err, services.ErrAdminInvalidLoginToken)
	const mailboxCode = oldCode + "_mailbox"
	require.NoError(t, f.repo.SetLoginToken(t.Context(), id, mailboxCode, time.Now().Add(time.Hour), 1))
	_, session, err = auth.VerifyLogin(t.Context(), mailboxCode)
	require.NoError(t, err)
	claims, err = f.tm.ValidateAdminToken(session)
	require.NoError(t, err)
	require.True(t, claims.StaffMailboxVerified)
}

func newStaffLoginWorker(t *testing.T, f staffFixture, sender worker.EmailSender) *gin.Engine {
	t.Helper()
	previousCounter, previousLogger := metrics.WorkerEmailSendsTotal, logger.Log
	metrics.WorkerEmailSendsTotal = prometheus.NewCounterVec(prometheus.CounterOpts{Name: "test_staff_delivery"}, []string{"template", "outcome"})
	logger.Log = zap.NewNop()
	t.Cleanup(func() { metrics.WorkerEmailSendsTotal, logger.Log = previousCounter, previousLogger })
	cfg := f.pool.Config()
	cfg.ConnConfig.RuntimeParams["role"] = "om_worker"
	pool, err := pgxpool.NewWithConfig(t.Context(), cfg)
	require.NoError(t, err)
	t.Cleanup(pool.Close)
	var role string
	require.NoError(t, pool.QueryRow(t.Context(), `SELECT current_user`).Scan(&role))
	require.Equal(t, "om_worker", role)
	jobs := worker.NewHandlers(worker.NewRepository(pool), sender, nil, &config.Config{})
	router := gin.New()
	router.POST("/jobs/moderator-login-email", jobs.ModeratorLoginEmail)
	return router
}

func TestStaffDelayedLoginJobNeverFollowsChangedAddress(t *testing.T) {
	f := newStaffFixture(t)
	id, oldEmail, _ := f.seed(t, "Staff address race", "admin")
	const replacement = "staff-replacement@example.invalid"
	const oldCode = "atk_0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef_1700000000"
	const newCode = "atk_fedcba9876543210fedcba9876543210fedcba9876543210fedcba9876543210_1700000000"

	mailbox := staffTestMailbox{messages: make(chan workermail.Message, 4)}
	router := newStaffLoginWorker(t, f, mailbox)
	const path = "/jobs/moderator-login-email"
	job := func(address, code string) int {
		data, err := json.Marshal(map[string]string{
			"type": "admin_login", "moderator_id": id, "moderator_email": address,
			"login_url": "https://site.example.invalid/admin/auth/callback?token=" + code,
		})
		require.NoError(t, err)
		return staffHTTP(router, http.MethodPost, path, "", string(data)).Code
	}

	require.NoError(t, f.repo.SetLoginToken(t.Context(), id, oldCode, time.Now().Add(time.Hour), 1))
	// Simulate the atomic database boundary of a future verified change. There is
	// deliberately no way to invoke an unverified email change via the API.
	_, err := f.pool.Exec(t.Context(), `UPDATE moderators SET email=$2, session_version=2,
		login_token=NULL, login_token_expires_at=NULL WHERE id=$1`, id, replacement)
	require.NoError(t, err)
	require.NoError(t, f.repo.SetLoginToken(t.Context(), id, newCode, time.Now().Add(time.Hour), 2))
	// An outdated address or superseded login token must not reach any mailbox.
	require.Equal(t, 200, job(oldEmail, oldCode))
	require.Equal(t, 200, job(replacement, oldCode))
	require.Equal(t, 200, job(oldEmail, newCode))
	require.Empty(t, mailbox.messages)
	_, err = f.repo.ConsumeLoginToken(t.Context(), oldCode)
	require.ErrorIs(t, err, repository.ErrTokenNotConsumable)

	require.Equal(t, 200, job(replacement, newCode))
	require.Len(t, mailbox.messages, 1)
	require.Equal(t, replacement, (<-mailbox.messages).Recipient)
	account, err := f.repo.ConsumeLoginToken(t.Context(), newCode)
	require.NoError(t, err)
	require.Equal(t, id, account.ID)
	require.Equal(t, replacement, account.Email)
	require.Equal(t, 200, job(replacement, newCode))
	require.Empty(t, mailbox.messages, "a consumed login token must not be delivered")

	require.NoError(t, f.repo.SetLoginToken(t.Context(), id, newCode, time.Now().Add(-time.Minute), 2))
	require.Equal(t, 200, job(replacement, newCode))
	require.Empty(t, mailbox.messages, "an expired login token must not be delivered")
}

func TestStaffLoginJobAlreadyInSenderCannotMoveToReplacementAddress(t *testing.T) {
	f := newStaffFixture(t)
	id, oldEmail, _ := f.seed(t, "Worker is sending", "admin")
	const oldCode = "atk_1123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef_1700000000"
	const replacement = "staff-replacement@example.invalid"
	sender := blockedStaffMail{make(chan workermail.Message, 1), make(chan struct{})}
	router := newStaffLoginWorker(t, f, sender)
	const path = "/jobs/moderator-login-email"
	require.NoError(t, f.repo.SetLoginToken(t.Context(), id, oldCode, time.Now().Add(time.Hour), 1))
	body, err := json.Marshal(map[string]string{
		"type": "admin_login", "moderator_id": id, "moderator_email": oldEmail,
		"login_url": "https://site.example.invalid/admin/auth/callback?token=" + oldCode,
	})
	require.NoError(t, err)
	status := make(chan int, 1)
	go func() { status <- staffHTTP(router, http.MethodPost, path, "", string(body)).Code }()
	t.Cleanup(func() {
		close(sender.resume)
		select {
		case got := <-status:
			require.Equal(t, 200, got)
		case <-time.After(5 * time.Second):
			t.Error("fake sender did not finish")
		}
	})
	var message workermail.Message
	select {
	case message = <-sender.started:
	case <-time.After(5 * time.Second):
		t.Fatal("valid job did not reach fake sender")
	}
	_, err = f.pool.Exec(t.Context(), `UPDATE moderators SET email=$2, session_version=2,
		login_token=NULL, login_token_expires_at=NULL WHERE id=$1`, id, replacement)
	require.NoError(t, err)
	require.Equal(t, oldEmail, message.Recipient)
	_, err = f.repo.ConsumeLoginToken(t.Context(), oldCode)
	require.ErrorIs(t, err, repository.ErrTokenNotConsumable)
}

type blockedStaffMail struct {
	started chan workermail.Message
	resume  chan struct{}
}

func (m blockedStaffMail) Send(ctx context.Context, msg workermail.Message) (string, error) {
	m.started <- msg
	select {
	case <-m.resume:
		return "blocked-staff-mail", nil
	case <-ctx.Done():
		return "", ctx.Err()
	}
}
