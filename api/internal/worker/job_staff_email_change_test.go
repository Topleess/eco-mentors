package worker

import (
	"encoding/json"
	"net/http"
	"testing"

	"github.com/openmentor-io/openmentor/api/config"
	"github.com/openmentor-io/openmentor/api/internal/staffemail"
	"github.com/stretchr/testify/require"
)

func TestStaffEmailWorkerRendersOnlyForBoundRecipient(t *testing.T) {
	const origin = "https://staff.example.invalid"
	env := newJobsTestEnvWithConfig(func(cfg *config.Config) { cfg.Server.BaseURL = origin })
	env.repo.staffEmailRecipient = "new@example.invalid"
	job := staffemail.Job{Type: staffemail.JobType, ChallengeID: testModeratorID, Code: staffemail.NewCode(), Origin: "https://other.example.invalid"}
	body, err := json.Marshal(job)
	require.NoError(t, err)
	res := env.do(http.MethodPost, "/jobs/moderator-login-email", body)
	require.Equal(t, http.StatusServiceUnavailable, res.Code)
	require.Empty(t, env.sender.attempts)
	job.Origin = origin
	body, err = json.Marshal(job)
	require.NoError(t, err)
	res = env.do(http.MethodPost, "/jobs/moderator-login-email", body)
	require.Equal(t, http.StatusNoContent, res.Code)
	require.Empty(t, res.Body.String())
	require.Equal(t, []string{"staff-email-change"}, env.sender.templates())
	msg := env.sender.attempts[0]
	require.True(t, msg.RequireExactRecipient)
	require.Equal(t, "new@example.invalid", msg.Recipient)
	require.Equal(t, origin+staffemail.ConfirmationPath, msg.Props["confirmation_url"])
	require.Empty(t, env.tracker.events)
}
