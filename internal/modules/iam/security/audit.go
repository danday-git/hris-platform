package security

import (
	"context"
	"encoding/json"
	"net/netip"
	"strings"

	dbgen "github.com/danday-git/hris-platform/internal/db/gen"
	"github.com/danday-git/hris-platform/internal/infrastructure/database"
	httptransport "github.com/danday-git/hris-platform/internal/transport/http"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/rs/zerolog"
)

// AuditEvent captures a security-sensitive action for persistence in audit_logs.
type AuditEvent struct {
	TenantID      uuid.UUID
	CompanyID     *uuid.UUID
	ActorUserID   *uuid.UUID
	Action        string
	EntityType    string
	EntityID      *uuid.UUID
	ChangedFields map[string]any
	IPAddress     string
	UserAgent     string
}

// AuditLogger writes redacted, immutable security audit events to PostgreSQL.
type AuditLogger struct {
	queries *dbgen.Queries
	logger  zerolog.Logger
}

func NewAuditLogger(queries *dbgen.Queries, logger zerolog.Logger) *AuditLogger {
	return &AuditLogger{queries: queries, logger: logger}
}

var sensitiveKeys = map[string]struct{}{
	"password":      {},
	"password_hash": {},
	"new_password":  {},
	"token":         {},
	"access_token":  {},
	"refresh_token": {},
	"reset_token":   {},
	"token_hash":    {},
	"secret":        {},
}

// RedactFields removes or masks sensitive keys so secrets never land in audit_logs.
func RedactFields(in map[string]any) map[string]any {
	if len(in) == 0 {
		return map[string]any{}
	}
	out := make(map[string]any, len(in))
	for k, v := range in {
		if _, blocked := sensitiveKeys[strings.ToLower(k)]; blocked {
			out[k] = "[REDACTED]"
			continue
		}
		out[k] = v
	}
	return out
}

// Record persists an audit event using q (when inside a transaction) or the default queries.
func (a *AuditLogger) Record(ctx context.Context, q *dbgen.Queries, ev AuditEvent) {
	if tx, ok := database.TxFromContext(ctx); ok && q == nil {
		q = dbgen.New(tx)
	}
	if q == nil {
		q = a.queries
	}
	if q == nil {
		return
	}

	raw, err := json.Marshal(RedactFields(ev.ChangedFields))
	if err != nil {
		raw = []byte("{}")
	}

	var ipPtr *netip.Addr
	if ev.IPAddress != "" {
		if addr, err := netip.ParseAddr(ev.IPAddress); err == nil {
			ipPtr = &addr
		}
	}

	reqID := httptransport.RequestIDFromContext(ctx)
	params := dbgen.InsertAuditLogParams{
		TenantID:      ev.TenantID,
		CompanyID:     toNullUUID(ev.CompanyID),
		ActorUserID:   toNullUUID(ev.ActorUserID),
		Action:        ev.Action,
		EntityType:    ev.EntityType,
		EntityID:      toNullUUID(ev.EntityID),
		ChangedFields: raw,
		RequestID:     pgtype.Text{String: reqID, Valid: reqID != ""},
		IpAddress:     ipPtr,
		UserAgent:     pgtype.Text{String: ev.UserAgent, Valid: ev.UserAgent != ""},
	}
	if err := q.InsertAuditLog(ctx, params); err != nil {
		a.logger.Error().Err(err).Str("action", ev.Action).Msg("failed to write security audit log")
	}
}

func toNullUUID(id *uuid.UUID) uuid.NullUUID {
	if id == nil || *id == uuid.Nil {
		return uuid.NullUUID{}
	}
	return uuid.NullUUID{UUID: *id, Valid: true}
}
