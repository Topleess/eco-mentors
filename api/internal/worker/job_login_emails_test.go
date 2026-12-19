package worker

import (
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/openmentor-io/openmentor/api/pkg/analytics"
)

func TestMentorLoginEmailHappyPath(t *testing.T) {
	env := newJobsTestEnv()
	env.repo.mentors["m1"] = testMentor("m1")

	body := []byte(`{"type":"mentor_login","mentor_id":"m1","login_url":"https://openmentor.io/mentor/auth/callback?token=t"}`)
	w := env.do(http.MethodPost, "/jobs/mentor-login-email", body)

	assert.Equal(t, http.StatusOK, w.Code)
	require.Equal(t, []string{"mentor-login"}, env.sender.templates())
	msg := env.sender.attempts[0]
	assert.Equal(t, "john@example.com", msg.Recipient)
	assert.Equal(t, "John Doe", msg.Props["mentor_name"])
	assert.Equal(t, "https://openmentor.io/mentor/auth/callback?token=t", msg.Props["login_url"])

	event := env.tracker.last()
	require.NotNil(t, event)
	assert.Equal(t, analytics.EventMentorAuthLoginEmailSent, event.event)
	assert.Equal(t, "mentor:m1", event.distinctID)
	assert.Equal(t, "success", event.props["outcome"])
	assert.Equal(t, 1, event.props["delivery_channels"])
}

func TestMentorLoginEmailInvalidPayloads(t *testing.T) {
	tests := []struct {
		name        string
		body        string
		wantOutcome string
	}{
		{"empty body", ``, "invalid_payload_type"},
		{"wrong type", `{"type":"admin_login","mentor_id":"m1","login_url":"u"}`, "invalid_payload_type"},
		{"missing mentor_id", `{"type":"mentor_login","login_url":"u"}`, "missing_mentor_id"},
		{"missing login_url", `{"type":"mentor_login","mentor_id":"m1"}`, "missing_login_url"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			env := newJobsTestEnv()
			env.repo.mentors["m1"] = testMentor("m1")

			w := env.do(http.MethodPost, "/jobs/mentor-login-email", []byte(tt.body))

			assert.Equal(t, http.StatusBadRequest, w.Code)
			assert.Empty(t, env.sender.attempts)

			event := env.tracker.last()
			require.NotNil(t, event)
			assert.Equal(t, tt.wantOutcome, event.props["outcome"])
		})
	}
}

func TestMentorLoginEmailMentorNotFound(t *testing.T) {
	env := newJobsTestEnv()

	body := []byte(`{"type":"mentor_login","mentor_id":"ghost","login_url":"u"}`)
	w := env.do(http.MethodPost, "/jobs/mentor-login-email", body)

	assert.Equal(t, http.StatusNotFound, w.Code)
	assert.Empty(t, env.sender.attempts)

	event := env.tracker.last()
	require.NotNil(t, event)
	assert.Equal(t, "mentor_not_found", event.props["outcome"])
}

func TestMentorLoginEmailSendFailure(t *testing.T) {
	env := newJobsTestEnv()
	env.repo.mentors["m1"] = testMentor("m1")
	env.sender.failAll = true

	body := []byte(`{"type":"mentor_login","mentor_id":"m1","login_url":"u"}`)
	w := env.do(http.MethodPost, "/jobs/mentor-login-email", body)

	assert.Equal(t, http.StatusInternalServerError, w.Code)

	event := env.tracker.last()
	require.NotNil(t, event)
	assert.Equal(t, "error", event.props["outcome"])
	assert.Equal(t, "email_send_failed", event.props["error_type"])
}

const (
	testModeratorID = "a61b7f95-84cb-4750-9b4b-1c38927c5d1f"
	validStaffJob   = `{"type":"admin_login","moderator_id":"` + testModeratorID + `","moderator_email":"alice@openmentor.io","login_url":"https://openmentor.io/admin/auth/callback?token=t"}`
)

func TestModeratorLoginEmailByID(t *testing.T) {
	env := newJobsTestEnv()
	env.repo.moderators[testModeratorID] = &JobModerator{ID: testModeratorID, Name: "Alice Admin", Email: "alice@openmentor.io"}
	w := env.do(http.MethodPost, "/jobs/moderator-login-email", []byte(validStaffJob))

	assert.Equal(t, http.StatusOK, w.Code)
	require.Equal(t, []string{"mentor-login"}, env.sender.templates())
	msg := env.sender.attempts[0]
	assert.Equal(t, "alice@openmentor.io", msg.Recipient)
	assert.Equal(t, "Alice Admin", msg.Props["mentor_name"])

	event := env.tracker.last()
	require.NotNil(t, event)
	assert.Equal(t, analytics.EventAdminAuthLoginEmailSent, event.event)
	assert.Equal(t, "moderator:"+testModeratorID, event.distinctID)
	assert.Equal(t, "success", event.props["outcome"])
}

func TestModeratorLoginEmailRejectsUnboundRecipient(t *testing.T) {
	env := newJobsTestEnv()
	body := []byte(`{"type":"admin_login","moderator_email":"mods@openmentor.io","login_url":"https://openmentor.io/admin/auth/callback?token=t"}`)
	w := env.do(http.MethodPost, "/jobs/moderator-login-email", body)

	assert.Equal(t, http.StatusBadRequest, w.Code)
	assert.Empty(t, env.sender.attempts)
}

func TestModeratorLoginEmailInvalidAndMissing(t *testing.T) {
	tests := []struct {
		name        string
		body        string
		wantCode    int
		wantOutcome string
	}{
		{"wrong type", `{"type":"mentor_login","login_url":"u"}`, http.StatusBadRequest, "invalid_payload_type"},
		{"missing login_url", `{"type":"admin_login","moderator_id":"` + testModeratorID + `","moderator_email":"a@b.c"}`, http.StatusBadRequest, "invalid_payload"},
		{"ambiguous token", `{"type":"admin_login","moderator_id":"` + testModeratorID + `","moderator_email":"a@b.c","login_url":"https://openmentor.io/admin/auth/callback?token=t&token=x"}`, http.StatusBadRequest, "invalid_payload"},
		{"moderator not found", validStaffJob, http.StatusOK, "stale_login_job"},
		{"missing email", `{"type":"admin_login","moderator_id":"` + testModeratorID + `","login_url":"https://openmentor.io/admin/auth/callback?token=t"}`, http.StatusBadRequest, "invalid_payload"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			env := newJobsTestEnv()

			w := env.do(http.MethodPost, "/jobs/moderator-login-email", []byte(tt.body))

			assert.Equal(t, tt.wantCode, w.Code)
			assert.Empty(t, env.sender.attempts)

			event := env.tracker.last()
			require.NotNil(t, event)
			assert.Equal(t, analytics.EventAdminAuthLoginEmailSent, event.event)
			assert.Equal(t, tt.wantOutcome, event.props["outcome"])
		})
	}
}

func TestModeratorLoginEmailSendFailure(t *testing.T) {
	env := newJobsTestEnv()
	env.repo.moderators[testModeratorID] = &JobModerator{ID: testModeratorID, Email: "alice@openmentor.io"}
	env.sender.failAll = true
	w := env.do(http.MethodPost, "/jobs/moderator-login-email", []byte(validStaffJob))

	assert.Equal(t, http.StatusInternalServerError, w.Code)

	event := env.tracker.last()
	require.NotNil(t, event)
	assert.Equal(t, "error", event.props["outcome"])
	assert.Equal(t, "email_send_failed", event.props["error_type"])
}
