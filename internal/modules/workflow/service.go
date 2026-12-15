package workflow

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	dbgen "github.com/danday-git/hris-platform/internal/db/gen"
	"github.com/danday-git/hris-platform/internal/infrastructure/database"
	"github.com/danday-git/hris-platform/internal/modules/iam"
	"github.com/danday-git/hris-platform/internal/modules/iam/security"
	"github.com/danday-git/hris-platform/internal/modules/notification"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
)

const (
	PermWorkflowRead  = "workflow:read"
	PermWorkflowWrite = "workflow:write"
	PermApprovalAct   = "approval:act"
)

var (
	ErrNotFound       = errors.New("workflow record not found")
	ErrUnauthorized   = errors.New("not authorized to act on this approval")
	ErrAlreadyDecided = errors.New("approval or workflow instance is already finalized")
	ErrInvalidInput   = errors.New("invalid workflow input")
	ErrConflict       = errors.New("workflow conflict")
)

type Service struct {
	pg         *database.Postgres
	queries    *dbgen.Queries
	tx         *database.TxManager
	audit      *security.AuditLogger
	notify     *notification.Service
	OnDecision func(context.Context, dbgen.WorkflowInstance, uuid.UUID) error
}

func NewService(pg *database.Postgres, audit *security.AuditLogger, notify *notification.Service) *Service {
	return &Service{
		pg:      pg,
		queries: dbgen.New(pg.Pool),
		tx:      database.NewTxManager(pg.Pool),
		audit:   audit,
		notify:  notify,
	}
}

// --- Workflow Definitions, Versions & Publishing ---

type ConditionInput struct {
	FieldName       string `json:"field_name" validate:"required,min=1,max=80"`
	Operator        string `json:"operator" validate:"required,oneof=eq neq gt gte lt lte in"`
	ComparisonValue string `json:"comparison_value" validate:"required"`
}

type StepInput struct {
	StepOrder      int16            `json:"step_order" validate:"required,gte=1"`
	Name           string           `json:"name" validate:"required,min=2,max=120"`
	ApproverType   string           `json:"approver_type" validate:"required,oneof=direct_manager role specific_user"`
	ApproverRoleID *uuid.UUID       `json:"approver_role_id"`
	ApproverUserID *uuid.UUID       `json:"approver_user_id"`
	ApprovalMode   string           `json:"approval_mode" validate:"omitempty,oneof=any all"`
	SLAHours       *int32           `json:"sla_hours"`
	Conditions     []ConditionInput `json:"conditions"`
}

type CreateWorkflowInput struct {
	Code       string      `json:"code" validate:"required,min=2,max=64"`
	Name       string      `json:"name" validate:"required,min=2,max=150"`
	EntityType string      `json:"entity_type" validate:"required,oneof=leave_application attendance_correction expense_claim"`
	Steps      []StepInput `json:"steps" validate:"required,min=1,dive"`
}

type WorkflowWithVersion struct {
	Workflow dbgen.Workflow        `json:"workflow"`
	Version  dbgen.WorkflowVersion `json:"version"`
	Steps    []dbgen.WorkflowStep  `json:"steps"`
}

func (s *Service) ListWorkflows(ctx context.Context, tenantID, companyID uuid.UUID) ([]dbgen.Workflow, error) {
	return s.queries.ListWorkflowsByCompany(ctx, dbgen.ListWorkflowsByCompanyParams{TenantID: tenantID, CompanyID: companyID})
}

func connected(entity string) bool {
	return entity == "leave_application" || entity == "attendance_correction" || entity == "expense_claim"
}

func (s *Service) CreateWorkflow(ctx context.Context, tenantID, companyID, actorID uuid.UUID, in CreateWorkflowInput) (WorkflowWithVersion, error) {
	if !connected(in.EntityType) || len(in.Steps) == 0 {
		return WorkflowWithVersion{}, ErrInvalidInput
	}
	var out WorkflowWithVersion
	err := s.tx.WithinTransaction(ctx, func(txCtx context.Context, q *dbgen.Queries) error {
		wf, err := q.CreateWorkflow(txCtx, dbgen.CreateWorkflowParams{
			TenantID: tenantID, CompanyID: companyID, Upper: strings.TrimSpace(in.Code),
			Name: strings.TrimSpace(in.Name), EntityType: in.EntityType, IsActive: true,
			CreatedBy: uuid.NullUUID{UUID: actorID, Valid: true},
		})
		if err != nil {
			return mapPGErr(err)
		}
		ver, steps, err := createVersionWithStepsTx(txCtx, q, tenantID, wf.ID, actorID, in.Steps)
		if err != nil {
			return err
		}
		out = WorkflowWithVersion{Workflow: wf, Version: ver, Steps: steps}
		return nil
	})
	return out, err
}

func (s *Service) CreateWorkflowVersion(ctx context.Context, tenantID, companyID, workflowID, actorID uuid.UUID, steps []StepInput) (WorkflowWithVersion, error) {
	if len(steps) == 0 {
		return WorkflowWithVersion{}, ErrInvalidInput
	}
	var out WorkflowWithVersion
	err := s.tx.WithinTransaction(ctx, func(txCtx context.Context, q *dbgen.Queries) error {
		wf, err := q.GetWorkflowByID(txCtx, dbgen.GetWorkflowByIDParams{ID: workflowID, TenantID: tenantID, CompanyID: companyID})
		if err != nil {
			return ErrNotFound
		}
		if !connected(wf.EntityType) {
			return ErrInvalidInput
		}
		ver, createdSteps, err := createVersionWithStepsTx(txCtx, q, tenantID, wf.ID, actorID, steps)
		if err != nil {
			return err
		}
		out = WorkflowWithVersion{Workflow: wf, Version: ver, Steps: createdSteps}
		return nil
	})
	return out, err
}

func createVersionWithStepsTx(ctx context.Context, q *dbgen.Queries, tenantID, workflowID, actorID uuid.UUID, steps []StepInput) (dbgen.WorkflowVersion, []dbgen.WorkflowStep, error) {
	nextNum, err := q.NextWorkflowVersionNumber(ctx, dbgen.NextWorkflowVersionNumberParams{TenantID: tenantID, WorkflowID: workflowID})
	if err != nil {
		return dbgen.WorkflowVersion{}, nil, err
	}
	ver, err := q.CreateWorkflowVersion(ctx, dbgen.CreateWorkflowVersionParams{
		TenantID: tenantID, WorkflowID: workflowID, VersionNumber: nextNum,
		CreatedBy: uuid.NullUUID{UUID: actorID, Valid: true},
	})
	if err != nil {
		return dbgen.WorkflowVersion{}, nil, mapPGErr(err)
	}
	createdSteps := make([]dbgen.WorkflowStep, 0, len(steps))
	for _, st := range steps {
		if st.ApproverType != "direct_manager" &&
			!(st.ApproverType == "role" && st.ApproverRoleID != nil && *st.ApproverRoleID != uuid.Nil) &&
			!(st.ApproverType == "specific_user" && st.ApproverUserID != nil && *st.ApproverUserID != uuid.Nil) {
			return dbgen.WorkflowVersion{}, nil, ErrInvalidInput
		}
		mode := st.ApprovalMode
		if mode == "" {
			mode = "any"
		}
		var sla pgtype.Int4
		if st.SLAHours != nil && *st.SLAHours > 0 {
			sla = pgtype.Int4{Int32: *st.SLAHours, Valid: true}
		}
		stepRow, err := q.CreateWorkflowStep(ctx, dbgen.CreateWorkflowStepParams{
			TenantID: tenantID, WorkflowVersionID: ver.ID, StepOrder: st.StepOrder, Name: st.Name,
			ApproverType: st.ApproverType, ApproverRoleID: optUUID(st.ApproverRoleID),
			ApproverUserID: optUUID(st.ApproverUserID), ApprovalMode: mode, SlaHours: sla,
		})
		if err != nil {
			return dbgen.WorkflowVersion{}, nil, mapPGErr(err)
		}
		for _, cond := range st.Conditions {
			if _, err := q.CreateWorkflowCondition(ctx, dbgen.CreateWorkflowConditionParams{
				TenantID: tenantID, WorkflowVersionID: ver.ID, WorkflowStepID: uuid.NullUUID{UUID: stepRow.ID, Valid: true},
				FieldName: cond.FieldName, Operator: cond.Operator, ComparisonValue: cond.ComparisonValue,
			}); err != nil {
				return dbgen.WorkflowVersion{}, nil, mapPGErr(err)
			}
		}
		createdSteps = append(createdSteps, stepRow)
	}
	return ver, createdSteps, nil
}

func (s *Service) PublishWorkflow(ctx context.Context, tenantID, companyID, workflowID, actorID uuid.UUID) (dbgen.WorkflowVersion, error) {
	var published dbgen.WorkflowVersion
	err := s.tx.WithinTransaction(ctx, func(txCtx context.Context, q *dbgen.Queries) error {
		wf, err := q.GetWorkflowByID(txCtx, dbgen.GetWorkflowByIDParams{ID: workflowID, TenantID: tenantID, CompanyID: companyID})
		if err != nil {
			return ErrNotFound
		}
		if !connected(wf.EntityType) {
			return ErrInvalidInput
		}
		latest, err := q.GetLatestWorkflowVersion(txCtx, dbgen.GetLatestWorkflowVersionParams{TenantID: tenantID, WorkflowID: workflowID})
		if err != nil {
			return ErrNotFound
		}
		steps, err := q.ListWorkflowStepsByVersion(txCtx, dbgen.ListWorkflowStepsByVersionParams{TenantID: tenantID, WorkflowVersionID: latest.ID})
		if err != nil {
			return err
		}
		if len(steps) == 0 {
			return ErrInvalidInput
		}
		for _, step := range steps {
			if step.ApproverType == "department_head" {
				return ErrInvalidInput
			}
		}
		if err := q.UnpublishWorkflowVersions(txCtx, dbgen.UnpublishWorkflowVersionsParams{TenantID: tenantID, WorkflowID: workflowID}); err != nil {
			return err
		}
		published, err = q.PublishWorkflowVersion(txCtx, dbgen.PublishWorkflowVersionParams{ID: latest.ID, TenantID: tenantID})
		return err
	})
	if err == nil {
		s.audit.Record(ctx, nil, security.AuditEvent{
			TenantID: tenantID, CompanyID: &companyID, ActorUserID: &actorID,
			Action: "workflow.publish", EntityType: "workflow", EntityID: &workflowID,
			ChangedFields: map[string]any{"version_id": published.ID, "version_number": published.VersionNumber},
		})
	}
	return published, err
}

// --- Delegations ---

type CreateDelegationInput struct {
	DelegatorUserID uuid.UUID `json:"delegator_user_id" validate:"required"`
	DelegateUserID  uuid.UUID `json:"delegate_user_id" validate:"required"`
	EntityType      *string   `json:"entity_type"`
	EffectiveFrom   time.Time `json:"effective_from" validate:"required"`
	EffectiveTo     time.Time `json:"effective_to" validate:"required"`
	Reason          *string   `json:"reason"`
}

func (s *Service) CreateDelegation(ctx context.Context, tenantID, companyID, actorID uuid.UUID, in CreateDelegationInput) (dbgen.WorkflowDelegation, error) {
	if in.DelegatorUserID == in.DelegateUserID || !in.EffectiveTo.After(in.EffectiveFrom) {
		return dbgen.WorkflowDelegation{}, ErrInvalidInput
	}
	row, err := s.queries.CreateWorkflowDelegation(ctx, dbgen.CreateWorkflowDelegationParams{
		TenantID: tenantID, CompanyID: companyID, DelegatorUserID: in.DelegatorUserID, DelegateUserID: in.DelegateUserID,
		EntityType: optText(in.EntityType), EffectiveFrom: in.EffectiveFrom, EffectiveTo: in.EffectiveTo, IsActive: true,
		Reason: optText(in.Reason), CreatedBy: uuid.NullUUID{UUID: actorID, Valid: true},
	})
	return row, mapPGErr(err)
}

// --- Instance Execution, Conditional Routing, Sequential/Parallel & Concurrency-Safe Approvals ---

type StartInstanceInput struct {
	EntityType      string
	EntityID        uuid.UUID
	RequesterUserID uuid.UUID
	Payload         map[string]any
}

type StartInstanceResult struct {
	Instance  dbgen.WorkflowInstance   `json:"instance"`
	Approvals []dbgen.WorkflowApproval `json:"approvals"`
}

func (s *Service) StartInstance(ctx context.Context, tenantID, companyID uuid.UUID, in StartInstanceInput) (StartInstanceResult, error) {
	var res StartInstanceResult
	var notifyUsers []uuid.UUID

	err := s.tx.WithinTransaction(ctx, func(txCtx context.Context, q *dbgen.Queries) error {
		ver, err := q.GetLatestPublishedWorkflowVersion(txCtx, dbgen.GetLatestPublishedWorkflowVersionParams{
			TenantID: tenantID, CompanyID: companyID, EntityType: in.EntityType,
		})
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return ErrNotFound
			}
			return err
		}
		steps, err := q.ListWorkflowStepsByVersion(txCtx, dbgen.ListWorkflowStepsByVersionParams{TenantID: tenantID, WorkflowVersionID: ver.ID})
		if err != nil || len(steps) == 0 {
			return ErrNotFound
		}
		conds, err := q.ListWorkflowConditionsByVersion(txCtx, dbgen.ListWorkflowConditionsByVersionParams{TenantID: tenantID, WorkflowVersionID: ver.ID})
		if err != nil {
			return err
		}
		matchingSteps := filterStepsByConditions(steps, conds, in.Payload)
		if len(matchingSteps) == 0 {
			return fmt.Errorf("%w: no workflow step matched submission conditions", ErrInvalidInput)
		}

		firstStep := matchingSteps[0]
		inst, err := q.CreateWorkflowInstance(txCtx, dbgen.CreateWorkflowInstanceParams{
			TenantID: tenantID, CompanyID: companyID, WorkflowVersionID: ver.ID,
			EntityType: in.EntityType, EntityID: in.EntityID, RequesterUserID: in.RequesterUserID,
			CurrentStepOrder: firstStep.StepOrder,
		})
		if err != nil {
			return mapPGErr(err)
		}
		approvals, err := assignStepApprovalsTx(txCtx, q, tenantID, companyID, inst, firstStep)
		if err != nil {
			return err
		}
		if _, err := q.InsertWorkflowHistory(txCtx, dbgen.InsertWorkflowHistoryParams{
			TenantID: tenantID, WorkflowInstanceID: inst.ID, ActorUserID: uuid.NullUUID{UUID: in.RequesterUserID, Valid: true},
			Action: "submitted", ToStatus: "pending", Comment: pgtype.Text{String: "Workflow instance started", Valid: true},
		}); err != nil {
			return err
		}
		for _, a := range approvals {
			notifyUsers = append(notifyUsers, a.AssignedApproverID)
		}
		res = StartInstanceResult{Instance: inst, Approvals: approvals}
		return nil
	})
	if err != nil {
		return StartInstanceResult{}, err
	}
	if s.notify != nil {
		for _, uid := range notifyUsers {
			results := s.notify.Dispatch(ctx, notification.DispatchInput{
				TenantID: tenantID, CompanyID: &companyID, UserID: uid,
				EventCode:  "WORKFLOW_APPROVAL_REQUIRED",
				Title:      "Approval required: " + in.EntityType,
				Body:       fmt.Sprintf("A %s request requires your approval.", in.EntityType),
				EntityType: in.EntityType, EntityID: &in.EntityID,
			})
			for _, r := range results {
				if r.Err != nil {
					return StartInstanceResult{}, r.Err
				}
			}
		}
	}
	return res, nil
}

func (s *Service) ListInbox(ctx context.Context, tenantID, companyID, userID uuid.UUID) ([]dbgen.ListApprovalInboxRow, error) {
	return s.queries.ListApprovalInbox(ctx, dbgen.ListApprovalInboxParams{
		VisibleIds: iam.VisibleIDs(ctx),
		TenantID:   tenantID, CompanyID: companyID, AssignedApproverID: userID,
	})
}

func checkApprovalScope(ctx context.Context, q *dbgen.Queries, appr dbgen.WorkflowApproval, companyID uuid.UUID, ids []uuid.UUID) error {
	if ids == nil {
		return nil
	}
	items, err := q.ListApprovalInbox(ctx, dbgen.ListApprovalInboxParams{
		TenantID: appr.TenantID, CompanyID: companyID, AssignedApproverID: appr.AssignedApproverID,
		ApprovalID: uuid.NullUUID{UUID: appr.ID, Valid: true}, VisibleIds: ids,
	})
	if err != nil {
		return err
	}
	if len(items) != 1 {
		return ErrUnauthorized
	}
	return nil
}

func (s *Service) ListHistories(ctx context.Context, tenantID, instanceID uuid.UUID) ([]dbgen.WorkflowHistory, error) {
	return s.queries.ListWorkflowHistories(ctx, dbgen.ListWorkflowHistoriesParams{
		TenantID: tenantID, WorkflowInstanceID: instanceID,
	})
}

func (s *Service) DecideApproval(ctx context.Context, tenantID, companyID, approvalID, actorID uuid.UUID, decision, comment string, payload map[string]any) (dbgen.WorkflowInstance, error) {
	if decision != "approved" && decision != "rejected" {
		return dbgen.WorkflowInstance{}, ErrInvalidInput
	}
	var updatedInst dbgen.WorkflowInstance
	var notifyNext []uuid.UUID
	var notifyRequester bool

	err := s.tx.WithinTransaction(ctx, func(txCtx context.Context, q *dbgen.Queries) error {
		// Lock approval row first, then workflow instance row to serialize concurrent attempts safely.
		appr, err := q.GetWorkflowApprovalForUpdate(txCtx, dbgen.GetWorkflowApprovalForUpdateParams{ID: approvalID, TenantID: tenantID})
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return ErrNotFound
			}
			return err
		}
		inst, err := q.GetWorkflowInstanceForUpdate(txCtx, dbgen.GetWorkflowInstanceForUpdateParams{
			ID: appr.WorkflowInstanceID, TenantID: tenantID, CompanyID: companyID,
		})
		if err != nil {
			return ErrNotFound
		}
		if appr.AssignedApproverID != actorID || inst.RequesterUserID == actorID {
			return ErrUnauthorized
		}
		if err := checkApprovalScope(txCtx, q, appr, companyID, iam.VisibleIDs(txCtx)); err != nil {
			return err
		}
		if s.OnDecision != nil {
			payload = map[string]any{}
			if inst.EntityType == "leave_application" {
				app, err := q.GetLeaveApplicationByID(txCtx, dbgen.GetLeaveApplicationByIDParams{ID: inst.EntityID, TenantID: tenantID, CompanyID: companyID})
				if err != nil || !app.WorkflowInstanceID.Valid || app.WorkflowInstanceID.UUID != inst.ID {
					return ErrConflict
				}
				days, err := app.TotalDays.Float64Value()
				if err != nil {
					return err
				}
				payload["days"] = days.Float64
			}
			if inst.EntityType == "expense_claim" {
				claim, err := q.GetExpenseClaim(txCtx, dbgen.GetExpenseClaimParams{ID: inst.EntityID, TenantID: tenantID, CompanyID: companyID})
				if err != nil || !claim.WorkflowInstanceID.Valid || claim.WorkflowInstanceID.UUID != inst.ID || claim.Status != "submitted" {
					return ErrConflict
				}
				total, err := claim.TotalClaimedAmount.Float64Value()
				if err != nil {
					return err
				}
				payload["amount"] = total.Float64
			}
		}
		if appr.Decision != "pending" || inst.Status != "pending" {
			return ErrAlreadyDecided
		}
		if _, err := q.DecideWorkflowApproval(txCtx, dbgen.DecideWorkflowApprovalParams{
			ID: approvalID, TenantID: tenantID, Decision: decision,
			ActedByUserID: uuid.NullUUID{UUID: actorID, Valid: true},
			Comment:       pgtype.Text{String: comment, Valid: comment != ""},
		}); err != nil {
			return ErrAlreadyDecided
		}

		if decision == "rejected" {
			_ = q.SkipRemainingStepApprovals(txCtx, dbgen.SkipRemainingStepApprovalsParams{
				TenantID: tenantID, WorkflowInstanceID: inst.ID, StepOrder: appr.StepOrder, ID: approvalID,
			})
			updatedInst, err = q.UpdateWorkflowInstanceState(txCtx, dbgen.UpdateWorkflowInstanceStateParams{
				ID: inst.ID, TenantID: tenantID, CompanyID: companyID, CurrentStepOrder: inst.CurrentStepOrder, Status: "rejected",
			})
			if err != nil {
				return err
			}
			_, err = q.InsertWorkflowHistory(txCtx, dbgen.InsertWorkflowHistoryParams{
				TenantID: tenantID, WorkflowInstanceID: inst.ID, ActorUserID: uuid.NullUUID{UUID: actorID, Valid: true},
				DelegationID: appr.DelegationID, Action: "rejected", FromStatus: pgtype.Text{String: "pending", Valid: true},
				ToStatus: "rejected", Comment: pgtype.Text{String: comment, Valid: comment != ""},
			})
			notifyRequester = true
			if err == nil && s.OnDecision != nil {
				return s.OnDecision(txCtx, updatedInst, actorID)
			}
			return err
		}

		// Decision == "approved": evaluate step completion for 'any' vs 'all' (parallel) modes.
		steps, err := q.ListWorkflowStepsByVersion(txCtx, dbgen.ListWorkflowStepsByVersionParams{TenantID: tenantID, WorkflowVersionID: inst.WorkflowVersionID})
		if err != nil {
			return err
		}
		conds, err := q.ListWorkflowConditionsByVersion(txCtx, dbgen.ListWorkflowConditionsByVersionParams{TenantID: tenantID, WorkflowVersionID: inst.WorkflowVersionID})
		if err != nil {
			return err
		}
		var currentStep dbgen.WorkflowStep
		for _, st := range steps {
			if st.ID == appr.WorkflowStepID {
				currentStep = st
				break
			}
		}

		stepCompleted := true
		if currentStep.ApprovalMode == "all" {
			stepApprs, err := q.ListStepApprovals(txCtx, dbgen.ListStepApprovalsParams{
				TenantID: tenantID, WorkflowInstanceID: inst.ID, StepOrder: appr.StepOrder,
			})
			if err != nil {
				return err
			}
			for _, sa := range stepApprs {
				if sa.Decision != "approved" {
					stepCompleted = false
					break
				}
			}
		} else {
			_ = q.SkipRemainingStepApprovals(txCtx, dbgen.SkipRemainingStepApprovalsParams{
				TenantID: tenantID, WorkflowInstanceID: inst.ID, StepOrder: appr.StepOrder, ID: approvalID,
			})
		}

		if !stepCompleted {
			updatedInst = inst
			_, err = q.InsertWorkflowHistory(txCtx, dbgen.InsertWorkflowHistoryParams{
				TenantID: tenantID, WorkflowInstanceID: inst.ID, ActorUserID: uuid.NullUUID{UUID: actorID, Valid: true},
				DelegationID: appr.DelegationID, Action: "approved", FromStatus: pgtype.Text{String: "pending", Valid: true},
				ToStatus: "pending", Comment: pgtype.Text{String: "Parallel step approval recorded", Valid: true},
			})
			return err
		}

		// Find next matching step in THIS instance's pinned workflow_version_id!
		var nextStep *dbgen.WorkflowStep
		matching := filterStepsByConditions(steps, conds, payload)
		for i := range matching {
			if matching[i].StepOrder > appr.StepOrder {
				nextStep = &matching[i]
				break
			}
		}

		if nextStep == nil {
			updatedInst, err = q.UpdateWorkflowInstanceState(txCtx, dbgen.UpdateWorkflowInstanceStateParams{
				ID: inst.ID, TenantID: tenantID, CompanyID: companyID, CurrentStepOrder: inst.CurrentStepOrder, Status: "approved",
			})
			if err != nil {
				return err
			}
			_, err = q.InsertWorkflowHistory(txCtx, dbgen.InsertWorkflowHistoryParams{
				TenantID: tenantID, WorkflowInstanceID: inst.ID, ActorUserID: uuid.NullUUID{UUID: actorID, Valid: true},
				DelegationID: appr.DelegationID, Action: "approved", FromStatus: pgtype.Text{String: "pending", Valid: true},
				ToStatus: "approved", Comment: pgtype.Text{String: comment, Valid: comment != ""},
			})
			notifyRequester = true
			if err == nil && s.OnDecision != nil {
				return s.OnDecision(txCtx, updatedInst, actorID)
			}
			return err
		}

		// Advance to next step and create approvals for it.
		updatedInst, err = q.UpdateWorkflowInstanceState(txCtx, dbgen.UpdateWorkflowInstanceStateParams{
			ID: inst.ID, TenantID: tenantID, CompanyID: companyID, CurrentStepOrder: nextStep.StepOrder, Status: "pending",
		})
		if err != nil {
			return err
		}
		nextApprs, err := assignStepApprovalsTx(txCtx, q, tenantID, companyID, updatedInst, *nextStep)
		if err != nil {
			return err
		}
		for _, na := range nextApprs {
			notifyNext = append(notifyNext, na.AssignedApproverID)
		}
		_, err = q.InsertWorkflowHistory(txCtx, dbgen.InsertWorkflowHistoryParams{
			TenantID: tenantID, WorkflowInstanceID: inst.ID, ActorUserID: uuid.NullUUID{UUID: actorID, Valid: true},
			DelegationID: appr.DelegationID, Action: "approved", FromStatus: pgtype.Text{String: "pending", Valid: true},
			ToStatus: "pending", Comment: pgtype.Text{String: "Advanced to step " + nextStep.Name, Valid: true},
		})
		return err
	})
	if err != nil {
		return dbgen.WorkflowInstance{}, err
	}

	if s.notify != nil {
		if notifyRequester {
			s.notify.Dispatch(ctx, notification.DispatchInput{
				TenantID: tenantID, CompanyID: &companyID, UserID: updatedInst.RequesterUserID,
				EventCode:  "WORKFLOW_COMPLETED",
				Title:      fmt.Sprintf("Request %s", updatedInst.Status),
				Body:       fmt.Sprintf("Your %s request was %s.", updatedInst.EntityType, updatedInst.Status),
				EntityType: updatedInst.EntityType, EntityID: &updatedInst.EntityID,
			})
		}
		for _, uid := range notifyNext {
			s.notify.Dispatch(ctx, notification.DispatchInput{
				TenantID: tenantID, CompanyID: &companyID, UserID: uid,
				EventCode:  "WORKFLOW_APPROVAL_REQUIRED",
				Title:      "Approval required: " + updatedInst.EntityType,
				Body:       fmt.Sprintf("Step %d for %s requires your approval.", updatedInst.CurrentStepOrder, updatedInst.EntityType),
				EntityType: updatedInst.EntityType, EntityID: &updatedInst.EntityID,
			})
		}
	}
	return updatedInst, nil
}

func (s *Service) DelegateApproval(ctx context.Context, tenantID, companyID, approvalID, actorID, delegateUserID uuid.UUID, reason string) (dbgen.WorkflowApproval, error) {
	if actorID == delegateUserID {
		return dbgen.WorkflowApproval{}, ErrInvalidInput
	}
	var updated dbgen.WorkflowApproval
	err := s.tx.WithinTransaction(ctx, func(txCtx context.Context, q *dbgen.Queries) error {
		appr, err := q.GetWorkflowApprovalForUpdate(txCtx, dbgen.GetWorkflowApprovalForUpdateParams{ID: approvalID, TenantID: tenantID})
		if err != nil {
			return ErrNotFound
		}
		if appr.AssignedApproverID != actorID {
			return ErrUnauthorized
		}
		if err := checkApprovalScope(txCtx, q, appr, companyID, iam.VisibleIDs(txCtx)); err != nil {
			return err
		}
		inst, err := q.GetWorkflowInstanceForUpdate(txCtx, dbgen.GetWorkflowInstanceForUpdateParams{ID: appr.WorkflowInstanceID, TenantID: tenantID, CompanyID: companyID})
		if err != nil || inst.Status != "pending" || inst.RequesterUserID == delegateUserID {
			return ErrUnauthorized
		}
		scopes, err := q.PermissionScopes(txCtx, dbgen.PermissionScopesParams{TenantID: tenantID, CompanyID: uuid.NullUUID{UUID: companyID, Valid: true}, UserID: delegateUserID, Code: PermApprovalAct})
		if err != nil || len(scopes) == 0 {
			return ErrUnauthorized
		}
		if !slices.Contains(scopes, "company") && !slices.Contains(scopes, "tenant") {
			ids, err := q.VisibleEmployees(txCtx, dbgen.VisibleEmployeesParams{
				TenantID: tenantID, CompanyID: companyID, UserID: uuid.NullUUID{UUID: delegateUserID, Valid: true},
				Department: slices.Contains(scopes, "department"), Branch: slices.Contains(scopes, "branch"),
			})
			if err != nil || len(ids) == 0 {
				return ErrUnauthorized
			}
			if err := checkApprovalScope(txCtx, q, appr, companyID, ids); err != nil {
				return err
			}
		}
		if appr.Decision != "pending" {
			return ErrAlreadyDecided
		}
		// Keep the audit link without enabling automatic forwarding for future requests.
		now := time.Now().UTC()
		del, err := q.CreateWorkflowDelegation(txCtx, dbgen.CreateWorkflowDelegationParams{
			TenantID: tenantID, CompanyID: companyID, DelegatorUserID: actorID, DelegateUserID: delegateUserID,
			IsActive: false, EntityType: pgtype.Text{String: inst.EntityType, Valid: true},
			EffectiveFrom: now, EffectiveTo: now.Add(time.Microsecond),
			Reason: pgtype.Text{String: reason, Valid: reason != ""}, CreatedBy: uuid.NullUUID{UUID: actorID, Valid: true},
		})
		if err != nil {
			return err
		}
		updated, err = q.ReassignWorkflowApproval(txCtx, dbgen.ReassignWorkflowApprovalParams{
			ID: approvalID, TenantID: tenantID, AssignedApproverID: delegateUserID,
			DelegationID: uuid.NullUUID{UUID: del.ID, Valid: true},
		})
		if err != nil {
			return err
		}
		_, err = q.InsertWorkflowHistory(txCtx, dbgen.InsertWorkflowHistoryParams{
			TenantID: tenantID, WorkflowInstanceID: appr.WorkflowInstanceID, ActorUserID: uuid.NullUUID{UUID: actorID, Valid: true},
			DelegationID: uuid.NullUUID{UUID: del.ID, Valid: true}, Action: "delegated",
			FromStatus: pgtype.Text{String: "pending", Valid: true}, ToStatus: "pending",
			Comment: pgtype.Text{String: reason, Valid: reason != ""},
		})
		return err
	})
	return updated, err
}

func filterStepsByConditions(steps []dbgen.WorkflowStep, conds []dbgen.WorkflowCondition, payload map[string]any) []dbgen.WorkflowStep {
	condByStep := make(map[uuid.UUID][]dbgen.WorkflowCondition)
	for _, c := range conds {
		if c.WorkflowStepID.Valid {
			condByStep[c.WorkflowStepID.UUID] = append(condByStep[c.WorkflowStepID.UUID], c)
		}
	}
	out := make([]dbgen.WorkflowStep, 0, len(steps))
	for _, st := range steps {
		if EvaluateConditions(condByStep[st.ID], payload) {
			out = append(out, st)
		}
	}
	return out
}

func assignStepApprovalsTx(ctx context.Context, q *dbgen.Queries, tenantID, companyID uuid.UUID, inst dbgen.WorkflowInstance, step dbgen.WorkflowStep) ([]dbgen.WorkflowApproval, error) {
	var approvers []uuid.UUID
	switch step.ApproverType {
	case "specific_user":
		if step.ApproverUserID.Valid {
			approvers = []uuid.UUID{step.ApproverUserID.UUID}
		}
	case "direct_manager":
		if mgrID, err := q.FindDirectManagerUserID(ctx, dbgen.FindDirectManagerUserIDParams{
			TenantID: tenantID, CompanyID: companyID, RequesterID: inst.RequesterUserID,
		}); err == nil {
			approvers = []uuid.UUID{mgrID}
		} else if !errors.Is(err, pgx.ErrNoRows) {
			return nil, err
		} else if step.ApproverUserID.Valid {
			approvers = []uuid.UUID{step.ApproverUserID.UUID}
		}
	case "role":
		if step.ApproverRoleID.Valid {
			ids, err := q.ListActiveRoleUserIDs(ctx, dbgen.ListActiveRoleUserIDsParams{
				TenantID: tenantID, RoleID: step.ApproverRoleID.UUID, CompanyID: uuid.NullUUID{UUID: companyID, Valid: true},
			})
			if err != nil {
				return nil, err
			}
			approvers = ids
		}
	}
	if len(approvers) == 0 {
		return nil, fmt.Errorf("%w: no active approver resolved for step %s", ErrInvalidInput, step.Name)
	}

	now := time.Now().UTC()
	created := make([]dbgen.WorkflowApproval, 0, len(approvers))
	for _, uid := range approvers {
		assignedID := uid
		var delID uuid.NullUUID
		if del, err := q.FindActiveDelegation(ctx, dbgen.FindActiveDelegationParams{
			TenantID: tenantID, CompanyID: companyID, DelegatorUserID: uid, EffectiveFrom: now,
			EntityType: pgtype.Text{String: inst.EntityType, Valid: true},
		}); err == nil {
			assignedID = del.DelegateUserID
			delID = uuid.NullUUID{UUID: del.ID, Valid: true}
		}
		row, err := q.CreateWorkflowApproval(ctx, dbgen.CreateWorkflowApprovalParams{
			TenantID: tenantID, WorkflowInstanceID: inst.ID, WorkflowStepID: step.ID,
			StepOrder: step.StepOrder, AssignedApproverID: assignedID, DelegationID: delID,
		})
		if err != nil {
			return nil, err
		}
		created = append(created, row)
	}
	return created, nil
}

func optUUID(v *uuid.UUID) uuid.NullUUID {
	if v == nil {
		return uuid.NullUUID{}
	}
	return uuid.NullUUID{UUID: *v, Valid: true}
}

func optText(v *string) pgtype.Text {
	if v == nil || strings.TrimSpace(*v) == "" {
		return pgtype.Text{}
	}
	return pgtype.Text{String: strings.TrimSpace(*v), Valid: true}
}

func mapPGErr(err error) error {
	if err == nil {
		return nil
	}
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		switch pgErr.Code {
		case "23505", "23P01":
			return fmt.Errorf("%w: %s", ErrConflict, pgErr.ConstraintName)
		case "23503", "23514":
			return fmt.Errorf("%w: %s", ErrInvalidInput, pgErr.ConstraintName)
		}
	}
	return err
}
