package notification

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	dbgen "github.com/danday-git/hris-platform/internal/db/gen"
	"github.com/danday-git/hris-platform/internal/infrastructure/database"
	"github.com/danday-git/hris-platform/internal/infrastructure/email"
	"github.com/danday-git/hris-platform/internal/infrastructure/jobs"
	"github.com/danday-git/hris-platform/internal/modules/iam"
	"github.com/google/uuid"
	"github.com/hibiken/asynq"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

// PushSender is an abstraction prepared for future mobile/web push providers (FCM/APNs).
type PushSender interface {
	SendPush(ctx context.Context, userID uuid.UUID, title, body string, data map[string]string) error
}

type NoopPushSender struct{}

func (NoopPushSender) SendPush(context.Context, uuid.UUID, string, string, map[string]string) error {
	return nil
}

type Service struct {
	queue      jobs.Queue
	pg         *database.Postgres
	queries    *dbgen.Queries
	email      email.Service
	push       PushSender
	maxRetries int
	retryDelay time.Duration
}

func NewService(pg *database.Postgres, emailSvc email.Service, pushSender PushSender) *Service {
	if pushSender == nil {
		pushSender = NoopPushSender{}
	}
	return &Service{
		pg:         pg,
		queries:    dbgen.New(pg.Pool),
		email:      emailSvc,
		push:       pushSender,
		maxRetries: 3,
		retryDelay: 10 * time.Millisecond,
	}
}

type DispatchInput struct {
	TenantID   uuid.UUID
	CompanyID  *uuid.UUID
	UserID     uuid.UUID
	EventCode  string
	Channels   []string // e.g. ["in_app", "email"]
	Title      string
	Body       string
	EntityType string
	EntityID   *uuid.UUID
	Vars       map[string]string
}

type DispatchResult struct {
	Notification dbgen.Notification
	Attempts     int
	Skipped      bool
	Err          error
}

// Dispatch sends an event-driven notification across requested channels while respecting
// user notification_preferences, rendering notification_templates when present, and retrying failed deliveries.
func (s *Service) Dispatch(ctx context.Context, in DispatchInput) []DispatchResult {
	if tx, ok := database.TxFromContext(ctx); ok {
		local := *s
		local.queries = dbgen.New(tx)
		s = &local
	}
	channels := in.Channels
	if len(channels) == 0 {
		channels = []string{"in_app"}
		if s.queue != nil && s.email != nil {
			channels = append(channels, "email")
		}
	}
	results := make([]DispatchResult, 0, len(channels))
	for _, ch := range channels {
		results = append(results, s.dispatchChannel(ctx, in, ch))
	}
	return results
}

func (s *Service) dispatchChannel(ctx context.Context, in DispatchInput, channel string) DispatchResult {
	// 1. Check user preference (opt-out disables delivery for that event+channel).
	if pref, err := s.queries.GetNotificationPreference(ctx, dbgen.GetNotificationPreferenceParams{
		TenantID: in.TenantID, UserID: in.UserID, Upper: in.EventCode, Channel: channel,
	}); err == nil && !pref.IsEnabled {
		return DispatchResult{Skipped: true}
	} else if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return DispatchResult{Err: err}
	}

	// 2. Render template if configured for tenant+code+channel.
	title := in.Title
	body := in.Body
	if tpl, err := s.queries.GetNotificationTemplate(ctx, dbgen.GetNotificationTemplateParams{
		TenantID: in.TenantID, Upper: in.EventCode, Channel: channel,
	}); err == nil {
		if tpl.Subject.Valid && tpl.Subject.String != "" {
			title = renderVars(tpl.Subject.String, in.Vars)
		}
		body = renderVars(tpl.BodyTemplate, in.Vars)
	}

	var cid, eid uuid.NullUUID
	if in.CompanyID != nil {
		cid = uuid.NullUUID{UUID: *in.CompanyID, Valid: true}
	}
	if in.EntityID != nil {
		eid = uuid.NullUUID{UUID: *in.EntityID, Valid: true}
	}
	var et pgtype.Text
	if in.EntityType != "" {
		et = pgtype.Text{String: in.EntityType, Valid: true}
	}

	initialStatus := "unread"
	if channel != "in_app" {
		initialStatus = "sent"
		if s.queue != nil {
			initialStatus = "queued"
		}
	}
	row, err := s.queries.InsertNotification(ctx, dbgen.InsertNotificationParams{
		TenantID: in.TenantID, CompanyID: cid, UserID: in.UserID, Channel: channel,
		Title: title, Body: body, EntityType: et, EntityID: eid, Status: initialStatus,
	})
	if err != nil {
		return DispatchResult{Err: err}
	}
	if channel == "in_app" {
		return DispatchResult{Notification: row, Attempts: 1}
	}
	if s.queue != nil {
		// The outbox poller only sees committed requests, including workflow submissions.
		return DispatchResult{Notification: row}
	}

	// 3. Deliver external channel (email / push) with bounded retry loop.
	var lastErr error
	attempts := 0
	for i := 0; i < s.maxRetries; i++ {
		attempts++
		lastErr = s.deliverExternal(ctx, in.TenantID, in.UserID, channel, title, body)
		if lastErr == nil {
			updated, _ := s.queries.UpdateNotificationStatus(ctx, dbgen.UpdateNotificationStatusParams{
				ID: row.ID, TenantID: in.TenantID, Status: "sent",
			})
			return DispatchResult{Notification: updated, Attempts: attempts}
		}
		if i < s.maxRetries-1 {
			select {
			case <-ctx.Done():
				lastErr = ctx.Err()
				break
			case <-time.After(s.retryDelay * time.Duration(i+1)):
			}
		}
	}

	updated, _ := s.queries.UpdateNotificationStatus(ctx, dbgen.UpdateNotificationStatusParams{
		ID: row.ID, TenantID: in.TenantID, Status: "failed",
	})
	return DispatchResult{Notification: updated, Attempts: attempts, Err: lastErr}
}

type delivery struct{ ID, Tenant uuid.UUID }

func (s *Service) FlushQueued(ctx context.Context) error {
	rows, err := s.pg.Pool.Query(ctx, `SELECT id,tenant_id FROM notifications WHERE status='queued' AND channel IN ('email','push') ORDER BY created_at LIMIT 200`)
	if err != nil {
		return err
	}
	pending, err := pgx.CollectRows(rows, pgx.RowToStructByPos[delivery])
	if err != nil {
		return err
	}
	for _, d := range pending {
		_, err := s.queue.Enqueue(ctx, "notification:deliver", d, jobs.EnqueueOptions{MaxRetry: s.maxRetries, UniqueTTL: time.Minute})
		if err != nil && !errors.Is(err, asynq.ErrDuplicateTask) {
			return err
		}
	}
	return nil
}

func (s *Service) Register(queue jobs.Queue, worker jobs.Worker) {
	s.queue = queue
	worker.Register("notification:deliver", s.deliver)
}

func (s *Service) deliver(ctx context.Context, payload []byte) error {
	var d delivery
	if err := json.Unmarshal(payload, &d); err != nil {
		return err
	}
	var sendErr error
	err := s.pg.Tx.WithinTransaction(ctx, func(ctx context.Context, q *dbgen.Queries) error {
		tx, _ := database.TxFromContext(ctx)
		var user uuid.UUID
		var channel, title, body string
		err := tx.QueryRow(ctx, `SELECT user_id,channel,title,body FROM notifications
			WHERE tenant_id=$1 AND id=$2 AND status IN ('queued','failed') AND channel IN ('email','push') FOR UPDATE`, d.Tenant, d.ID).Scan(&user, &channel, &title, &body)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		local := *s
		local.queries = q
		sendErr = local.deliverExternal(ctx, d.Tenant, user, channel, title, body)
		status := "sent"
		if sendErr != nil {
			status = "failed"
		}
		_, err = q.UpdateNotificationStatus(ctx, dbgen.UpdateNotificationStatusParams{TenantID: d.Tenant, ID: d.ID, Status: status})
		return err
	})
	return errors.Join(err, sendErr)
}

func (s *Service) deliverExternal(ctx context.Context, tenantID, userID uuid.UUID, channel, title, body string) error {
	switch channel {
	case "email":
		if s.email == nil {
			return errors.New("email service not configured")
		}
		u, err := s.queries.GetUserEmailByID(ctx, dbgen.GetUserEmailByIDParams{ID: userID, TenantID: tenantID})
		if err != nil {
			return err
		}
		return s.email.Send(ctx, email.Message{To: []string{u.Email}, Subject: title, TextBody: body})
	case "push":
		return s.push.SendPush(ctx, userID, title, body, nil)
	default:
		return fmt.Errorf("unsupported channel %s", channel)
	}
}

func (s *Service) UpsertTemplate(ctx context.Context, tenantID uuid.UUID, code, channel, subject, body string) (dbgen.NotificationTemplate, error) {
	return s.queries.UpsertNotificationTemplate(ctx, dbgen.UpsertNotificationTemplateParams{
		TenantID: tenantID, Upper: code, Channel: channel,
		Subject: pgtype.Text{String: subject, Valid: subject != ""}, BodyTemplate: body,
	})
}

func (s *Service) SetPreference(ctx context.Context, tenantID, userID uuid.UUID, eventCode, channel string, enabled bool) (dbgen.NotificationPreference, error) {
	return s.queries.UpsertNotificationPreference(ctx, dbgen.UpsertNotificationPreferenceParams{
		TenantID: tenantID, UserID: userID, Upper: eventCode, Channel: channel, IsEnabled: enabled,
	})
}

func notificationCompany(ctx context.Context) uuid.NullUUID {
	if cid, ok := iam.CompanyIDFromContext(ctx); ok {
		return uuid.NullUUID{UUID: *cid, Valid: true}
	}
	return uuid.NullUUID{}
}

func (s *Service) ListNotifications(ctx context.Context, tenantID, userID uuid.UUID, limit, offset int32) ([]dbgen.Notification, error) {
	if limit <= 0 || limit > 200 {
		limit = 25
	}
	return s.queries.ListUserNotifications(ctx, dbgen.ListUserNotificationsParams{
		CompanyID: notificationCompany(ctx),
		TenantID:  tenantID, UserID: userID, Limit: limit, Offset: offset,
	})
}

func (s *Service) MarkRead(ctx context.Context, tenantID, userID, notifID uuid.UUID) (dbgen.Notification, error) {
	row, err := s.queries.MarkNotificationRead(ctx, dbgen.MarkNotificationReadParams{
		CompanyID: notificationCompany(ctx),
		ID:        notifID, TenantID: tenantID, UserID: userID,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return dbgen.Notification{}, errors.New("notification not found")
	}
	return row, err
}

func renderVars(tpl string, vars map[string]string) string {
	out := tpl
	for k, v := range vars {
		out = strings.ReplaceAll(out, "{{"+k+"}}", v)
	}
	return out
}
