package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/mail"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/gin-gonic/gin"
	"github.com/gin-gonic/gin/binding"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/openmentor-io/openmentor/api/internal/middleware"
	"github.com/openmentor-io/openmentor/api/internal/models"
	"github.com/openmentor-io/openmentor/api/pkg/jwt"
)

type staffAccount struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Email  string `json:"email"`
	Role   string `json:"role"`
	Active bool   `json:"active"`
}
type staffStore interface {
	List(context.Context, string, int) ([]staffAccount, error)
	Create(context.Context, string, int, staffAccount) error
	Update(context.Context, string, int, string, string, bool) error
	Rename(context.Context, string, int, string, string) error
	Delete(context.Context, string, int, string) error
}
type staffDB struct{ pool *pgxpool.Pool }

func (s staffDB) beginWrite(ctx context.Context) (pgx.Tx, error) {
	// Read role, session version and admin count from snapshots taken after the lock.
	return s.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.ReadCommitted})
}

func (s staffDB) List(ctx context.Context, actor string, version int) ([]staffAccount, error) {
	// Authorization and the list must come from the same snapshot. Otherwise a
	// request paused after middleware could read the list after revocation.
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx) //nolint:errcheck // No writes; release the snapshot.
	if err := staffAuthorize(ctx, tx, actor, version, false); err != nil {
		return nil, err
	}
	rows, err := tx.Query(ctx, `SELECT id, name, COALESCE(email::text,''), CASE WHEN role = 'revoked' THEN revoked_role ELSE role END, role <> 'revoked' FROM moderators ORDER BY name,id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := []staffAccount{}
	for rows.Next() {
		var a staffAccount
		if err := rows.Scan(&a.ID, &a.Name, &a.Email, &a.Role, &a.Active); err != nil {
			return nil, err
		}
		result = append(result, a)
	}
	return result, rows.Err()
}
func (s staffDB) Create(ctx context.Context, actor string, version int, a staffAccount) error {
	tx, err := s.beginWrite(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx) //nolint:errcheck // Best-effort rollback after commit or failure.
	if err := staffLockAndAuthorize(ctx, tx, actor, version); err != nil {
		return err
	}
	var id string
	if err := tx.QueryRow(ctx, `INSERT INTO moderators (name,email,role) VALUES ($1,$2,$3) RETURNING id`, a.Name, a.Email, a.Role).Scan(&id); err != nil {
		return err
	}
	if _, err = tx.Exec(ctx, `INSERT INTO staff_account_audit (actor_id, target_id, action, new_role) VALUES ($1,$2,'create',$3)`, actor, id, a.Role); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

var errStaffForbidden = errors.New("staff actor no longer admin")
var errStaffAdminHandoff = errors.New("another signed-in administrator with a login address must perform this change")
var errStaffSelfDelete = errors.New("administrator cannot delete own account")

func staffLockAndAuthorize(ctx context.Context, tx pgx.Tx, actor string, version int) error {
	if err := staffLock(ctx, tx); err != nil {
		return err
	}
	return staffAuthorize(ctx, tx, actor, version, true)
}

func staffLock(ctx context.Context, tx pgx.Tx) error {
	_, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(728304918)`)
	return err
}

func staffAuthorize(ctx context.Context, tx pgx.Tx, actor string, version int, lock bool) error {
	query := `SELECT role, session_version FROM moderators WHERE id=$1`
	if lock {
		query = `SELECT role, session_version FROM moderators WHERE id=$1 FOR UPDATE`
	}
	var role string
	var currentVersion int
	if err := tx.QueryRow(ctx, query, actor).Scan(&role, &currentVersion); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return errStaffForbidden
		}
		return err
	}
	if role != staffAdminRole || !middleware.AdminSessionVersionCurrent(version, currentVersion) {
		return errStaffForbidden
	}
	return nil
}

func (s staffDB) Update(ctx context.Context, actor string, version int, id, role string, active bool) error {
	tx, err := s.beginWrite(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx) //nolint:errcheck
	if err := staffLockAndAuthorize(ctx, tx, actor, version); err != nil {
		return err
	}
	var oldRole string
	if err := tx.QueryRow(ctx, `SELECT role FROM moderators WHERE id=$1 FOR UPDATE`, id).Scan(&oldRole); err != nil {
		return err
	}
	if active && role == oldRole {
		// A no-op must not invalidate an administrator's sessions and login links.
		return nil
	}
	if oldRole == staffAdminRole && (!active || role != staffAdminRole) {
		if err := staffRequireAdminHandoff(ctx, tx, actor, id); err != nil {
			return err
		}
	}
	newRole := role
	var savedRole any
	if !active {
		newRole = "revoked"
		savedRole = role
	}
	_, err = tx.Exec(ctx, `UPDATE moderators SET role=$2, revoked_role=$3, session_version=session_version+1, login_token=NULL, login_token_expires_at=NULL, updated_at=now() WHERE id=$1`, id, newRole, savedRole)
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `INSERT INTO staff_account_audit(actor_id,target_id,action,new_role) VALUES ($1,$2,'update',$3)`, actor, id, newRole)
	if err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (s staffDB) Rename(ctx context.Context, actor string, version int, id, name string) error {
	tx, err := s.beginWrite(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx) //nolint:errcheck // Best-effort rollback after commit or failure.
	if err := staffLockAndAuthorize(ctx, tx, actor, version); err != nil {
		return err
	}
	var oldName, role string
	if err := tx.QueryRow(ctx, `SELECT name, role FROM moderators WHERE id=$1 FOR UPDATE`, id).Scan(&oldName, &role); err != nil {
		return err
	}
	if name == oldName {
		return nil
	}
	if _, err := tx.Exec(ctx, `UPDATE moderators SET name=$2, updated_at=now() WHERE id=$1`, id, name); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `INSERT INTO staff_account_audit(actor_id,target_id,action,new_role) VALUES ($1,$2,'edit',$3)`, actor, id, role); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func normalizeStaffIdentity(name, email *string) bool {
	if name != nil {
		*name = strings.TrimSpace(*name)
		if *name == "" || strings.ContainsFunc(*name, unicode.IsControl) || utf8.RuneCountInString(*name) > 120 {
			return false
		}
	}
	if email != nil {
		*email = strings.ToLower(strings.TrimSpace(*email))
		return validStaffLoginAddress(*email)
	}
	return true
}

func validStaffLoginAddress(email string) bool {
	parsed, err := mail.ParseAddress(email)
	return len(email) <= 254 && err == nil && parsed.Address == email &&
		binding.Validator.ValidateStruct(&models.AdminRequestLoginRequest{Email: email}) == nil
}

// The actor has already been authenticated and locked as an active admin.
// Require that *they*, not an arbitrary provisioned row, can remain in charge.
func staffRequireAdminHandoff(ctx context.Context, tx pgx.Tx, actor, target string) error {
	if actor == target {
		return errStaffAdminHandoff
	}
	var email string
	if err := tx.QueryRow(ctx, `SELECT COALESCE(email::text,'') FROM moderators WHERE id=$1`, actor).Scan(&email); err != nil {
		return err
	}
	if !validStaffLoginAddress(email) {
		return errStaffAdminHandoff
	}
	return nil
}

func (s staffDB) Delete(ctx context.Context, actor string, version int, id string) error {
	tx, err := s.beginWrite(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx) //nolint:errcheck // Best-effort rollback after commit or failure.
	if err := staffLockAndAuthorize(ctx, tx, actor, version); err != nil {
		return err
	}
	var oldRole string
	if err := tx.QueryRow(ctx, `SELECT role FROM moderators WHERE id=$1 FOR UPDATE`, id).Scan(&oldRole); err != nil {
		return err
	}
	if id == actor {
		return errStaffSelfDelete
	}
	if oldRole == staffAdminRole {
		if err := staffRequireAdminHandoff(ctx, tx, actor, id); err != nil {
			return err
		}
	}
	tag, err := tx.Exec(ctx, `DELETE FROM moderators WHERE id=$1`, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() != 1 {
		return pgx.ErrNoRows
	}
	// Audit retains opaque actor/target IDs even after the account is gone.
	if _, err := tx.Exec(ctx, `INSERT INTO staff_account_audit(actor_id,target_id,action,new_role) VALUES ($1,$2,'delete','deleted')`, actor, id); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

type staffUpdateInput struct {
	Role   *string
	Active *bool
	Name   *string
	Email  *string
}

func readStaffUpdate(r io.Reader) (staffUpdateInput, bool) {
	var input staffUpdateInput
	fields := map[string]any{"role": &input.Role, "active": &input.Active, "name": &input.Name, "email": &input.Email}
	if !decodeStaffUpdate(r, fields) {
		return input, false
	}
	if input.Email != nil {
		// Recognize legacy payloads solely to return a consistent error. Never
		// look up either the supplied address or the target for these requests.
		return input, true
	}
	if input.Name != nil {
		return input, input.Role == nil && input.Active == nil && normalizeStaffIdentity(input.Name, nil)
	}
	return input, input.Role != nil && input.Active != nil && (*input.Role == staffAdminRole || *input.Role == "moderator")
}

func decodeStaffUpdate(r io.Reader, fields map[string]any) bool {
	dec := json.NewDecoder(r)
	if start, err := dec.Token(); err != nil || start != json.Delim('{') {
		return false
	}
	// Accept each exact field once; null is not an instruction to change a field.
	for dec.More() {
		key, err := dec.Token()
		field, ok := key.(string)
		dest := fields[field]
		if err != nil || !ok || dest == nil {
			return false
		}
		delete(fields, field)
		var raw json.RawMessage
		if err := dec.Decode(&raw); err != nil || string(raw) == "null" || json.Unmarshal(raw, dest) != nil {
			return false
		}
	}
	if end, err := dec.Token(); err != nil || end != json.Delim('}') {
		return false
	}
	return errors.Is(dec.Decode(new(json.RawMessage)), io.EOF)
}

func staffPathID(raw string) (string, bool) {
	id, err := uuid.Parse(raw)
	canonical := id.String()
	return canonical, err == nil && strings.EqualFold(raw, canonical)
}

func RegisterStaffRoutes(r *gin.Engine, pool *pgxpool.Pool, tm *jwt.TokenManager, checker middleware.AdminSessionChecker, domain string, secure bool) {
	registerStaffRoutes(r, staffDB{pool}, tm, checker, domain, secure)
}

const (
	staffAdminRole         = "admin"
	telegramHTTPSScheme    = "https"
	vacancyPublishedStatus = "published"
)

//nolint:gocyclo // Route validation is kept together to preserve its existing flow.
func registerStaffRoutes(r *gin.Engine, store staffStore, tm *jwt.TokenManager, checker middleware.AdminSessionChecker, domain string, secure bool) {
	if tm == nil {
		return
	}
	g := r.Group("/api/v1/admin/staff")
	g.Use(func(c *gin.Context) { c.Header("Cache-Control", "no-store") }, middleware.AdminSessionMiddleware(tm, checker, domain, secure), researchAdminOnly)
	g.GET("", func(c *gin.Context) {
		session, err := middleware.GetAdminSession(c)
		if err != nil {
			c.JSON(401, gin.H{"error": "Unauthorized"})
			return
		}
		items, err := store.List(c.Request.Context(), session.ModeratorID, session.SessionVersion)
		if errors.Is(err, errStaffForbidden) {
			c.JSON(403, gin.H{"error": "Forbidden"})
			return
		}
		if err != nil {
			c.JSON(500, gin.H{"error": "Unable to load accounts"})
			return
		}
		c.JSON(200, gin.H{"accounts": items})
	})
	g.POST("", middleware.BodySizeLimitMiddleware(4096), func(c *gin.Context) {
		var a staffAccount
		if err := c.ShouldBindJSON(&a); err != nil {
			c.JSON(400, gin.H{"error": "Invalid account"})
			return
		}
		if a.ID != "" || !normalizeStaffIdentity(&a.Name, &a.Email) || (a.Role != staffAdminRole && a.Role != "moderator") {
			c.JSON(400, gin.H{"error": "Invalid account"})
			return
		}
		session, err := middleware.GetAdminSession(c)
		if err != nil {
			c.JSON(401, gin.H{"error": "Unauthorized"})
			return
		}
		if err = store.Create(c.Request.Context(), session.ModeratorID, session.SessionVersion, a); err != nil {
			if errors.Is(err, errStaffForbidden) {
				c.JSON(403, gin.H{"error": "Forbidden"})
				return
			}
			var pgErr *pgconn.PgError
			if errors.As(err, &pgErr) && pgErr.Code == "23505" {
				c.JSON(409, gin.H{"error": "Account already exists"})
				return
			}
			c.JSON(500, gin.H{"error": "Unable to create account"})
			return
		}
		c.JSON(201, gin.H{"ok": true})
	})
	g.PUT("/:id", middleware.BodySizeLimitMiddleware(4096), func(c *gin.Context) {
		id, valid := staffPathID(c.Param("id"))
		if !valid {
			c.JSON(400, gin.H{"error": "Invalid account"})
			return
		}
		input, valid := readStaffUpdate(c.Request.Body)
		if !valid {
			c.JSON(400, gin.H{"error": "Invalid account"})
			return
		}
		session, err := middleware.GetAdminSession(c)
		if err != nil {
			c.JSON(401, gin.H{"error": "Unauthorized"})
			return
		}
		if input.Email != nil {
			c.JSON(409, gin.H{"error": "Staff sign-in email cannot be changed here", "code": "email_change_disabled"})
			return
		}
		if input.Role != nil {
			err = store.Update(c.Request.Context(), session.ModeratorID, session.SessionVersion, id, *input.Role, *input.Active)
		} else {
			err = store.Rename(c.Request.Context(), session.ModeratorID, session.SessionVersion, id, *input.Name)
		}
		switch {
		case errors.Is(err, errStaffForbidden):
			c.JSON(403, gin.H{"error": "Forbidden"})
		case errors.Is(err, errStaffAdminHandoff):
			respondStaffAdminHandoff(c)
		case errors.Is(err, pgx.ErrNoRows):
			c.JSON(404, gin.H{"error": "Account not found"})
		case err != nil:
			c.JSON(500, gin.H{"error": "Unable to update account"})
		default:
			c.JSON(200, gin.H{"ok": true})
		}
	})
	g.DELETE("/:id", func(c *gin.Context) {
		id, valid := staffPathID(c.Param("id"))
		if !valid {
			c.JSON(400, gin.H{"error": "Invalid account"})
			return
		}
		session, err := middleware.GetAdminSession(c)
		if err != nil {
			c.JSON(401, gin.H{"error": "Unauthorized"})
			return
		}
		err = store.Delete(c.Request.Context(), session.ModeratorID, session.SessionVersion, id)
		var pgErr *pgconn.PgError
		switch {
		case errors.Is(err, errStaffForbidden):
			c.JSON(403, gin.H{"error": "Forbidden"})
		case errors.Is(err, errStaffSelfDelete):
			c.JSON(409, gin.H{"error": "Cannot delete your own account", "code": "self_delete"})
		case errors.Is(err, errStaffAdminHandoff):
			respondStaffAdminHandoff(c)
		case errors.Is(err, pgx.ErrNoRows):
			c.JSON(404, gin.H{"error": "Account not found"})
		case errors.As(err, &pgErr) && pgErr.Code == "23503":
			c.JSON(409, gin.H{"error": "Account is referenced by other records", "code": "account_in_use"})
		case err != nil:
			c.JSON(500, gin.H{"error": "Unable to delete account"})
		default:
			c.JSON(200, gin.H{"ok": true})
		}
	})
}

func respondStaffAdminHandoff(c *gin.Context) {
	c.JSON(409, gin.H{"error": "Ask another administrator to sign in and make this change", "code": "admin_handoff_required"})
}
