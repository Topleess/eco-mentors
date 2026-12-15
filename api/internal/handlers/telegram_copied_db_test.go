package handlers

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/openmentor-io/openmentor/api/test/dbtest"
)

func TestTelegramStructuredCopyCreatesPrivateDraftOnce(t *testing.T) {
	pool := dbtest.Pool(t)
	var u telegramUpdate
	if err := json.Unmarshal([]byte(`{"channel_post":{"message_id":2174601,"chat":{"id":-1002174600},"text":"Эколог\nКомпания: Пример\n\nПомогать экологической команде.\n\nОбязанности:\n• Готовить отчёты\n\nТребования:\n• Знание нормативов\n\nУсловия:\n• Полная занятость\n\nИсточник: https://example.test/jobs/eco"}}`), &u); err != nil {
		t.Fatal(err)
	}
	if !u.recognized(-1002174600) {
		t.Fatal("structured copied post did not qualify for import")
	}
	m := u.ChannelPost.telegramImportMessage
	id, created, err := importTelegramMessage(t.Context(), pool, m)
	if err != nil || !created {
		t.Fatalf("import: created=%v err=%v", created, err)
	}
	t.Cleanup(func() { _, _ = pool.Exec(context.Background(), "DELETE FROM vacancies WHERE id=$1", id) })
	var status, title, company, description, task, requirement, employment, source string
	if err := pool.QueryRow(t.Context(), `SELECT v.status, v.payload->>'title', v.payload->>'company', v.payload->>'description',
		v.payload->'responsibilities'->>0, v.payload->'requirements'->>0, v.payload->>'employment', s.source_url
		FROM vacancies v JOIN telegram_vacancy_sources s ON s.vacancy_id = v.id WHERE v.id=$1`, id).
		Scan(&status, &title, &company, &description, &task, &requirement, &employment, &source); err != nil {
		t.Fatal(err)
	}
	if status != "draft" || title != "Эколог" || company != "Пример" || description != "Помогать экологической команде." || task != "• Готовить отчёты" || requirement != "• Знание нормативов" || employment != "fullTime" || source != "https://example.test/jobs/eco" {
		t.Fatal("copied post was not stored in the expected draft fields")
	}
	id2, created, err := importTelegramMessage(t.Context(), pool, m)
	if err != nil || created || id2 != id {
		t.Fatalf("repeat copy should resolve to the original draft: created=%v err=%v", created, err)
	}
}
