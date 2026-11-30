package worker

import (
	"context"
	"fmt"
	"net/http"
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/sesv2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/openmentor-io/openmentor/api/config"
	"github.com/openmentor-io/openmentor/api/pkg/email"
)

// recordingLoginSES is the transport boundary; the real sender still chooses
// the recipient and renders the email.
type recordingLoginSES struct {
	inputs []*sesv2.SendEmailInput
}

func (s *recordingLoginSES) SendEmail(_ context.Context, input *sesv2.SendEmailInput, _ ...func(*sesv2.Options)) (*sesv2.SendEmailOutput, error) {
	s.inputs = append(s.inputs, input)
	return &sesv2.SendEmailOutput{MessageId: aws.String("fake-ses-message")}, nil
}

func TestLoginEmailSESRecipient(t *testing.T) {
	const (
		staffAddress  = "staff-recipient@example.com"
		override      = "dev-inbox@example.org"
		staffToken    = "synthetic-staff-credential-123"
		staffLink     = "https://client.example/admin/auth/callback?token=" + staffToken
		staffPayload  = `{"type":"admin_login","moderator_id":"` + testModeratorID + `","moderator_email":"` + staffAddress + `","login_url":"` + staffLink + `"}`
		mentorLink    = "https://client.example/mentor/auth/callback?token=synthetic-mentor-credential-456"
		mentorPayload = `{"type":"mentor_login","mentor_id":"m1","login_url":"` + mentorLink + `"}`
	)

	cases := []struct {
		name, appEnv, override, wantRecipient string
		mentor                                bool
	}{
		{name: "staff staging rejects conflicting override", appEnv: "staging", override: override},
		{name: "staff staging rejects case-variant override", appEnv: "staging", override: "Staff-recipient@example.com"},
		{name: "staff development rejects conflicting override", appEnv: "development", override: override},
		{name: "staff staging without override", appEnv: "staging", wantRecipient: staffAddress},
		{name: "staff staging with exactly matching override", appEnv: "staging", override: staffAddress, wantRecipient: staffAddress},
		{name: "staff production without override", appEnv: "production", wantRecipient: staffAddress},
		// Production startup rejects overrides; the sender itself still treats one as inactive.
		{name: "staff production sender ignores override", appEnv: "production", override: override, wantRecipient: staffAddress},
		{name: "mentor staging still reroutes", appEnv: "staging", override: override, wantRecipient: override, mentor: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			logs := observeLogs(t)
			env := newJobsTestEnvWithConfig(func(cfg *config.Config) {
				cfg.Server.AppEnv = tc.appEnv
				cfg.Email.DevEmailOverride = tc.override
			})
			ses := &recordingLoginSES{}
			env.handlers.email = email.NewSenderWithClient(ses, tc.appEnv, tc.override)
			env.repo.moderators[testModeratorID] = &JobModerator{ID: testModeratorID, Email: staffAddress}
			env.repo.mentors["m1"] = testMentor("m1")

			path, payload, link := "/jobs/moderator-login-email", staffPayload, staffLink
			if tc.mentor {
				path, payload, link = "/jobs/mentor-login-email", mentorPayload, mentorLink
			}
			resp := env.do(http.MethodPost, path, []byte(payload))
			event := env.tracker.last()
			require.NotNil(t, event)
			if tc.wantRecipient == "" {
				assert.Zero(t, len(ses.inputs), "blocked staff credentials must never reach SES")
				assert.Equal(t, http.StatusInternalServerError, resp.Code)
				assert.JSONEq(t, `{"success":false,"error":"Failed to send email"}`, resp.Body.String())
				assert.Equal(t, "error", event.props["outcome"])
				assert.Equal(t, "email_send_failed", event.props["error_type"])
				assert.Contains(t, renderedLogs(logs), "DEV_EMAIL_OVERRIDE conflicts with required email recipient")
			} else {
				assert.Equal(t, http.StatusOK, resp.Code)
				assert.JSONEq(t, `{"success":true}`, resp.Body.String())
				assert.Equal(t, "success", event.props["outcome"])
				require.Len(t, ses.inputs, 1)
				input := ses.inputs[0]
				assert.Equal(t, []string{tc.wantRecipient}, input.Destination.ToAddresses)
				assert.Empty(t, input.Destination.CcAddresses)
				assert.Empty(t, input.Destination.BccAddresses)
				assert.Contains(t, aws.ToString(input.Content.Simple.Body.Text.Data), link)
				assert.Contains(t, aws.ToString(input.Content.Simple.Body.Html.Data), link)
			}
			if !tc.mentor {
				sinks := renderedLogs(logs) + resp.Body.String() + fmt.Sprint(env.tracker.events)
				for _, value := range []string{"staff-recipient", "Staff-recipient", "dev-inbox", staffToken} {
					assert.NotContains(t, sinks, value)
				}
				assert.NotContains(t, renderedLogs(logs), "rerouting email")
			}
		})
	}
}
