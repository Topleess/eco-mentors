package handlers

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/openmentor-io/openmentor/api/test/dbtest"
)

func TestTelegramDraftReviewFlow(t *testing.T) {
	pool := dbtest.Pool(t)
	ctx := t.Context()
	var calls []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var b map[string]any
		if err := json.NewDecoder(r.Body).Decode(&b); err != nil {
			t.Error(err)
		}
		if strings.HasSuffix(r.URL.Path, "sendMessage") && b["chat_id"] != float64(42) {
			t.Error("wrong destination")
		}
		calls = append(calls, r.URL.Path)
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	defer srv.Close()
	p := TelegramPoller{Pool: pool, Token: "test", ChannelID: -1008183, BaseURL: srv.URL, Client: srv.Client()}
	if err := p.EnableDraftReview("42", "http://localhost:3110"); err != nil {
		t.Fatal(err)
	}
	var u telegramUpdate
	if err := json.Unmarshal([]byte(`{"channel_post":{"message_id":213,"chat":{"id":-1008183},"text":"🌿 Эколог в Пример\n\n✅ Описание 👩🏽‍💻.\n\nКакие задачи ждут?\n▫️ Отчётность"}}`), &u); err != nil {
		t.Fatal(err)
	}
	u.ChannelPost.MessageID = time.Now().UnixNano()
	for i := 0; i < 2; i++ {
		if err := p.processRecognized(ctx, u); err != nil {
			t.Fatal(err)
		}
	}
	if len(calls) != 1 {
		t.Fatalf("notification count=%d", len(calls))
	}
	var id string
	var version int
	if err := pool.QueryRow(ctx, `SELECT v.id,v.version FROM vacancies v JOIN telegram_vacancy_sources s ON s.vacancy_id=v.id WHERE s.channel_id=-1008183 AND s.message_id=$1`, u.ChannelPost.MessageID).Scan(&id, &version); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if _, err := pool.Exec(context.Background(), `DELETE FROM vacancies WHERE id=$1`, id); err != nil {
			t.Error(err)
		}
	})
	var desc, task, original string
	if err := pool.QueryRow(ctx, `SELECT v.payload->>'description',v.payload->'responsibilities'->>0,s.raw_text FROM vacancies v JOIN telegram_vacancy_sources s ON s.vacancy_id=v.id WHERE v.id=$1`, id).Scan(&desc, &task, &original); err != nil || desc != "Описание." || task != "Отчётность" || !strings.Contains(original, "👩🏽‍💻") {
		t.Fatalf("website vs source: %q, %q, original kept=%t (%v)", desc, task, strings.Contains(original, "👩🏽‍💻"), err)
	}
	if slug, msg, err := p.publishReviewedDraft(ctx, id, version); err != nil || slug != "" || !strings.Contains(msg, "город, отрасль, формат работы, занятость, опыт") {
		t.Fatalf("expected exact missing fields, got %q (%v)", msg, err)
	}
	// The publication path must preserve version fencing and reject a non-private or non-allowlisted actor.
	if p.isReviewer(42, telegramPeer{42, "group"}) || p.isReviewer(41, telegramPeer{41, "private"}) || !p.isReviewer(42, telegramPeer{42, "private"}) {
		t.Fatal("wrong authorization")
	}
	_, err := pool.Exec(ctx, `INSERT INTO vacancy_cities(id,slug,name) VALUES ('review-test-city','review-test-city','Review test city') ON CONFLICT DO NOTHING; INSERT INTO vacancy_industries(id,slug,name) VALUES ('review-test-industry','review-test-industry','Review test industry') ON CONFLICT DO NOTHING`)
	if err != nil {
		t.Fatal(err)
	}
	_, err = pool.Exec(ctx, `UPDATE vacancies SET industry_id='review-test-industry',city_id='review-test-city',payload=payload || '{"workFormat":"remote","employment":"fullTime","experience":"none","description":"🌿 Описание."}'::jsonb,version=version+1 WHERE id=$1`, id)
	if err != nil {
		t.Fatal(err)
	}
	if slug, _, err := p.publishReviewedDraft(ctx, id, version); err != nil || slug != "" {
		t.Fatalf("stale button accepted: %v", err)
	}
	cb := telegramVacancyCallback{ID: "test", From: telegramPeer{42, ""}, Message: telegramPrivateMessage{Chat: telegramPeer{42, "private"}}, Data: "ve:" + id + ":" + strconv.Itoa(version+1)}
	if err := p.reviewCallback(ctx, &cb); err != nil {
		t.Fatal(err)
	}
	cb.Data = "vp:" + id + ":" + strconv.Itoa(version+1)
	cb.From.ID = 41
	if err := p.reviewCallback(ctx, &cb); err != nil {
		t.Fatal(err)
	}
	var before string
	if err := pool.QueryRow(ctx, `SELECT status FROM vacancies WHERE id=$1`, id).Scan(&before); err != nil || before != "draft" {
		t.Fatalf("readback after edit/unauthorized publish: %s %v", before, err)
	}
	cb.From.ID = 42
	if err := p.reviewCallback(ctx, &cb); err != nil {
		t.Fatal(err)
	}
	if len(calls) != 6 {
		t.Fatalf("telegram calls=%v", calls)
	}
	if slug, _, err := p.publishReviewedDraft(ctx, id, version+1); err != nil || slug != "" {
		t.Fatalf("repeat button accepted: %v", err)
	}
	var status string
	if err := pool.QueryRow(ctx, `SELECT status,payload->>'description' FROM vacancies WHERE id=$1`, id).Scan(&status, &desc); err != nil || status != "published" || desc != "Описание." {
		t.Fatalf("publication readback: %s %v", status, err)
	}
}
