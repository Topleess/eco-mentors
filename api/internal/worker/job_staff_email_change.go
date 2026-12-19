package worker

import (
	"context"
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/openmentor-io/openmentor/api/internal/staffemail"
	"github.com/openmentor-io/openmentor/api/pkg/email"
)

func (r *Repository) ClaimStaffEmailConfirmation(ctx context.Context, challenge string, hash []byte) (string, error) {
	var address string
	err := r.pool.QueryRow(ctx, `UPDATE staff_email_change AS change SET state='sending'
		FROM moderators AS actor, moderators AS target
		WHERE change.challenge_id=$1 AND change.code_hash=$2 AND change.state='queued' AND change.expires_at > clock_timestamp()
		AND actor.id=change.actor_id AND actor.role='admin' AND actor.session_version=change.actor_version
		AND target.id=change.target_id AND target.role IN ('admin','moderator') AND target.session_version=change.target_version
		AND NOT EXISTS (SELECT 1 FROM moderators AS owner WHERE owner.email=change.new_email)
		RETURNING change.new_email::text`, challenge, hash).Scan(&address)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil
	}
	return address, err
}

func (h *Handlers) staffEmailConfirmation(c *gin.Context, challenge, code, origin string) {
	const job = "staff-email-change"
	id, err := uuid.Parse(challenge)
	hash, valid := staffemail.Hash(code)
	if err != nil || id.String() != challenge || !valid {
		c.Status(http.StatusBadRequest)
		return
	}
	if h.staffEmailOrigin == "" || h.staffEmailOrigin != origin || h.email == nil {
		c.Status(http.StatusServiceUnavailable)
		return
	}
	ctx := c.Request.Context()
	address, err := h.repo.ClaimStaffEmailConfirmation(ctx, challenge, hash)
	if err != nil {
		c.Status(http.StatusServiceUnavailable)
		return
	}
	if address == "" {
		c.Status(http.StatusConflict)
		return
	}
	if err := h.sendEmail(ctx, job, email.Message{
		TemplateName: job, Recipient: address, RequireExactRecipient: true,
		Props: map[string]interface{}{"confirmation_code": code, "confirmation_url": h.staffEmailOrigin + staffemail.ConfirmationPath},
	}); err != nil {
		c.Status(http.StatusServiceUnavailable)
		return
	}
	c.Status(http.StatusNoContent)
}
