package notification

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	dbgen "github.com/danday-git/hris-platform/internal/db/gen"
	"github.com/danday-git/hris-platform/internal/infrastructure/database"
	"github.com/danday-git/hris-platform/internal/infrastructure/email"
	"github.com/google/uuid"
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
	channels := in.Channels
	if len(channels) == 0 {
		channels = []string{"in_app"}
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

func (s *Service) ListNotifications(ctx context.Context, tenantID, userID uuid.UUID, limit, offset int32) ([]dbgen.Notification, error) {
	if limit <= 0 || limit > 200 {
		limit = 25
	}
	return s.queries.ListUserNotifications(ctx, dbgen.ListUserNotificationsParams{
		TenantID: tenantID, UserID: userID, Limit: limit, Offset: offset,
	})
}

func (s *Service) MarkRead(ctx context.Context, tenantID, userID, notifID uuid.UUID) (dbgen.Notification, error) {
	row, err := s.queries.MarkNotificationRead(ctx, dbgen.MarkNotificationReadParams{
		ID: notifID, TenantID: tenantID, UserID: userID,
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
