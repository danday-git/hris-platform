package workflow

import (
	"context"
	"errors"

	dbgen "github.com/danday-git/hris-platform/internal/db/gen"
	"github.com/danday-git/hris-platform/internal/infrastructure/database"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// Link a submitted request in the caller's transaction. Only absence of a published
// definition permits direct approval. Invalid routing must roll back submission.
func (s *Service) Link(ctx context.Context, tid, cid uuid.UUID, in StartInstanceInput) (uuid.NullUUID, error) {
	if s == nil {
		return uuid.NullUUID{}, nil
	}
	tx, ok := database.TxFromContext(ctx)
	if !ok {
		return uuid.NullUUID{}, ErrConflict
	}
	_, err := dbgen.New(tx).GetLatestPublishedWorkflowVersion(ctx, dbgen.GetLatestPublishedWorkflowVersionParams{TenantID: tid, CompanyID: cid, EntityType: in.EntityType})
	if errors.Is(err, pgx.ErrNoRows) {
		return uuid.NullUUID{}, nil
	}
	if err != nil {
		return uuid.NullUUID{}, err
	}
	result, err := s.StartInstance(ctx, tid, cid, in)
	if err != nil {
		return uuid.NullUUID{}, err
	}
	var query string
	switch in.EntityType {
	case "leave_application":
		query = `UPDATE leave_applications SET workflow_instance_id=$1 WHERE tenant_id=$2 AND company_id=$3 AND id=$4 AND workflow_instance_id IS NULL AND status='submitted'`
	case "attendance_correction":
		query = `UPDATE attendance_corrections SET workflow_instance_id=$1 WHERE tenant_id=$2 AND company_id=$3 AND id=$4 AND workflow_instance_id IS NULL AND status='pending'`
	case "expense_claim":
		query = `UPDATE expense_claims SET workflow_instance_id=$1 WHERE tenant_id=$2 AND company_id=$3 AND id=$4 AND workflow_instance_id IS NULL AND status='submitted'`
	default:
		return uuid.NullUUID{}, ErrInvalidInput
	}
	tag, err := tx.Exec(ctx, query, result.Instance.ID, tid, cid, in.EntityID)
	if err != nil {
		return uuid.NullUUID{}, err
	}
	if tag.RowsAffected() != 1 {
		return uuid.NullUUID{}, ErrConflict
	}
	return uuid.NullUUID{UUID: result.Instance.ID, Valid: true}, nil
}
