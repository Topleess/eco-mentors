package handlers

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/openmentor-io/openmentor/api/test/dbtest"
)

func TestTelegramVacancyInlineEdit(t *testing.T) {
	db := dbtest.Pool(t)
	ctx := t.Context()
	var id string
	if err := db.QueryRow(ctx, `INSERT INTO vacancies(slug,status,payload) VALUES ('telegram-'||gen_random_uuid(),'draft','{"title":"A & B","description":"Old <text>","responsibilities":["First","Second"]}') RETURNING id`).Scan(&id); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = db.Exec(context.Background(), `DELETE FROM vacancies WHERE id=$1`, id) })
	if _, err := db.Exec(ctx, `INSERT INTO telegram_vacancy_sources(channel_id,message_id,vacancy_id,raw_text,photo_ids,source_url) VALUES (-1008183,$1,$2,'A < B','[]','')`, time.Now().UnixNano(), id); err != nil {
		t.Fatal(err)
	}
	var copyText, editText string
	var messageID float64
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var x map[string]any
		if err := json.NewDecoder(r.Body).Decode(&x); err != nil {
			t.Error(err)
		}
		if x["parse_mode"] == "HTML" {
			copyText, _ = x["text"].(string)
		}
		if strings.HasSuffix(r.URL.Path, "/editMessageText") {
			editText, _ = x["text"].(string)
			messageID, _ = x["message_id"].(float64)
		}
		_, _ = w.Write([]byte(`{"ok":true,"result":{"message_id":88}}`))
	}))
	defer api.Close()
	p := TelegramPoller{Pool: db, ChannelID: -1008183, BaseURL: api.URL, Client: api.Client(), reviewers: map[int64]bool{42: true}}
	c := telegramVacancyCallback{ID: "fixture", From: telegramPeer{42, ""}, Message: telegramPrivateMessage{Chat: telegramPeer{42, "private"}, MessageID: 17}, Data: callbackKey("vs", id, 1)}
	if err := p.reviewCallback(ctx, &c); err != nil || !strings.Contains(copyText, "<pre>A &lt; B</pre>") {
		t.Fatalf("source %q %v", copyText, err)
	}
	c.Data = callbackKey("vf2", id, 1)
	if err := p.reviewCallback(ctx, &c); err != nil || !strings.Contains(copyText, "<pre>Old &lt;text&gt;</pre>") {
		t.Fatalf("copy %q %v", copyText, err)
	}
	var msg telegramPrivateMessage
	for _, x := range []string{`{"from":{"id":42},"chat":{"id":42,"type":"private"},"reply_to_message":{"message_id":89},"text":"Wrong"}`, `{"from":{"id":42},"chat":{"id":42,"type":"private"},"reply_to_message":{"message_id":88},"text":"New description"}`} {
		if err := json.Unmarshal([]byte(x), &msg); err != nil {
			t.Fatal(err)
		}
		handled, err := p.vacancyFieldReply(ctx, &msg)
		if err != nil || handled == strings.Contains(x, "Wrong") {
			t.Fatalf("reply %v %v", handled, err)
		}
	}
	var got string
	var rev int
	if err := db.QueryRow(ctx, `SELECT payload->>'description',version FROM vacancies WHERE id=$1`, id).Scan(&got, &rev); err != nil || got != "New description" || rev != 2 || messageID != 17 || !strings.Contains(editText, "Сохранено") {
		t.Fatalf("readback %q %d %q %v", got, rev, editText, err)
	}
	stale := vacancyEditPrompt{id: id, field: "description", version: 1}
	if applied, err := p.saveVacancyField(ctx, stale, "Stale"); err != nil || applied {
		t.Fatalf("stale write %v %v", applied, err)
	}
	c.Data = callbackKey("vf3", id, 2)
	if err := p.reviewCallback(ctx, &c); err != nil || !strings.Contains(copyText, "First\nSecond") {
		t.Fatalf("list %q %v", copyText, err)
	}
}
