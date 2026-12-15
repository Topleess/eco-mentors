package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"html"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

func (p *TelegramPoller) draftMenu(ctx context.Context, chat, card int64) error {
	rows, err := p.Pool.Query(ctx, `SELECT v.id,v.version,coalesce(v.payload->>'title','') FROM vacancies v JOIN telegram_vacancy_sources s ON s.vacancy_id=v.id WHERE s.channel_id=$1 AND v.status='draft' ORDER BY v.created_at DESC LIMIT 10`, p.ChannelID)
	if err != nil {
		return err
	}
	defer rows.Close()
	keys := [][]telegramReviewButton{}
	for rows.Next() {
		var id, title string
		var version int
		if err := rows.Scan(&id, &version, &title); err != nil {
			return err
		}
		r := []rune(strings.TrimSpace(title))
		if len(r) > 45 {
			r = append(r[:44], '…')
		}
		if len(r) == 0 {
			r = []rune("Без названия")
		}
		keys = append(keys, []telegramReviewButton{{string(r), callbackKey("ve", id, version)}})
	}
	if err := rows.Err(); err != nil {
		return err
	}
	rows.Close()
	text := "Черновики вакансий"
	if len(keys) == 0 {
		text = "Нет черновиков вакансий."
	}
	keys = append(keys, []telegramReviewButton{{"В меню", "nav:home"}})
	return p.vacancyScreen(ctx, chat, card, text, keys)
}

type vacancyEditPrompt struct {
	id, field    string
	version      int
	card, prompt int64
	expires      time.Time
}
type vacancyTextField struct {
	key, label string
	limit      int
	list       bool
}

var vacancyTextFields = []vacancyTextField{{"title", "Название", 200, false}, {"company", "Компания", 200, false}, {"description", "Описание", 30000, false}, {"responsibilities", "Обязанности", 30000, true}, {"requirements", "Требования", 30000, true}, {"conditions", "Условия", 30000, true}}

func callbackKey(action, id string, version int) string {
	return action + ":" + id + ":" + strconv.Itoa(version)
}
func (p *TelegramPoller) draftEditorCard(ctx context.Context, chat, card int64, id string, heading string) error {
	var d telegramDraftReview
	var v vacancyWrite
	err := p.Pool.QueryRow(ctx, `SELECT v.version,coalesce(v.payload->>'title',''),coalesce(v.payload->>'company',''),coalesce(v.payload->>'description',''),coalesce(v.payload->>'workFormat',''),coalesce(v.payload->>'employment',''),coalesce(v.payload->>'experience',''),coalesce(v.industry_id,''),coalesce(v.city_id,'') FROM vacancies v JOIN telegram_vacancy_sources s ON s.vacancy_id=v.id WHERE v.id=$1 AND s.channel_id=$2 AND v.status='draft'`, id, p.ChannelID).Scan(&d.version, &v.Title, &v.Company, &v.Description, &v.WorkFormat, &v.Employment, &v.Experience, &v.IndustryID, &v.CityID)
	if errors.Is(err, pgx.ErrNoRows) {
		return p.vacancyScreen(ctx, chat, card, "Эта вакансия уже не в черновиках.", [][]telegramReviewButton{{{"К черновикам", "nav:drafts"}}})
	}
	if err != nil {
		return err
	}
	r := [][]telegramReviewButton{}
	for i, f := range vacancyTextFields {
		r = append(r, []telegramReviewButton{{f.label, callbackKey("vf"+strconv.Itoa(i), id, d.version)}})
	}
	text := heading + "\n\n" + v.Title + "\n" + v.Company
	if missing := missingTelegramPublicationFields(v); len(missing) > 0 {
		text += "\n\nНе заполнены: " + strings.Join(missing, ", ") + "."
	} else {
		r = append(r, []telegramReviewButton{{"Опубликовать на сайте", callbackKey("vp", id, d.version)}})
	}
	r = append(r, []telegramReviewButton{{"Исходный пост", callbackKey("vs", id, d.version)}}, []telegramReviewButton{{"Открыть веб-редактор", callbackKey("vw", id, d.version)}}, []telegramReviewButton{{"К черновикам", "nav:drafts"}})
	return p.vacancyScreen(ctx, chat, card, text, r)
}

func (p *TelegramPoller) vacancyScreen(ctx context.Context, chat, card int64, text string, keys [][]telegramReviewButton) error {
	data := map[string]any{"chat_id": chat, "text": text, "reply_markup": map[string]any{"inline_keyboard": keys}}
	if card > 0 {
		data["message_id"] = card
		if err := p.telegramCall(ctx, "editMessageText", data); err == nil {
			return nil
		}
		delete(data, "message_id")
	}
	return p.telegramCall(ctx, "sendMessage", data)
}

func (p *TelegramPoller) sendVacancySource(ctx context.Context, chat int64, id string) error {
	var source string
	err := p.Pool.QueryRow(ctx, `SELECT s.raw_text FROM telegram_vacancy_sources s JOIN vacancies v ON v.id=s.vacancy_id WHERE v.id=$1 AND s.channel_id=$2 AND v.status='draft'`, id, p.ChannelID).Scan(&source)
	if errors.Is(err, pgx.ErrNoRows) {
		return p.telegramCall(ctx, "sendMessage", map[string]any{"chat_id": chat, "text": "Черновик больше недоступен."})
	}
	if err != nil {
		return err
	}
	return p.vacancyCopyText(ctx, chat, "Исходный пост", source)
}

func (p *TelegramPoller) vacancyCopyText(ctx context.Context, chat int64, label, value string) error {
	r := []rune(value)
	for len(r) > 0 {
		n := min(len(r), 1500)
		text := "<b>" + html.EscapeString(label) + "</b>\n<pre>" + html.EscapeString(string(r[:n])) + "</pre>"
		if err := p.telegramCall(ctx, "sendMessage", map[string]any{"chat_id": chat, "text": text, "parse_mode": "HTML"}); err != nil {
			return err
		}
		r = r[n:]
	}
	return nil
}

func (p *TelegramPoller) vacancyFieldPrompt(ctx context.Context, cb *telegramVacancyCallback, id string, version, idx int) error {
	f := vacancyTextFields[idx]
	var value string
	err := p.Pool.QueryRow(ctx, `SELECT CASE WHEN jsonb_typeof(v.payload->$4)='array' THEN (SELECT string_agg(x,chr(10)) FROM jsonb_array_elements_text(v.payload->$4) x) ELSE v.payload->>$4 END FROM vacancies v JOIN telegram_vacancy_sources s ON s.vacancy_id=v.id WHERE v.id=$1 AND s.channel_id=$2 AND v.version=$3 AND v.status='draft'`, id, p.ChannelID, version, f.key).Scan(newNullableString(&value))
	if errors.Is(err, pgx.ErrNoRows) {
		return p.draftEditorCard(ctx, cb.From.ID, cb.Message.MessageID, id, "Черновик изменился. Выберите поле заново.")
	}
	if err != nil {
		return err
	}
	delete(p.vacancyEdits, cb.From.ID)
	if err := p.vacancyCopyText(ctx, cb.From.ID, "Текущее значение · "+f.label, value); err != nil {
		return err
	}
	text := "Напишите новое значение: «" + f.label + "». Ответьте на это сообщение. /cancel — отменить правку."
	if f.list {
		text += " Каждый пункт — с новой строки."
	}
	var sent struct {
		ID int64 `json:"message_id"`
	}
	if err := p.telegramCallResult(ctx, "sendMessage", map[string]any{"chat_id": cb.From.ID, "text": text, "reply_markup": map[string]bool{"force_reply": true}}, &sent); err != nil {
		return err
	}
	if sent.ID <= 0 {
		return errors.New("missing vacancy prompt id")
	}
	if p.vacancyEdits == nil {
		p.vacancyEdits = make(map[int64]vacancyEditPrompt)
	}
	p.vacancyEdits[cb.From.ID] = vacancyEditPrompt{id, f.key, version, cb.Message.MessageID, sent.ID, time.Now().Add(20 * time.Minute)}
	return nil
}

// Only the matching reply may change a field, and only on the revision shown in chat.
func (p *TelegramPoller) vacancyFieldReply(ctx context.Context, m *telegramPrivateMessage) (bool, error) {
	e, ok := p.vacancyEdits[m.From.ID]
	if !ok || !p.isReviewer(m.From.ID, m.Chat) {
		return false, nil
	}
	if strings.TrimSpace(m.Text) == telegramCancelCommand {
		delete(p.vacancyEdits, m.From.ID)
		return true, p.draftEditorCard(ctx, m.Chat.ID, e.card, e.id, "Правка отменена.")
	}
	if m.ReplyTo == nil || m.ReplyTo.MessageID != e.prompt {
		return false, nil
	}
	if !time.Now().Before(e.expires) {
		delete(p.vacancyEdits, m.From.ID)
		return true, p.draftEditorCard(ctx, m.Chat.ID, e.card, e.id, "Время ввода истекло. Выберите поле заново.")
	}
	var f vacancyTextField
	for _, option := range vacancyTextFields {
		if option.key == e.field {
			f = option
			break
		}
	}
	value, ok := vacancyFieldValue(f, m.Text)
	if !ok {
		return true, p.telegramCall(ctx, "sendMessage", map[string]any{"chat_id": m.Chat.ID, "text": "Текст не подходит. Ответьте на исходный запрос ещё раз или отправьте /cancel."})
	}
	applied, err := p.saveVacancyField(ctx, e, value)
	if err != nil {
		return true, err
	}
	delete(p.vacancyEdits, m.From.ID)
	heading := "Сохранено: " + f.label + "."
	if !applied {
		heading = "Черновик изменился. Ваша правка не сохранена."
	}
	return true, p.draftEditorCard(ctx, m.Chat.ID, e.card, e.id, heading)
}

func vacancyFieldValue(f vacancyTextField, raw string) (any, bool) {
	text := strings.TrimSpace(telegramSiteText(raw))
	if text == "" || strings.HasPrefix(text, "/") || utf8.RuneCountInString(text) > f.limit {
		return nil, false
	}
	if !f.list {
		return text, true
	}
	list := []string{}
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		if utf8.RuneCountInString(line) > 2000 {
			return nil, false
		}
		list = append(list, line)
	}
	return list, len(list) > 0 && len(list) <= 100
}

func (p *TelegramPoller) saveVacancyField(ctx context.Context, e vacancyEditPrompt, value any) (bool, error) {
	b, err := json.Marshal(value)
	if err != nil {
		return false, err
	}
	tag, err := p.Pool.Exec(ctx, `UPDATE vacancies v SET payload=jsonb_set(v.payload,ARRAY[$4::text],$5::jsonb,true),version=version+1,updated_at=clock_timestamp() WHERE v.id=$1 AND v.version=$2 AND v.status='draft' AND EXISTS (SELECT 1 FROM telegram_vacancy_sources s WHERE s.vacancy_id=v.id AND s.channel_id=$3)`, e.id, e.version, p.ChannelID, e.field, b)
	return tag.RowsAffected() == 1, err
}

func vacancyActionID(id string) bool { u, err := uuid.Parse(id); return err == nil && u.String() == id }

type vacancyNullableText struct{ to *string }

func (s vacancyNullableText) Scan(src any) error {
	if src == nil {
		return nil
	}
	if text, ok := src.(string); ok {
		*s.to = text
		return nil
	}
	return errors.New("unexpected vacancy field")
}
func newNullableString(v *string) vacancyNullableText { return vacancyNullableText{v} }
