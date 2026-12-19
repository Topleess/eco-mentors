package handlers

import (
	"context"
	"fmt"
	"testing"

	"github.com/openmentor-io/openmentor/api/internal/telegrammoderation"
	"github.com/openmentor-io/openmentor/api/test/dbtest"
)

func TestTelegramMentorModerationRejectsStaleAndAppliesOnce(t *testing.T) {
	db := dbtest.Pool(t)
	ctx := t.Context()
	var staff, id, version string
	if err := db.QueryRow(ctx, `INSERT INTO moderators (name,role) VALUES ('Telegram test','moderator') RETURNING id`).Scan(&staff); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = db.Exec(context.Background(), `DELETE FROM moderators WHERE id=$1`, staff) })
	count := 0
	p := TelegramPoller{Pool: db}
	if err := p.EnableMentorReview("42="+staff, "http://localhost:3110", func(context.Context, string, string, string, string) { count++ }); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ action, status string }{{"approve", "active"}, {"decline", "declined"}, {"return", "draft"}} {
		if err := db.QueryRow(ctx, `INSERT INTO mentors (slug,name,status,email) VALUES ($1,'Test','pending',$2) RETURNING id,updated_at::text`, "tg-review-"+tc.action, fmt.Sprintf("tg-%s@example.test", tc.action)).Scan(&id, &version); err != nil {
			t.Fatal(err)
		}
		mentorID := id
		t.Cleanup(func() { _, _ = db.Exec(context.Background(), `DELETE FROM mentors WHERE id=$1`, mentorID) })
		d := telegrammoderation.Decision{ModeratorID: staff, MentorID: id + "|" + version, Action: tc.action, Comment: "Добавьте детали"}
		stale := d
		stale.MentorID = id + "|2000-01-01T00:00:00Z"
		if err := p.mentorReview.Apply(ctx, stale); err == nil {
			t.Fatal("stale decision applied")
		}
		if err := p.mentorReview.Apply(ctx, d); err != nil {
			t.Fatal(err)
		}
		if err := p.mentorReview.Apply(ctx, d); err == nil {
			t.Fatal("duplicate decision applied")
		}
		var status, note string
		if err := db.QueryRow(ctx, `SELECT status,coalesce(moderation_note,'') FROM mentors WHERE id=$1`, id).Scan(&status, &note); err != nil || status != tc.status || (tc.action == "return" && note != d.Comment) {
			t.Fatalf("readback %s %q %v", status, note, err)
		}
	}
	if _, ok, err := p.mentorReview.Authorized(ctx, 99); ok || err != nil {
		t.Fatal("unexpected authorization")
	}
	if count != 3 {
		t.Fatalf("side effects=%d", count)
	}
}
