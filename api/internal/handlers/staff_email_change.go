package handlers

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"mime"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/openmentor-io/openmentor/api/config"
	"github.com/openmentor-io/openmentor/api/internal/middleware"
	"github.com/openmentor-io/openmentor/api/internal/models"
	"github.com/openmentor-io/openmentor/api/internal/staffemail"
	"github.com/openmentor-io/openmentor/api/pkg/jwt"
	"github.com/openmentor-io/openmentor/api/pkg/logger"
)

type staffEmailHandler struct {
	store                  staffDB
	origin                 string
	workerURL, workerToken string
	cookieDomain           string
	cookieSecure           bool
}

func RegisterStaffEmailRoutes(r *gin.Engine, pool *pgxpool.Pool, tm *jwt.TokenManager, checker middleware.AdminSessionChecker, cfg *config.Config) {
	if tm == nil || checker == nil {
		return
	}
	h := staffEmailHandler{
		store: staffDB{pool}, origin: staffemail.SiteOrigin(cfg.Server.BaseURL),
		workerURL: cfg.EventTriggers.ModeratorLoginEmailTriggerURL, workerToken: cfg.Worker.AuthToken,
		cookieDomain: cfg.MentorSession.CookieDomain, cookieSecure: cfg.MentorSession.CookieSecure,
	}
	g := r.Group("/api/v1/admin/staff", staffEmailOrigin(h.origin),
		middleware.AdminSessionMiddleware(tm, checker, cfg.MentorSession.CookieDomain, cfg.MentorSession.CookieSecure),
		middleware.BodySizeLimitMiddleware(4096))
	g.POST("/:id/email-change", researchAdminOnly, h.request)
	g.POST("/email-change/confirm", h.confirm)
}

func staffEmailOrigin(origin string) gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Header("Cache-Control", "no-store")
		if origin == "" {
			c.AbortWithStatusJSON(http.StatusServiceUnavailable, gin.H{"code": "delivery_unavailable"})
			return
		}
		values := c.Request.Header.Values("Origin")
		if len(values) != 1 || values[0] != origin {
			c.AbortWithStatusJSON(http.StatusForbidden, gin.H{"code": "invalid_origin"})
			return
		}
		if kind, _, err := mime.ParseMediaType(c.GetHeader("Content-Type")); err != nil || kind != "application/json" {
			c.AbortWithStatusJSON(http.StatusUnsupportedMediaType, gin.H{"code": "invalid_input"})
		}
	}
}

func staffEmailSession(c *gin.Context) (*models.AdminSession, bool) {
	session, err := middleware.GetAdminSession(c)
	if err != nil {
		c.JSON(http.StatusUnauthorized, gin.H{"code": "unauthorized"})
		return nil, false
	}
	if !recentStaffMailbox(session) {
		staffEmailIssue(c, errStaffFreshLogin)
		return nil, false
	}
	return session, true
}

func (h staffEmailHandler) request(c *gin.Context) {
	session, ok := staffEmailSession(c)
	if !ok {
		return
	}
	var address string
	id, valid := staffPathID(c.Param("id"))
	if !valid || !decodeStaffUpdate(c.Request.Body, map[string]any{"email": &address}) || !normalizeStaffIdentity(nil, &address) {
		c.JSON(http.StatusBadRequest, gin.H{"code": "invalid_input"})
		return
	}
	if h.workerURL == "" || h.workerToken == "" {
		c.JSON(http.StatusServiceUnavailable, gin.H{"code": "delivery_unavailable"})
		return
	}
	ctx := c.Request.Context()
	job := staffemail.Job{Type: staffemail.JobType, ChallengeID: uuid.NewString(), Code: staffemail.NewCode(), Origin: h.origin}
	hash, _ := staffemail.Hash(job.Code)
	if err := h.store.beginEmailChange(ctx, session, id, address, job.ChallengeID, hash); err != nil {
		staffEmailIssue(c, err)
		return
	}
	ack := h.deliver(ctx, job)
	// Persist the worker's outcome even if the browser dropped its connection.
	finishCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 3*time.Second)
	defer cancel()
	delivered, err := h.store.finishEmailDelivery(finishCtx, job.ChallengeID, ack)
	if err != nil || !delivered {
		logger.Warn("Staff email confirmation delivery not acknowledged")
		c.JSON(http.StatusServiceUnavailable, gin.H{"code": "delivery_unavailable"})
		return
	}
	c.JSON(http.StatusAccepted, gin.H{"ok": true})
}

var staffEmailWorkerClient = &http.Client{
	// No environment proxy: this is a private request carrying a code and worker secret.
	Transport:     &http.Transport{MaxIdleConns: 8, IdleConnTimeout: 30 * time.Second},
	Timeout:       8 * time.Second,
	CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
}

func (h staffEmailHandler) deliver(ctx context.Context, job staffemail.Job) bool {
	body, err := json.Marshal(job)
	if err != nil {
		return false
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, h.workerURL, bytes.NewReader(body))
	if err != nil {
		return false
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Worker-Token", h.workerToken)
	res, err := staffEmailWorkerClient.Do(req)
	if err != nil {
		return false
	}
	defer res.Body.Close() //nolint:errcheck
	return res.StatusCode == http.StatusNoContent
}

func (h staffEmailHandler) confirm(c *gin.Context) {
	session, ok := staffEmailSession(c)
	if !ok {
		return
	}
	var code string
	if !decodeStaffUpdate(c.Request.Body, map[string]any{"token": &code}) {
		c.JSON(http.StatusBadRequest, gin.H{"code": "invalid_input"})
		return
	}
	hash, valid := staffemail.Hash(code)
	if !valid {
		staffEmailIssue(c, errStaffEmailCode)
		return
	}
	if err := h.store.confirmEmailChange(c.Request.Context(), session, hash); err != nil {
		staffEmailIssue(c, err)
		return
	}
	middleware.ClearAdminSessionCookie(c, h.cookieDomain, h.cookieSecure)
	c.JSON(http.StatusOK, gin.H{"ok": true})
}

func staffEmailIssue(c *gin.Context, err error) {
	var pgErr *pgconn.PgError
	switch {
	case errors.Is(err, errStaffFreshLogin):
		c.JSON(http.StatusForbidden, gin.H{"code": "recent_login_required"})
	case errors.Is(err, errStaffForbidden):
		c.JSON(http.StatusForbidden, gin.H{"code": "forbidden"})
	case errors.Is(err, errStaffAdminHandoff):
		respondStaffAdminHandoff(c)
	case errors.Is(err, errStaffEmailRate):
		c.JSON(http.StatusTooManyRequests, gin.H{"code": "email_change_rate_limited"})
	case errors.Is(err, errStaffEmailConflict), errors.As(err, &pgErr) && pgErr.Code == "23505":
		c.JSON(http.StatusConflict, gin.H{"code": "email_unavailable"})
	case errors.Is(err, errStaffEmailCode):
		c.JSON(http.StatusConflict, gin.H{"code": "invalid_code"})
	case errors.Is(err, pgx.ErrNoRows):
		c.JSON(http.StatusNotFound, gin.H{"code": "not_found"})
	default:
		logger.Warn("Staff email change could not complete")
		c.JSON(http.StatusServiceUnavailable, gin.H{"code": "email_change_unavailable"})
	}
}
