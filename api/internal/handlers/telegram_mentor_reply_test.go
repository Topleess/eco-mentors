package handlers

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/openmentor-io/openmentor/api/test/dbtest"
)

func TestTelegramMentorReviewReplyUpdatesOriginalCard(t *testing.T) {
	db := dbtest.Pool(t)
	ctx := t.Context()
	var staff, id, version string
	if err := db.QueryRow(ctx, `INSERT INTO moderators (name,role) VALUES ('Тестовый редактор','moderator') RETURNING id`).Scan(&staff); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = db.Exec(context.Background(), `DELETE FROM moderators WHERE id=$1`, staff) })
	slug := "tg-review-prompt-" + uuid.NewString()
	if err := db.QueryRow(ctx, `INSERT INTO mentors (slug,name,status,email) VALUES ($1,'Test','pending',$2) RETURNING id,updated_at::text`, slug, slug+"@example.test").Scan(&id, &version); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = db.Exec(context.Background(), `DELETE FROM mentors WHERE id=$1`, id) })
	var button string
	var edit map[string]any
	var force, mnu bool
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var b struct {
			Text   string
			Markup struct {
				Keys  [][]telegramReviewButton `json:"inline_keyboard"`
				Force bool                     `json:"force_reply"`
			} `json:"reply_markup"`
		}
		var raw json.RawMessage
		if err := json.NewDecoder(r.Body).Decode(&raw); err != nil {
			t.Error(err)
		}
		if err := json.Unmarshal(raw, &b); err != nil {
			t.Error(err)
		}
		switch {
		case strings.HasSuffix(r.URL.Path, "/editMessageText"):
			_ = json.Unmarshal(raw, &edit)
		case strings.HasPrefix(b.Text, "Анкета ментора на проверке"):
			button = b.Markup.Keys[1][0].Data
		case strings.HasPrefix(b.Text, "Напишите причину"):
			force = b.Markup.Force
		case len(b.Markup.Keys) > 0:
			mnu = true
		}
		_, _ = w.Write([]byte(`{"ok":true,"result":{"message_id":88}}`))
	}))
	defer s.Close()
	p := TelegramPoller{Pool: db, BaseURL: s.URL, Client: s.Client(), Token: "fixture", reviewers: map[int64]bool{42: true}}
	if err := p.EnableMentorReview("42="+staff, "http://localhost:3110", nil); err != nil {
		t.Fatal(err)
	}
	m := p.mentorReview
	p.NotifyMentorPending(ctx, id)
	var cb telegramVacancyCallback
	_ = json.Unmarshal([]byte(`{"id":"cb","from":{"id":42},"message":{"chat":{"id":42,"type":"private"},"message_id":17}}`), &cb)
	cb.Data = button
	if err := m.callback(ctx, &cb); err != nil {
		t.Fatal(err)
	}
	if !force {
		t.Fatal("reply prompt was not sent with ForceReply")
	}
	for _, input := range []string{`{"from":{"id":42},"chat":{"id":42,"type":"private"},"text":"Произвольное сообщение"}`, `{"from":{"id":42},"chat":{"id":42,"type":"private"},"text":"Чужой ответ","reply_to_message":{"message_id":89}}`, `{"from":{"id":42},"chat":{"id":42,"type":"private"},"text":"Добавьте примеры","reply_to_message":{"message_id":88}}`} {
		var msg telegramPrivateMessage
		_ = json.Unmarshal([]byte(input), &msg)
		if _, err := m.message(ctx, &msg); err != nil {
			t.Fatal(err)
		}
		var status string
		if err := db.QueryRow(ctx, `SELECT status FROM mentors WHERE id=$1`, id).Scan(&status); err != nil {
			t.Fatal(err)
		}
		if strings.Contains(input, "примеры") {
			if status != "draft" {
				t.Fatal(status)
			}
		} else if status != "pending" {
			t.Fatal("wrong reply changed status")
		}
	}
	if edit == nil || edit["message_id"] != float64(17) || !strings.Contains(edit["text"].(string), "Тестовый редактор") || !strings.Contains(edit["text"].(string), "Добавьте примеры") || !strings.Contains(edit["text"].(string), "МСК") {
		t.Fatalf("unexpected edit payload: %v", edit)
	}
	if _, err := m.message(ctx, &telegramPrivateMessage{From: telegramPeer{42, ""}, Chat: telegramPeer{42, "private"}, Text: "/menu"}); err != nil || !mnu {
		t.Fatalf("menu not sent: %v", err)
	}
}
