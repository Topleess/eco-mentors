package handlers

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

type telegramPeer struct {
	ID   int64
	Type string
}
type telegramPrivateMessage struct {
	Chat      telegramPeer
	From      telegramPeer
	Text      string
	MessageID int64 `json:"message_id"`
	ReplyTo   *struct {
		MessageID int64 `json:"message_id"`
	} `json:"reply_to_message"`
}
type telegramVacancyCallback struct {
	ID      string
	From    telegramPeer
	Message telegramPrivateMessage
	Data    string
}
type telegramDraftReview struct {
	id, slug, raw string
	version       int
}

const (
	telegramPrivateChat   = "private"
	telegramStartCommand  = "/start"
	telegramCancelCommand = "/cancel"
)

func validTelegramReviewSite(site string) bool {
	u, err := url.Parse(site)
	if err != nil || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return false
	}
	local := u.Hostname() == "localhost" || u.Hostname() == "127.0.0.1"
	return u.Scheme == telegramHTTPSScheme || (local && u.Scheme == telegramHTTPScheme)
}

func (p *TelegramPoller) EnableDraftReview(targets, site string) error {
	if targets == "" {
		return nil
	}
	if !validTelegramReviewSite(site) {
		return errors.New("invalid vacancy review site")
	}
	ids := map[int64]bool{}
	for _, s := range strings.Split(targets, ",") {
		id, e := strconv.ParseInt(strings.TrimSpace(s), 10, 64)
		if e != nil || id <= 0 {
			return errors.New("invalid Telegram reviewer ID")
		}
		ids[id] = true
	}
	if len(ids) > 10 {
		return errors.New("too many Telegram reviewers")
	}
	p.reviewers = ids
	p.reviewSite = strings.TrimRight(site, "/")
	return nil
}

func (p *TelegramPoller) telegramCall(ctx context.Context, method string, payload any) error {
	return p.telegramCallResult(ctx, method, payload, nil)
}

func (p *TelegramPoller) telegramCallResult(ctx context.Context, method string, payload, result any) error {
	b, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	base := p.BaseURL
	if base == "" {
		base = "https://api.telegram.org"
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	r, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(base, "/")+"/bot"+p.Token+"/"+method, bytes.NewReader(b))
	if err != nil {
		return errors.New("invalid Telegram endpoint")
	}
	r.Header.Set("Content-Type", "application/json")
	c := p.Client
	if c == nil {
		c = &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	}
	reply, err := c.Do(r)
	if err != nil {
		return errors.New("telegram review request failed")
	}
	defer reply.Body.Close()
	var v struct {
		OK     bool
		Result json.RawMessage
	}
	if reply.StatusCode != 200 || json.NewDecoder(io.LimitReader(reply.Body, 1<<20)).Decode(&v) != nil || !v.OK {
		return errors.New("telegram review request rejected")
	}
	if result != nil && json.Unmarshal(v.Result, result) != nil {
		return errors.New("unexpected Telegram result")
	}
	return nil
}

type telegramReviewButton struct {
	Text string `json:"text"`
	Data string `json:"callback_data"`
}

func (p *TelegramPoller) sendDraftReview(ctx context.Context, user int64, d telegramDraftReview) error {
	raw := []rune(d.raw)
	suffix := ""
	if len(raw) > 1000 {
		raw = raw[:1000]
		suffix = "…"
	}
	text := "Вакансия в черновиках\n\n" + string(raw) + suffix
	key := d.id + ":" + strconv.Itoa(d.version)
	return p.telegramCall(ctx, "sendMessage", map[string]any{"chat_id": user, "text": text, "reply_markup": map[string]any{"inline_keyboard": [][]telegramReviewButton{{{"Редактировать", "ve:" + key}, {"Опубликовать", "vp:" + key}}}}})
}

func (p *TelegramPoller) notifyDraft(ctx context.Context, id string) {
	if len(p.reviewers) == 0 {
		return
	}
	var d telegramDraftReview
	if err := p.Pool.QueryRow(ctx, `SELECT v.id,v.slug,v.version,s.raw_text FROM vacancies v JOIN telegram_vacancy_sources s ON s.vacancy_id=v.id WHERE v.id=$1 AND s.channel_id=$2 AND v.status='draft'`, id, p.ChannelID).Scan(&d.id, &d.slug, &d.version, &d.raw); err != nil {
		if p.OnReviewError != nil {
			p.OnReviewError()
		}
		return
	}
	for target := range p.reviewers {
		if err := p.sendDraftReview(ctx, target, d); err != nil && p.OnReviewError != nil {
			p.OnReviewError()
		}
	}
}

func (p *TelegramPoller) isReviewer(from int64, chat telegramPeer) bool {
	return chat.Type == telegramPrivateChat && from == chat.ID && p.reviewers[from]
}
func (p *TelegramPoller) reviewMessage(ctx context.Context, m *telegramPrivateMessage) error {
	if !p.isReviewer(m.From.ID, m.Chat) {
		return nil
	}
	cmd, _, _ := strings.Cut(strings.TrimSpace(m.Text), " ")
	cmd, _, _ = strings.Cut(cmd, "@")
	if cmd != "/drafts" && cmd != telegramStartCommand {
		return nil
	}
	rows, err := p.Pool.Query(ctx, `SELECT v.id,v.slug,v.version,s.raw_text FROM vacancies v JOIN telegram_vacancy_sources s ON s.vacancy_id=v.id WHERE s.channel_id=$1 AND v.status='draft' ORDER BY v.created_at DESC LIMIT 5`, p.ChannelID)
	if err != nil {
		return err
	}
	defer rows.Close()
	var drafts []telegramDraftReview
	for rows.Next() {
		var d telegramDraftReview
		if err := rows.Scan(&d.id, &d.slug, &d.version, &d.raw); err != nil {
			return err
		}
		drafts = append(drafts, d)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	rows.Close()
	if len(drafts) == 0 {
		return p.telegramCall(ctx, "sendMessage", map[string]any{"chat_id": m.Chat.ID, "text": "Нет черновиков из тестового канала. Команда /drafts показывает последние черновики."})
	}
	for _, d := range drafts {
		if err := p.sendDraftReview(ctx, m.Chat.ID, d); err != nil {
			return err
		}
	}
	return nil
}

//nolint:gocyclo // Validate and dispatch callbacks together before any database write.
func (p *TelegramPoller) reviewCallback(ctx context.Context, cb *telegramVacancyCallback) error {
	answer := func(s string) error {
		return p.telegramCall(ctx, "answerCallbackQuery", map[string]any{"callback_query_id": cb.ID, "text": s, "show_alert": s != ""})
	}
	ack := func() {
		if err := answer(""); err != nil && p.OnReviewError != nil {
			p.OnReviewError()
		}
	}
	action, rest, ok := strings.Cut(cb.Data, ":")
	id, ver, cut := strings.Cut(rest, ":")
	parsed, e := uuid.Parse(id)
	version, ve := strconv.Atoi(ver)
	field, fieldErr := strconv.Atoi(strings.TrimPrefix(action, "vf"))
	isField := strings.HasPrefix(action, "vf") && fieldErr == nil && field >= 0 && field < len(vacancyTextFields)
	if cb.ID == "" || !ok || (action != "ve" && action != "vp" && action != "vw" && action != "vs" && !isField) {
		return nil
	}
	if !p.isReviewer(cb.From.ID, cb.Message.Chat) || !cut || e != nil || parsed.String() != id || ve != nil || version < 1 {
		return answer("Нет доступа.")
	}
	if action == "ve" {
		ack()
		return p.draftEditorCard(ctx, cb.From.ID, cb.Message.MessageID, id, "Выберите поле для правки")
	}
	if action == "vw" {
		ack()
		return p.telegramCall(ctx, "sendMessage", map[string]any{"chat_id": cb.From.ID, "text": "Открыть веб-редактор:\n" + p.reviewSite + "/admin/vacancies/" + id + "\nПосле сохранения снова нажмите «Редактировать» у черновика: бот откроет свежую версию."})
	}
	if action == "vs" {
		ack()
		return p.sendVacancySource(ctx, cb.From.ID, id)
	}
	if isField {
		ack()
		return p.vacancyFieldPrompt(ctx, cb, id, version, field)
	}
	slug, msg, err := p.publishReviewedDraft(ctx, id, version)
	if err != nil {
		return answer("Не удалось опубликовать. Вакансия не подтверждена; проверьте админку.")
	}
	if slug == "" {
		ack()
		return p.draftEditorCard(ctx, cb.From.ID, cb.Message.MessageID, id, msg)
	}
	if err := answer("Вакансия опубликована на сайте."); err != nil {
		return err
	}
	return p.vacancyScreen(ctx, cb.From.ID, cb.Message.MessageID, "Вакансия опубликована на сайте:\n"+p.reviewSite+"/vacancies/"+slug, [][]telegramReviewButton{{{"К черновикам", "nav:drafts"}}})
}

func missingTelegramPublicationFields(v vacancyWrite) []string {
	var missing []string
	for _, field := range []struct{ label, value string }{
		{"название", v.Title}, {"компания", v.Company}, {"город", v.CityID}, {"отрасль", v.IndustryID},
		{"формат работы", v.WorkFormat}, {"занятость", v.Employment}, {"опыт", v.Experience}, {"описание", v.Description},
	} {
		if strings.TrimSpace(field.value) == "" {
			missing = append(missing, field.label)
		}
	}
	return missing
}

func (p *TelegramPoller) publishReviewedDraft(ctx context.Context, id string, version int) (string, string, error) {
	tx, err := p.Pool.Begin(ctx)
	if err != nil {
		return "", "", err
	}
	defer func() { _ = tx.Rollback(ctx) }() //nolint:errcheck // Committed transactions are already closed.
	var raw []byte
	var v vacancyWrite
	var status string
	err = tx.QueryRow(ctx, `SELECT v.slug,COALESCE(v.industry_id,''),COALESCE(v.city_id,''),v.status,v.version,v.payload FROM vacancies v JOIN telegram_vacancy_sources s ON s.vacancy_id=v.id WHERE v.id=$1 AND s.channel_id=$2 FOR UPDATE OF v`, id, p.ChannelID).Scan(&v.Slug, &v.IndustryID, &v.CityID, &status, &v.Version, &raw)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", "Черновик не найден.", nil
	}
	if err != nil {
		return "", "", err
	}
	if status != "draft" {
		return "", "Вакансия уже не в черновиках.", nil
	}
	if v.Version != version {
		return "", "Черновик изменился. Откройте /drafts и подтвердите новую версию.", nil
	}
	var body vacancyWrite
	if err := json.Unmarshal(raw, &body); err != nil {
		return "", "", err
	}
	body.Slug = v.Slug
	body.IndustryID = v.IndustryID
	body.CityID = v.CityID
	body.Version = v.Version
	body.Status = vacancyPublishedStatus
	if body.Provenance == "" {
		body.Provenance = vacancyManualProvenance
	}
	cleanTelegramVacancyCopy(&body)
	if missing := missingTelegramPublicationFields(body); len(missing) > 0 {
		return "", "Заполните: " + strings.Join(missing, ", ") + ". Сохраните черновик и отправьте /drafts.", nil
	}
	if !validVacancyFields(body, true) || !validVacancySourceURL(strings.TrimSpace(body.SourceURL)) {
		return "", "В черновике есть некорректные данные. Проверьте поля в редакторе и отправьте /drafts.", nil
	}
	cleaned, err := json.Marshal(map[string]any{"status": body.Status, "title": body.Title, "company": body.Company, "description": body.Description, "responsibilities": body.Responsibilities, "requirements": body.Requirements, "conditions": body.Conditions})
	if err != nil {
		return "", "", err
	}
	tag, err := tx.Exec(ctx, `UPDATE vacancies SET status='published',payload=(payload - 'reviewRequired') || $3::jsonb,version=version+1,updated_at=clock_timestamp() WHERE id=$1 AND version=$2 AND status='draft'`, id, version, cleaned)
	if err != nil {
		return "", "", err
	}
	if tag.RowsAffected() != 1 {
		return "", "", fmt.Errorf("vacancy review transition did not apply")
	}
	if err := tx.Commit(ctx); err != nil {
		return "", "", err
	}
	return v.Slug, "", nil
}
