package worker

import (
	"net/http"
	"net/url"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"go.uber.org/zap"

	"github.com/openmentor-io/openmentor/api/internal/staffemail"
	"github.com/openmentor-io/openmentor/api/pkg/analytics"
	"github.com/openmentor-io/openmentor/api/pkg/email"
	"github.com/openmentor-io/openmentor/api/pkg/logger"
)

// mentorLoginPayload mirrors the JSON the API's mentor auth service POSTs
// via MENTOR_LOGIN_EMAIL_TRIGGER_URL (see internal/services/mentor_auth_service.go).
type mentorLoginPayload struct {
	Type     string `json:"type"`
	MentorID string `json:"mentor_id"`
	LoginURL string `json:"login_url"`
}

// moderatorLoginPayload mirrors the JSON the API's admin auth service POSTs
// via MODERATOR_LOGIN_EMAIL_TRIGGER_URL (see internal/services/admin_auth_service.go).
type moderatorLoginPayload struct {
	Type           string `json:"type"`
	ModeratorID    string `json:"moderator_id"`
	ModeratorEmail string `json:"moderator_email"`
	LoginURL       string `json:"login_url"`
	ChallengeID    string `json:"challenge_id"`
	Code           string `json:"code"`
	Origin         string `json:"origin"`
}

// MentorLoginEmail ports openmentor-func/mentor-login-email/index.ts:
// send the magic-link login email to a mentor.
func (h *Handlers) MentorLoginEmail(c *gin.Context) {
	ctx := c.Request.Context()
	const job = "mentor-login-email"

	var payload mentorLoginPayload
	if err := c.ShouldBindJSON(&payload); err != nil || payload.Type != "mentor_login" {
		h.track(ctx, analytics.EventMentorAuthLoginEmailSent, analytics.SystemDistinctID("worker"), map[string]interface{}{
			"outcome": "invalid_payload_type",
		})
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "error": "Invalid payload: type must be 'mentor_login'"})
		return
	}

	if payload.MentorID == "" {
		h.track(ctx, analytics.EventMentorAuthLoginEmailSent, analytics.SystemDistinctID("worker"), map[string]interface{}{
			"outcome": "missing_mentor_id",
		})
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "error": "Invalid payload: missing mentor_id"})
		return
	}

	if payload.LoginURL == "" {
		h.track(ctx, analytics.EventMentorAuthLoginEmailSent, analytics.MentorDistinctID(payload.MentorID), map[string]interface{}{
			"mentor_id": payload.MentorID,
			"outcome":   "missing_login_url",
		})
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "error": "Invalid payload: missing login_url"})
		return
	}

	mentor, err := h.repo.GetJobMentorByID(ctx, payload.MentorID)
	if err != nil {
		logger.Error("[Mentor Login Email] Failed to fetch mentor", zap.String("mentor_id", payload.MentorID), logger.RedactedError(err))
		h.track(ctx, analytics.EventMentorAuthLoginEmailSent, analytics.SystemDistinctID("worker"), map[string]interface{}{
			"outcome":    "error",
			"error_type": errTypeDBError,
		})
		c.JSON(http.StatusInternalServerError, gin.H{"success": false, "error": "Failed to fetch mentor"})
		return
	}
	if mentor == nil {
		logger.Warn("[Mentor Login Email] Mentor not found", zap.String("mentor_id", payload.MentorID))
		h.track(ctx, analytics.EventMentorAuthLoginEmailSent, analytics.MentorDistinctID(payload.MentorID), map[string]interface{}{
			"mentor_id": payload.MentorID,
			"outcome":   "mentor_not_found",
		})
		c.JSON(http.StatusNotFound, gin.H{"success": false, "error": "Mentor not found"})
		return
	}

	sendErr := h.sendEmail(ctx, job, email.Message{
		TemplateName: "mentor-login",
		Recipient:    mentor.Email,
		Props: map[string]interface{}{
			"mentor_name": mentor.Name,
			"login_url":   payload.LoginURL,
		},
	})
	if sendErr != nil {
		h.track(ctx, analytics.EventMentorAuthLoginEmailSent, analytics.SystemDistinctID("worker"), map[string]interface{}{
			"outcome":    "error",
			"error_type": errTypeEmailSendFailed,
		})
		c.JSON(http.StatusInternalServerError, gin.H{"success": false, "error": "Failed to send email"})
		return
	}

	logger.Info("[Mentor Login Email] Sent", zap.String("mentor_id", mentor.ID))
	h.track(ctx, analytics.EventMentorAuthLoginEmailSent, analytics.MentorDistinctID(mentor.ID), map[string]interface{}{
		"mentor_id":         mentor.ID,
		"delivery_channels": 1,
		"outcome":           "success",
	})
	c.JSON(http.StatusOK, gin.H{"success": true})
}

// ModeratorLoginEmail sends the staff magic link to the mailbox for which it
// was issued. A delayed job must never resolve a replacement recipient.
func (h *Handlers) ModeratorLoginEmail(c *gin.Context) {
	ctx := c.Request.Context()
	const job = "moderator-login-email"

	var payload moderatorLoginPayload
	err := c.ShouldBindJSON(&payload)
	if err == nil && payload.Type == staffemail.JobType {
		h.staffEmailConfirmation(c, payload.ChallengeID, payload.Code, payload.Origin)
		return
	}
	if err != nil || payload.Type != "admin_login" {
		h.track(ctx, analytics.EventAdminAuthLoginEmailSent, analytics.SystemDistinctID("worker"), map[string]interface{}{
			"outcome": "invalid_payload_type",
		})
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "error": "Invalid payload: type must be 'admin_login'"})
		return
	}

	moderatorProps := func(outcome string) map[string]interface{} {
		props := map[string]interface{}{"outcome": outcome}
		if payload.ModeratorID != "" {
			props["moderator_id"] = payload.ModeratorID
		}
		return props
	}

	token, ok := moderatorLoginURLToken(payload.LoginURL)
	id, idErr := uuid.Parse(payload.ModeratorID)
	if !ok || idErr != nil || id.String() != payload.ModeratorID || payload.ModeratorEmail == "" {
		h.track(ctx, analytics.EventAdminAuthLoginEmailSent, analytics.SystemDistinctID("worker"), map[string]interface{}{"outcome": "invalid_payload"})
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "error": "Invalid staff login job"})
		return
	}

	name, current, err := h.repo.FindCurrentModeratorLoginJob(ctx, payload.ModeratorID, payload.ModeratorEmail, token)
	if err != nil {
		logger.Error("[Moderator Login Email] Failed to check login job", logger.RedactedError(err))
		h.track(ctx, analytics.EventAdminAuthLoginEmailSent, analytics.SystemDistinctID("worker"), map[string]interface{}{
			"outcome":    "error",
			"error_type": errTypeDBError,
		})
		c.JSON(http.StatusInternalServerError, gin.H{"success": false, "error": "Failed to check login job"})
		return
	}
	if !current {
		logger.Info("[Moderator Login Email] Skipping stale login job")
		h.track(ctx, analytics.EventAdminAuthLoginEmailSent, analytics.SystemDistinctID("worker"), map[string]interface{}{"outcome": "stale_login_job"})
		c.JSON(http.StatusOK, gin.H{"success": true, "skipped": true})
		return
	}
	if name == "" {
		name = "moderator"
	}

	sendErr := h.sendEmail(ctx, job, email.Message{
		TemplateName:          "mentor-login",
		Recipient:             payload.ModeratorEmail,
		RequireExactRecipient: true,
		Props: map[string]interface{}{
			"mentor_name": name,
			"login_url":   payload.LoginURL,
		},
	})
	if sendErr != nil {
		h.track(ctx, analytics.EventAdminAuthLoginEmailSent, analytics.SystemDistinctID("worker"), map[string]interface{}{
			"outcome":    "error",
			"error_type": errTypeEmailSendFailed,
		})
		c.JSON(http.StatusInternalServerError, gin.H{"success": false, "error": "Failed to send email"})
		return
	}

	logger.Info("[Moderator Login Email] Sent")
	h.track(ctx, analytics.EventAdminAuthLoginEmailSent, analytics.ModeratorDistinctID(payload.ModeratorID), moderatorProps("success"))
	c.JSON(http.StatusOK, gin.H{"success": true})
}

func moderatorLoginURLToken(raw string) (string, bool) {
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Hostname() == "" || u.User != nil || u.Fragment != "" {
		return "", false
	}
	if !strings.HasSuffix(u.Path, "/admin/auth/callback") {
		return "", false
	}
	query, err := url.ParseQuery(u.RawQuery)
	if err != nil || len(query) != 1 || len(query["token"]) != 1 || query["token"][0] == "" {
		return "", false
	}
	return query["token"][0], true
}
