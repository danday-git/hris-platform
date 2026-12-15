package advancedhr

import (
	"context"
	"strings"
	"time"

	"github.com/danday-git/hris-platform/internal/db/gen"
	"github.com/danday-git/hris-platform/internal/modules/iam"
	"github.com/danday-git/hris-platform/internal/modules/workflow"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
)

// ======================== C. EXPENSE ========================

func (s *Service) CreateExpenseCategory(ctx context.Context, tenantID, companyID uuid.UUID, code, name string, maxLimit *float64, requiresReceipt bool) (dbgen.ExpenseCategory, error) {
	return dbgen.New(s.pg.Pool).CreateExpenseCategory(ctx, dbgen.CreateExpenseCategoryParams{
		TenantID: tenantID, CompanyID: companyID, Code: strings.TrimSpace(code), Name: strings.TrimSpace(name),
		MaxAmountLimit: optNum(maxLimit), RequiresReceipt: requiresReceipt,
	})
}

func (s *Service) ListExpenseCategories(ctx context.Context, tenantID, companyID uuid.UUID) ([]dbgen.ExpenseCategory, error) {
	return dbgen.New(s.pg.Pool).ListExpenseCategories(ctx, dbgen.ListExpenseCategoriesParams{TenantID: tenantID, CompanyID: companyID})
}

type ExpenseItemInput struct {
	CategoryID    uuid.UUID
	ExpenseDate   time.Time
	MerchantName  string
	Description   string
	ClaimedAmount float64
}

type CreateExpenseClaimInput struct {
	EmployeeID  uuid.UUID
	ClaimNumber string
	Title       string
	Items       []ExpenseItemInput
}

func (s *Service) CreateExpenseClaim(ctx context.Context, tenantID, companyID, actorID uuid.UUID, in CreateExpenseClaimInput) (dbgen.ExpenseClaim, error) {
	var out dbgen.ExpenseClaim
	err := s.tx.WithinTransaction(ctx, func(ctx context.Context, q *dbgen.Queries) error {
		total := 0.0
		for _, it := range in.Items {
			cat, err := q.GetExpenseCategory(ctx, dbgen.GetExpenseCategoryParams{ID: it.CategoryID, TenantID: tenantID, CompanyID: companyID})
			if err != nil {
				return err
			}
			if cat.MaxAmountLimit.Valid && it.ClaimedAmount > toFloat(cat.MaxAmountLimit) {
				return ErrExpenseLimitExceeded
			}
			dupCount, err := q.CountDuplicateExpenseItem(ctx, dbgen.CountDuplicateExpenseItemParams{
				TenantID: tenantID, CompanyID: companyID, EmployeeID: in.EmployeeID,
				ExpenseDate:   pgtype.Date{Time: it.ExpenseDate, Valid: true},
				ClaimedAmount: numFromFloat(it.ClaimedAmount), Lower: strings.TrimSpace(it.MerchantName),
			})
			if err != nil {
				return err
			}
			if dupCount > 0 {
				return ErrDuplicateExpense
			}
			total += it.ClaimedAmount
		}
		claim, err := q.CreateExpenseClaim(ctx, dbgen.CreateExpenseClaimParams{
			TenantID: tenantID, CompanyID: companyID, EmployeeID: in.EmployeeID,
			ClaimNumber: strings.TrimSpace(in.ClaimNumber), Title: strings.TrimSpace(in.Title),
			Currency: "IDR", TotalClaimedAmount: numFromFloat(total),
			CreatedBy: uuid.NullUUID{UUID: actorID, Valid: actorID != uuid.Nil},
		})
		if err != nil {
			return err
		}
		for _, it := range in.Items {
			if _, err := q.CreateExpenseClaimItem(ctx, dbgen.CreateExpenseClaimItemParams{
				TenantID: tenantID, ExpenseClaimID: claim.ID, ExpenseCategoryID: it.CategoryID,
				ExpenseDate: pgtype.Date{Time: it.ExpenseDate, Valid: true}, MerchantName: optText(it.MerchantName),
				Description: strings.TrimSpace(it.Description), ClaimedAmount: numFromFloat(it.ClaimedAmount),
			}); err != nil {
				return err
			}
		}
		out = claim
		s.recordAudit(ctx, q, tenantID, companyID, actorID, "expense.claim.create", "expense_claim", claim.ID, nil)
		return nil
	})
	return out, err
}

func (s *Service) ListExpenseClaims(ctx context.Context, tenantID, companyID uuid.UUID, empID *uuid.UUID, limit, offset int32) ([]dbgen.ExpenseClaim, error) {
	if limit <= 0 || limit > 100 {
		limit = 50
	}
	var eid uuid.NullUUID
	if empID != nil {
		eid = uuid.NullUUID{UUID: *empID, Valid: true}
	}
	return dbgen.New(s.pg.Pool).ListExpenseClaims(ctx, dbgen.ListExpenseClaimsParams{
		VisibleIds: iam.VisibleIDs(ctx),
		TenantID:   tenantID, CompanyID: companyID, EmployeeID: eid, Limit: limit, Offset: offset,
	})
}

func (s *Service) TransitionExpenseClaim(ctx context.Context, tenantID, companyID, claimID, actorID uuid.UUID, targetStatus string, approvedAmount *float64) (dbgen.ExpenseClaim, error) {
	return s.transitionClaim(ctx, tenantID, companyID, claimID, actorID, targetStatus, approvedAmount, uuid.NullUUID{})
}

func (s *Service) WorkflowDecision(ctx context.Context, inst dbgen.WorkflowInstance, actor uuid.UUID) error {
	_, err := s.transitionClaim(ctx, inst.TenantID, inst.CompanyID, inst.EntityID, actor, inst.Status, nil, uuid.NullUUID{UUID: inst.ID, Valid: true})
	return err
}

func (s *Service) transitionClaim(ctx context.Context, tenantID, companyID, claimID, actorID uuid.UUID, targetStatus string, approvedAmount *float64, link uuid.NullUUID) (dbgen.ExpenseClaim, error) {
	var out dbgen.ExpenseClaim
	err := s.tx.WithinTransaction(ctx, func(ctx context.Context, q *dbgen.Queries) error {
		claim, err := q.GetExpenseClaim(ctx, dbgen.GetExpenseClaimParams{ID: claimID, TenantID: tenantID, CompanyID: companyID})
		if err != nil {
			return err
		}
		submitting := targetStatus == "submitted" && claim.Status == "draft" && !link.Valid
		deciding := (targetStatus == "approved" || targetStatus == "rejected") && claim.Status == "submitted"
		if claim.WorkflowInstanceID != link || (!submitting && !deciding) {
			return ErrInvalidTransition
		}
		if deciding {
			emp, err := q.GetEmployeeByID(ctx, dbgen.GetEmployeeByIDParams{TenantID: tenantID, CompanyID: companyID, ID: claim.EmployeeID})
			if err != nil {
				return err
			}
			if emp.UserID.Valid && emp.UserID.UUID == actorID {
				return workflow.ErrUnauthorized
			}
		}
		var appr pgtype.Numeric
		if approvedAmount != nil && targetStatus == "approved" {
			total, err := claim.TotalClaimedAmount.Float64Value()
			if err != nil || *approvedAmount <= 0 || *approvedAmount > total.Float64 {
				return ErrExpenseLimitExceeded
			}
			appr = numFromFloat(*approvedAmount)
		} else if targetStatus == "approved" {
			appr = claim.TotalClaimedAmount
		}
		updated, err := q.UpdateExpenseClaimStatus(ctx, dbgen.UpdateExpenseClaimStatusParams{
			ID: claimID, TenantID: tenantID, CompanyID: companyID, TotalApprovedAmount: appr, Status: targetStatus, PreviousStatus: claim.Status,
		})
		if err != nil {
			return err
		}
		out = updated
		if submitting {
			total, err := claim.TotalClaimedAmount.Float64Value()
			if err != nil {
				return err
			}
			out.WorkflowInstanceID, err = s.Workflow.Link(ctx, tenantID, companyID, workflow.StartInstanceInput{EntityType: "expense_claim", EntityID: claimID, RequesterUserID: actorID, Payload: map[string]any{"amount": total.Float64}})
			if err != nil {
				return err
			}
		}
		s.recordAudit(ctx, q, tenantID, companyID, actorID, "expense.claim."+targetStatus, "expense_claim", claimID, nil)
		return nil
	})
	return out, err
}

func (s *Service) ReimburseExpenseClaim(ctx context.Context, tenantID, companyID, claimID, actorID uuid.UUID, paymentMethod, paymentRef string) (dbgen.ExpenseReimbursement, error) {
	var out dbgen.ExpenseReimbursement
	err := s.tx.WithinTransaction(ctx, func(ctx context.Context, q *dbgen.Queries) error {
		claim, err := q.GetExpenseClaim(ctx, dbgen.GetExpenseClaimParams{ID: claimID, TenantID: tenantID, CompanyID: companyID})
		if err != nil {
			return err
		}
		if claim.Status != "approved" {
			return ErrInvalidTransition
		}
		reimb, err := q.CreateExpenseReimbursement(ctx, dbgen.CreateExpenseReimbursementParams{
			TenantID: tenantID, CompanyID: companyID, ExpenseClaimID: claimID, PaymentMethod: paymentMethod,
			PaidAmount: claim.TotalApprovedAmount, PaymentReference: optText(paymentRef),
			PaidBy: uuid.NullUUID{UUID: actorID, Valid: actorID != uuid.Nil},
		})
		if err != nil {
			return err
		}
		if _, err := q.UpdateExpenseClaimStatus(ctx, dbgen.UpdateExpenseClaimStatusParams{
			ID: claimID, TenantID: tenantID, CompanyID: companyID, TotalApprovedAmount: claim.TotalApprovedAmount, Status: "reimbursed", PreviousStatus: "approved",
		}); err != nil {
			return err
		}
		out = reimb
		s.recordAudit(ctx, q, tenantID, companyID, actorID, "expense.claim.reimburse", "expense_reimbursement", reimb.ID, nil)
		return nil
	})
	return out, err
}
