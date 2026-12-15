package handlers

import (
	"context"
	"crypto/subtle"
	"errors"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/openmentor-io/openmentor/api/internal/models"
)

var (
	errStaffEmailConflict = errors.New("staff email unavailable")
	errStaffEmailRate     = errors.New("staff email rate limited")
	errStaffEmailCode     = errors.New("staff email code not usable")
	errStaffFreshLogin    = errors.New("recent mailbox login required")
)

func recentStaffMailbox(session *models.AdminSession) bool {
	now := time.Now()
	issued := time.Unix(session.IssuedAt, 0)
	return session.MailboxVerified && session.SessionVersion > 0 &&
		issued.After(now.Add(-15*time.Minute)) && issued.Before(now.Add(30*time.Second)) &&
		time.Unix(session.ExpiresAt, 0).After(now)
}

type staffMailboxState struct {
	role, email string
	version     int
}

func lockStaffMailbox(ctx context.Context, tx pgx.Tx, id string) (staffMailboxState, error) {
	var s staffMailboxState
	err := tx.QueryRow(ctx, `SELECT role, COALESCE(email::text,''), session_version FROM moderators WHERE id=$1 FOR UPDATE`, id).Scan(&s.role, &s.email, &s.version)
	return s, err
}

func lockCurrentStaffSession(ctx context.Context, tx pgx.Tx, session *models.AdminSession) (staffMailboxState, error) {
	staff, err := lockStaffMailbox(ctx, tx, session.ModeratorID)
	if errors.Is(err, pgx.ErrNoRows) {
		return staff, errStaffForbidden
	}
	if err != nil {
		return staff, err
	}
	if !recentStaffMailbox(session) {
		return staff, errStaffFreshLogin
	}
	if staff.version != session.SessionVersion || staff.role != string(session.Role) || staff.email != session.Email || !session.Role.IsValid() {
		return staff, errStaffForbidden
	}
	return staff, nil
}

func (s staffDB) beginEmailChange(ctx context.Context, session *models.AdminSession, target, address, challenge string, hash []byte) error {
	tx, err := s.beginWrite(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx) //nolint:errcheck
	actor := session.ModeratorID
	if err := staffLock(ctx, tx); err != nil {
		return err
	}
	if actor == target {
		return errStaffAdminHandoff
	}
	issuer, err := lockCurrentStaffSession(ctx, tx, session)
	if err != nil {
		return err
	}
	if !issuer.isApprovingAdmin() {
		return errStaffForbidden
	}
	staff, err := lockStaffMailbox(ctx, tx, target)
	if err != nil {
		return err
	}
	if !models.ModeratorRole(staff.role).IsValid() || !validStaffLoginAddress(staff.email) || strings.EqualFold(staff.email, address) {
		return errStaffEmailConflict
	}
	if err := checkStaffAddressAvailable(ctx, tx, address); err != nil {
		return err
	}
	if err := checkStaffEmailRate(ctx, tx, actor, target, address); err != nil {
		return err
	}
	if err := saveEmailChange(ctx, tx, session, target, address, challenge, staff.version, hash); err != nil {
		return err
	}
	if err := staffEmailAudit(ctx, tx, actor, target, "email_change_requested", staff.role); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (s staffMailboxState) isApprovingAdmin() bool {
	return s.role == staffAdminRole && validStaffLoginAddress(s.email)
}

func saveEmailChange(ctx context.Context, tx pgx.Tx, session *models.AdminSession, target, address, challenge string, targetVersion int, hash []byte) error {
	if _, err := tx.Exec(ctx, `DELETE FROM staff_email_change WHERE expires_at <= clock_timestamp()`); err != nil {
		return err
	}
	_, err := tx.Exec(ctx, `INSERT INTO staff_email_change (target_id, actor_id, challenge_id, target_version, actor_version, new_email, code_hash, expires_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,LEAST(clock_timestamp()+interval '15 minutes',$8)) ON CONFLICT (target_id) DO UPDATE SET
		actor_id=EXCLUDED.actor_id, challenge_id=EXCLUDED.challenge_id, target_version=EXCLUDED.target_version,
		actor_version=EXCLUDED.actor_version, new_email=EXCLUDED.new_email, code_hash=EXCLUDED.code_hash,
		created_at=EXCLUDED.created_at, expires_at=EXCLUDED.expires_at, state='queued', bad_attempts=0`,
		target, session.ModeratorID, challenge, targetVersion, session.SessionVersion, address, hash, time.Unix(session.ExpiresAt, 0))
	return err
}

func staffEmailAudit(ctx context.Context, tx pgx.Tx, actor, target, action, role string) error {
	_, err := tx.Exec(ctx, `INSERT INTO staff_account_audit (actor_id,target_id,action,new_role) VALUES ($1,$2,$3,$4)`, actor, target, action, role)
	return err
}

func checkStaffEmailRate(ctx context.Context, tx pgx.Tx, actor, target, address string) error {
	var limited bool
	err := tx.QueryRow(ctx, `SELECT EXISTS (
		SELECT 1 FROM staff_email_change WHERE created_at > clock_timestamp() - interval '1 minute'
		AND (target_id=$2 OR new_email=$3)
	) OR (
		SELECT count(*) FILTER (WHERE actor_id=$1) >= 5 OR count(*) FILTER (WHERE target_id=$2) >= 3
		FROM staff_account_audit WHERE action='email_change_requested' AND created_at > clock_timestamp() - interval '1 hour'
		AND (actor_id=$1 OR target_id=$2)
	)`, actor, target, address).Scan(&limited)
	if err == nil && limited {
		return errStaffEmailRate
	}
	return err
}

func checkStaffAddressAvailable(ctx context.Context, tx pgx.Tx, address string) error {
	var taken bool
	err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM moderators WHERE email=$1)`, address).Scan(&taken)
	if err == nil && taken {
		return errStaffEmailConflict
	}
	return err
}

func (s staffDB) finishEmailDelivery(ctx context.Context, challenge string, delivered bool) (bool, error) {
	if !delivered {
		_, err := s.pool.Exec(ctx, `UPDATE staff_email_change SET state='failed' WHERE challenge_id=$1 AND state IN ('queued','sending')`, challenge)
		return false, err
	}
	tag, err := s.pool.Exec(ctx, `UPDATE staff_email_change SET state='delivered' WHERE challenge_id=$1 AND state='sending' AND expires_at > clock_timestamp()`, challenge)
	return tag.RowsAffected() == 1, err
}

func (s staffDB) confirmEmailChange(ctx context.Context, session *models.AdminSession, hash []byte) error {
	tx, err := s.beginWrite(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx) //nolint:errcheck
	if err := staffLock(ctx, tx); err != nil {
		return err
	}
	target := session.ModeratorID
	staff, err := lockCurrentStaffSession(ctx, tx, session)
	if err != nil {
		return err
	}
	approval, err := readStaffEmailApproval(ctx, tx, target, staff.version)
	if err != nil {
		return err
	}
	if subtle.ConstantTimeCompare(hash, approval.codeHash) != 1 {
		return recordBadStaffEmailCode(ctx, tx, target)
	}
	if err := approval.recheck(ctx, tx); err != nil {
		return err
	}
	if !recentStaffMailbox(session) {
		return errStaffFreshLogin
	}
	if err := consumeStaffEmailChange(ctx, tx, target, approval.address); err != nil {
		return err
	}
	if err := staffEmailAudit(ctx, tx, approval.actor, target, "email_change_confirmed", staff.role); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

type staffEmailApproval struct {
	actor, address string
	actorVersion   int
	codeHash       []byte
}

func readStaffEmailApproval(ctx context.Context, tx pgx.Tx, target string, version int) (staffEmailApproval, error) {
	var a staffEmailApproval
	err := tx.QueryRow(ctx, `SELECT actor_id, actor_version, new_email::text, code_hash FROM staff_email_change
		WHERE target_id=$1 AND target_version=$2 AND state='delivered' AND expires_at > clock_timestamp() AND bad_attempts < 5 FOR UPDATE`, target, version).
		Scan(&a.actor, &a.actorVersion, &a.address, &a.codeHash)
	if errors.Is(err, pgx.ErrNoRows) {
		return a, errStaffEmailCode
	}
	return a, err
}

func recordBadStaffEmailCode(ctx context.Context, tx pgx.Tx, target string) error {
	if _, err := tx.Exec(ctx, `UPDATE staff_email_change SET bad_attempts=bad_attempts+1 WHERE target_id=$1`, target); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return err
	}
	return errStaffEmailCode
}

func (a staffEmailApproval) recheck(ctx context.Context, tx pgx.Tx) error {
	issuer, err := lockStaffMailbox(ctx, tx, a.actor)
	if errors.Is(err, pgx.ErrNoRows) {
		return errStaffEmailCode
	}
	if err != nil {
		return err
	}
	if issuer.version != a.actorVersion || !issuer.isApprovingAdmin() {
		return errStaffEmailCode
	}
	return checkStaffAddressAvailable(ctx, tx, a.address)
}

func consumeStaffEmailChange(ctx context.Context, tx pgx.Tx, target, address string) error {
	tag, err := tx.Exec(ctx, `DELETE FROM staff_email_change WHERE target_id=$1 AND expires_at > clock_timestamp()`, target)
	if err != nil {
		return err
	}
	if tag.RowsAffected() != 1 {
		return errStaffEmailCode
	}
	tag, err = tx.Exec(ctx, `UPDATE moderators SET email=$2, session_version=session_version+1, login_token=NULL,
		login_token_expires_at=NULL, updated_at=now() WHERE id=$1`, target, address)
	if err != nil {
		return err
	}
	if tag.RowsAffected() != 1 {
		return errStaffEmailCode
	}
	return nil
}
