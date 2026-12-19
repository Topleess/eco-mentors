package handlers

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/openmentor-io/openmentor/api/internal/telegrammoderation"
)

type mentorTelegramReview struct {
	poller    *TelegramPoller
	staff     map[int64]string
	site      string
	bot       *telegrammoderation.Bot
	onApplied func(context.Context, string, string, string, string)
	prompts   map[int64]mentorReplyPrompt // Owned by the serial poll loop.
}

// EnableMentorReview binds numeric Telegram users to existing staff identities for audit and notification delivery. Both staff roles have the same capabilities in Telegram.
func (p *TelegramPoller) EnableMentorReview(bindings, site string, onApplied func(context.Context, string, string, string, string)) error {
	if bindings == "" {
		return nil
	}
	if !validTelegramReviewSite(site) {
		return errors.New("invalid mentor review site")
	}
	m := &mentorTelegramReview{poller: p, staff: map[int64]string{}, site: strings.TrimRight(site, "/"), onApplied: onApplied, prompts: map[int64]mentorReplyPrompt{}}
	for _, b := range strings.Split(bindings, ",") {
		raw, staff, ok := strings.Cut(strings.TrimSpace(b), "=")
		id, e := strconv.ParseInt(raw, 10, 64)
		uuidStaff, ue := uuid.Parse(staff)
		if !ok || e != nil || id <= 0 || ue != nil || uuidStaff.String() != staff || m.staff[id] != "" {
			return errors.New("invalid Telegram staff binding")
		}
		m.staff[id] = staff
	}
	if len(m.staff) > 10 {
		return errors.New("too many Telegram staff bindings")
	}
	m.bot = telegrammoderation.New(m, m, time.Now)
	p.mentorReview = m
	return nil
}

func (m *mentorTelegramReview) Authorized(ctx context.Context, user int64) (string, bool, error) {
	staff, ok := m.staff[user]
	if !ok {
		return "", false, nil
	}
	var active bool
	err := m.poller.Pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM moderators WHERE id=$1 AND role IN ('admin','moderator'))`, staff).Scan(&active)
	return staff, active, err
}

const telegramReturnAction = "return"

func (m *mentorTelegramReview) Apply(ctx context.Context, d telegrammoderation.Decision) error {
	id, version, ok := strings.Cut(d.MentorID, "|")
	if !ok {
		return telegrammoderation.ErrRejected
	}
	reason := strings.TrimSpace(d.Comment)
	if d.Action != "approve" && d.Action != "decline" && (d.Action != telegramReturnAction || reason == "" || len(reason) > 2000) {
		return telegrammoderation.ErrRejected
	}
	tx, err := m.poller.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }() //nolint:errcheck // Committed transactions are already closed.
	var role, name string
	err = tx.QueryRow(ctx, `SELECT role,name FROM moderators WHERE id=$1 AND role IN ('admin','moderator') FOR SHARE`, d.ModeratorID).Scan(&role, &name)
	if errors.Is(err, pgx.ErrNoRows) {
		return telegrammoderation.ErrRejected
	}
	if err != nil {
		return err
	}
	var decided time.Time
	err = tx.QueryRow(ctx, `UPDATE mentors SET status=CASE $3 WHEN 'approve' THEN 'active' WHEN 'decline' THEN 'declined' ELSE 'draft' END,
  activated_at=CASE WHEN $3='approve' THEN coalesce(activated_at,NOW()) ELSE activated_at END,
  moderation_note=CASE WHEN $3='approve' THEN NULL WHEN $3='return' THEN $4 ELSE moderation_note END,updated_at=clock_timestamp()
  WHERE id=$1 AND updated_at::text=$2 AND status='pending' AND deleted_at IS NULL AND ( $3<>'return' OR activated_at IS NULL) RETURNING updated_at`, id, version, d.Action, reason).Scan(&decided)
	if errors.Is(err, pgx.ErrNoRows) {
		return telegrammoderation.ErrRejected
	}
	if err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return err
	}
	if m.onApplied != nil {
		m.onApplied(ctx, d.Action, d.ModeratorID, role, id)
	}
	if r, ok := ctx.Value(mentorReceiptKey{}).(*mentorReceipt); ok {
		*r = mentorReceipt{id: id, staff: name, action: d.Action, note: reason, when: decided}
	}
	return nil
}

type mentorCardTarget struct{}

func (m *mentorTelegramReview) Send(ctx context.Context, msg telegrammoderation.Message) error {
	id, _, ok := strings.Cut(msg.MentorID, "|")
	if !ok {
		return telegrammoderation.ErrRejected
	}
	text := "Анкета ментора на проверке\nОткройте анкету в админке перед решением:\n" + m.site + "/admin/mentors/" + id
	card, hasTarget := ctx.Value(mentorCardTarget{}).(int64)
	if !hasTarget {
		card = 0
	}
	return m.poller.vacancyScreen(ctx, msg.ChatID, card, text, [][]telegramReviewButton{{{"Одобрить", "tm:a:" + msg.Approve}, {"Отклонить", "tm:d:" + msg.Decline}}, {{"На доработку", "tm:r:" + msg.Return}}, {{"К анкетам", "nav:mentors"}}})
}

// NotifyMentorPending is called only after confirmation transitioned the profile to pending.
func (p *TelegramPoller) NotifyMentorPending(ctx context.Context, id string) {
	m := p.mentorReview
	if m == nil {
		return
	}
	var version string
	if err := p.Pool.QueryRow(ctx, `SELECT updated_at::text FROM mentors WHERE id=$1 AND status='pending' AND deleted_at IS NULL`, id).Scan(&version); err != nil {
		return
	}
	for user := range m.staff {
		if err := m.bot.Notify(ctx, user, id+"|"+version, 30*time.Minute); err != nil && !errors.Is(err, telegrammoderation.ErrRejected) && p.OnReviewError != nil {
			p.OnReviewError()
		}
	}
}

type mentorReplyPrompt struct {
	prompt, card int64
	expires      time.Time
}
type mentorReceiptKey struct{}
type mentorReceipt struct {
	id, staff, action, note string
	when                    time.Time
}

//nolint:gocyclo // Authorize and match the exact prompt before applying a decision.
func (m *mentorTelegramReview) message(ctx context.Context, msg *telegramPrivateMessage) (bool, error) {
	cmd, _, _ := strings.Cut(strings.TrimSpace(msg.Text), " ")
	if cmd != "/mentors" && cmd != "/menu" && cmd != telegramStartCommand && cmd != telegramCancelCommand && msg.ReplyTo == nil {
		return false, nil
	}
	u := telegrammoderation.Update{UserID: msg.From.ID, ChatID: msg.Chat.ID, Private: msg.Chat.Type == telegramPrivateChat}
	if !u.Private || u.UserID != u.ChatID || m.staff[u.UserID] == "" {
		return false, nil
	}
	if _, ok, err := m.Authorized(ctx, u.UserID); err != nil || !ok {
		return true, err
	}
	switch cmd {
	case "/menu", telegramStartCommand:
		return true, m.menu(ctx, u.ChatID)
	case telegramCancelCommand:
		delete(m.prompts, u.UserID)
		return true, m.reply(ctx, u.ChatID, "Ввод причины отменён. Анкета не изменена.")
	case "/mentors":
		return m.queue(ctx, u)
	}
	prompt, ok := m.prompts[u.UserID]
	if !ok || msg.ReplyTo == nil || msg.ReplyTo.MessageID != prompt.prompt {
		return false, nil
	}
	if !time.Now().Before(prompt.expires) {
		delete(m.prompts, u.UserID)
		return true, m.reply(ctx, u.ChatID, "Запрос причины устарел. Откройте /mentors и выберите анкету заново.")
	}
	comment := strings.TrimSpace(msg.Text)
	if comment == "" || len(comment) > 2000 || strings.HasPrefix(comment, "/") {
		return true, m.reply(ctx, u.ChatID, "Ответьте на запрос причины текстом, до 2000 байт, или отправьте /cancel.")
	}
	delete(m.prompts, u.UserID)
	var r mentorReceipt
	if err := m.bot.Comment(context.WithValue(ctx, mentorReceiptKey{}, &r), u, comment); err != nil {
		return true, m.reply(ctx, u.ChatID, "Не удалось вернуть анкету. Откройте /mentors и выберите её заново.")
	}
	return true, m.updateCard(ctx, u.ChatID, prompt.card, r)
}

func (m *mentorTelegramReview) menu(ctx context.Context, user int64, card ...int64) error {
	keys := [][]telegramReviewButton{{{"Анкеты на проверке", "nav:mentors"}}}
	if m.poller.reviewers[user] {
		keys = append(keys, []telegramReviewButton{{"Черновики вакансий", "nav:drafts"}})
	}
	var target int64
	if len(card) > 0 {
		target = card[0]
	}
	return m.poller.vacancyScreen(ctx, user, target, "EcoMentors", keys)
}

func (m *mentorTelegramReview) updateCard(ctx context.Context, chat, card int64, r mentorReceipt) error {
	status := map[string]string{"approve": "Одобрена", "decline": "Отклонена", telegramReturnAction: "Возвращена на доработку"}[r.action]
	text := fmt.Sprintf("Анкета ментора\nСтатус: %s\nРешение принял(а): %s\nКогда: %s МСК", status, r.staff, r.when.In(time.FixedZone("MSK", 3*3600)).Format("02.01.2006 15:04:05"))
	if r.action == telegramReturnAction {
		text += "\nКомментарий: " + r.note
	}
	text += "\n\n" + m.site + "/admin/mentors/" + r.id
	return m.poller.vacancyScreen(ctx, chat, card, text, [][]telegramReviewButton{{{"К анкетам", "nav:mentors"}}})
}

func (m *mentorTelegramReview) queue(ctx context.Context, u telegrammoderation.Update) (bool, error) {
	rows, err := m.poller.Pool.Query(ctx, `SELECT id,updated_at::text FROM mentors WHERE status='pending' AND deleted_at IS NULL ORDER BY updated_at DESC LIMIT 5`)
	if err != nil {
		return true, err
	}
	defer rows.Close()
	var keys []string
	for rows.Next() {
		var id, v string
		if err := rows.Scan(&id, &v); err != nil {
			return true, err
		}
		keys = append(keys, id+"|"+v)
	}
	if err := rows.Err(); err != nil {
		return true, err
	}
	rows.Close()
	if len(keys) == 0 {
		return true, m.reply(ctx, u.ChatID, "Нет анкет на проверке.")
	}
	for _, key := range keys {
		if err := m.bot.Notify(ctx, u.UserID, key, 30*time.Minute); err != nil {
			return true, err
		}
	}
	return true, nil
}

func (m *mentorTelegramReview) reply(ctx context.Context, user int64, text string) error {
	return m.poller.telegramCall(ctx, "sendMessage", map[string]any{"chat_id": user, "text": text})
}

func (m *mentorTelegramReview) callback(ctx context.Context, cb *telegramVacancyCallback) error {
	if cb.ID == "" {
		return nil
	}
	action, key, ok := strings.Cut(strings.TrimPrefix(cb.Data, "tm:"), ":")
	if !ok || (action != "a" && action != "d" && action != "r") {
		return nil
	}
	u := telegrammoderation.Update{UserID: cb.From.ID, ChatID: cb.Message.Chat.ID, Private: cb.Message.Chat.Type == telegramPrivateChat}
	var r mentorReceipt
	err := m.bot.Callback(context.WithValue(ctx, mentorReceiptKey{}, &r), u, key)
	text := "Решение сохранено."
	if err != nil {
		text = "Не удалось применить решение. Откройте /mentors или проверьте анкету в админке."
	} else if r.id == "" {
		text = "Напишите причину в ответ на сообщение бота."
	}
	ack := m.poller.telegramCall(ctx, "answerCallbackQuery", map[string]any{"callback_query_id": cb.ID, "text": text, "show_alert": err != nil})
	if err != nil {
		return ack
	}
	delete(m.prompts, u.UserID)
	if r.id != "" {
		return m.updateCard(ctx, u.ChatID, cb.Message.MessageID, r)
	}
	var sent struct {
		ID int64 `json:"message_id"`
	}
	if err := m.poller.telegramCallResult(ctx, "sendMessage", map[string]any{"chat_id": u.ChatID, "text": "Напишите причину возврата анкеты. Ответьте на это сообщение; /cancel отменит ввод.", "reply_markup": map[string]any{"force_reply": true}}, &sent); err != nil {
		return err
	}
	if sent.ID <= 0 {
		return errors.New("missing prompt message id")
	}
	m.prompts[u.UserID] = mentorReplyPrompt{prompt: sent.ID, card: cb.Message.MessageID, expires: time.Now().Add(30 * time.Minute)}
	return nil
}

//nolint:gocyclo // Scope private navigation and dispatch it in one place.
func (m *mentorTelegramReview) navigate(ctx context.Context, cb *telegramVacancyCallback) error {
	if cb.ID == "" || cb.Message.Chat.Type != telegramPrivateChat || cb.From.ID != cb.Message.Chat.ID || m.staff[cb.From.ID] == "" {
		return nil
	}
	if _, ok, err := m.Authorized(ctx, cb.From.ID); err != nil || !ok {
		return err
	}
	if err := m.poller.telegramCall(ctx, "answerCallbackQuery", map[string]any{"callback_query_id": cb.ID}); err != nil {
		return err
	}
	switch cb.Data {
	case "nav:home":
		return m.menu(ctx, cb.From.ID, cb.Message.MessageID)
	case "nav:mentors":
		return m.mentorMenu(ctx, cb.From.ID, cb.Message.MessageID)
	case "nav:drafts":
		if !m.poller.isReviewer(cb.From.ID, cb.Message.Chat) {
			return nil
		}
		return m.poller.draftMenu(ctx, cb.From.ID, cb.Message.MessageID)
	}
	if id, ok := strings.CutPrefix(cb.Data, "nav:m:"); ok && vacancyActionID(id) {
		var version string
		err := m.poller.Pool.QueryRow(ctx, `SELECT updated_at::text FROM mentors WHERE id=$1 AND status='pending' AND deleted_at IS NULL`, id).Scan(&version)
		if errors.Is(err, pgx.ErrNoRows) {
			return m.mentorMenu(ctx, cb.From.ID, cb.Message.MessageID)
		}
		if err != nil {
			return err
		}
		return m.bot.Notify(context.WithValue(ctx, mentorCardTarget{}, cb.Message.MessageID), cb.From.ID, id+"|"+version, 30*time.Minute)
	}
	return nil
}

func (m *mentorTelegramReview) mentorMenu(ctx context.Context, chat, card int64) error {
	rows, err := m.poller.Pool.Query(ctx, `SELECT id,updated_at FROM mentors WHERE status='pending' AND deleted_at IS NULL ORDER BY updated_at DESC,id LIMIT 10`)
	if err != nil {
		return err
	}
	defer rows.Close()
	keys := [][]telegramReviewButton{}
	for rows.Next() {
		var id string
		var stamp time.Time
		if err := rows.Scan(&id, &stamp); err != nil {
			return err
		}
		keys = append(keys, []telegramReviewButton{{fmt.Sprintf("Анкета %d · %s МСК", len(keys)+1, stamp.In(time.FixedZone("MSK", 3*3600)).Format("02.01 15:04")), "nav:m:" + id}})
	}
	if err := rows.Err(); err != nil {
		return err
	}
	rows.Close()
	text := "Анкеты на проверке"
	if len(keys) == 0 {
		text = "Нет анкет на проверке."
	}
	keys = append(keys, []telegramReviewButton{{"В меню", "nav:home"}})
	return m.poller.vacancyScreen(ctx, chat, card, text, keys)
}
