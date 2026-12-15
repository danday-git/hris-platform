package advancedhr

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/danday-git/hris-platform/internal/db/gen"
	"github.com/danday-git/hris-platform/internal/infrastructure/database"
	"github.com/danday-git/hris-platform/internal/modules/iam/security"
	"github.com/danday-git/hris-platform/internal/modules/workflow"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

const (
	PermRecruitmentRead  = "recruitment:read"
	PermRecruitmentWrite = "recruitment:write"
	PermPerformanceRead  = "performance:read"
	PermPerformanceWrite = "performance:write"
	PermExpenseRead      = "expense:read"
	PermExpenseWrite     = "expense:write"
	PermExpenseApprove   = "expense:approve"
	PermDocumentsRead    = "documents:read"
	PermDocumentsWrite   = "documents:write"
	PermTrainingRead     = "training:read"
	PermTrainingWrite    = "training:write"
	PermReportsRead      = "reports:read"
)

var (
	ErrDuplicateApplication = errors.New("candidate already applied to this job opening")
	ErrExpenseLimitExceeded = errors.New("expense amount exceeds category maximum limit")
	ErrDuplicateExpense     = errors.New("duplicate expense claim item detected")
	ErrConfidentialFeedback = errors.New("unauthorized access to confidential feedback")
	ErrInvalidTransition    = errors.New("invalid state transition")
)

type Service struct {
	Workflow *workflow.Service
	pg       *database.Postgres
	tx       *database.TxManager
	audit    *security.AuditLogger
}

func NewService(pg *database.Postgres, audit *security.AuditLogger) *Service {
	return &Service{pg: pg, tx: database.NewTxManager(pg.Pool), audit: audit}
}

func (s *Service) recordAudit(ctx context.Context, q *dbgen.Queries, tenantID, companyID, actorID uuid.UUID, action, entityType string, entityID uuid.UUID, meta map[string]any) {
	if s.audit == nil {
		return
	}
	var actorPtr *uuid.UUID
	if actorID != uuid.Nil {
		actorPtr = &actorID
	}
	s.audit.Record(ctx, q, security.AuditEvent{
		TenantID:      tenantID,
		CompanyID:     &companyID,
		ActorUserID:   actorPtr,
		Action:        action,
		EntityType:    entityType,
		EntityID:      &entityID,
		ChangedFields: meta,
	})
}

func numFromFloat(v float64) pgtype.Numeric {
	var n pgtype.Numeric
	_ = n.Scan(fmt.Sprintf("%.2f", v))
	return n
}

func optNum(v *float64) pgtype.Numeric {
	if v == nil {
		return pgtype.Numeric{}
	}
	return numFromFloat(*v)
}

func optText(s string) pgtype.Text {
	if strings.TrimSpace(s) == "" {
		return pgtype.Text{}
	}
	return pgtype.Text{String: s, Valid: true}
}

func optDate(t *time.Time) pgtype.Date {
	if t == nil {
		return pgtype.Date{}
	}
	return pgtype.Date{Time: *t, Valid: true}
}

func optTS(t *time.Time) pgtype.Timestamptz {
	if t == nil {
		return pgtype.Timestamptz{}
	}
	return pgtype.Timestamptz{Time: *t, Valid: true}
}

func toFloat(n pgtype.Numeric) float64 {
	if !n.Valid {
		return 0
	}
	f, err := n.Float64Value()
	if err != nil {
		return 0
	}
	return f.Float64
}

// ======================== A. RECRUITMENT ========================

type CreateRequisitionInput struct {
	DepartmentID    uuid.UUID
	DesignationID   uuid.UUID
	RequestedBy     uuid.UUID
	RequisitionCode string
	Title           string
	Headcount       int32
	BudgetMin       *float64
	BudgetMax       *float64
	TargetHireDate  *time.Time
	Justification   string
}

func (s *Service) CreateRequisition(ctx context.Context, tenantID, companyID, actorID uuid.UUID, in CreateRequisitionInput) (dbgen.JobRequisition, error) {
	if in.Headcount <= 0 {
		in.Headcount = 1
	}
	var out dbgen.JobRequisition
	err := s.tx.WithinTransaction(ctx, func(ctx context.Context, q *dbgen.Queries) error {
		row, err := q.CreateJobRequisition(ctx, dbgen.CreateJobRequisitionParams{
			TenantID: tenantID, CompanyID: companyID, DepartmentID: in.DepartmentID, DesignationID: in.DesignationID,
			RequestedBy: in.RequestedBy, RequisitionCode: strings.TrimSpace(in.RequisitionCode), Title: strings.TrimSpace(in.Title),
			Headcount: in.Headcount, BudgetMin: optNum(in.BudgetMin), BudgetMax: optNum(in.BudgetMax),
			TargetHireDate: optDate(in.TargetHireDate), Justification: optText(in.Justification), Status: "approved",
			CreatedBy: uuid.NullUUID{UUID: actorID, Valid: actorID != uuid.Nil},
		})
		if err != nil {
			return err
		}
		out = row
		s.recordAudit(ctx, q, tenantID, companyID, actorID, "recruitment.requisition.create", "job_requisition", row.ID, nil)
		return nil
	})
	return out, err
}

func (s *Service) ListRequisitions(ctx context.Context, tenantID, companyID uuid.UUID, limit, offset int32) ([]dbgen.JobRequisition, error) {
	if limit <= 0 || limit > 100 {
		limit = 50
	}
	return dbgen.New(s.pg.Pool).ListJobRequisitions(ctx, dbgen.ListJobRequisitionsParams{TenantID: tenantID, CompanyID: companyID, Limit: limit, Offset: offset})
}

type CreateOpeningInput struct {
	RequisitionID *uuid.UUID
	DepartmentID  uuid.UUID
	DesignationID uuid.UUID
	BranchID      *uuid.UUID
	Title         string
	Description   string
	Headcount     int32
	ClosesAt      *time.Time
}

func (s *Service) CreateOpening(ctx context.Context, tenantID, companyID, actorID uuid.UUID, in CreateOpeningInput) (dbgen.JobOpening, error) {
	if in.Headcount <= 0 {
		in.Headcount = 1
	}
	var reqID, brID uuid.NullUUID
	if in.RequisitionID != nil {
		reqID = uuid.NullUUID{UUID: *in.RequisitionID, Valid: true}
	}
	if in.BranchID != nil {
		brID = uuid.NullUUID{UUID: *in.BranchID, Valid: true}
	}
	return dbgen.New(s.pg.Pool).CreateJobOpening(ctx, dbgen.CreateJobOpeningParams{
		TenantID: tenantID, CompanyID: companyID, JobRequisitionID: reqID, DepartmentID: in.DepartmentID,
		DesignationID: in.DesignationID, BranchID: brID, Title: strings.TrimSpace(in.Title),
		Description: optText(in.Description), Headcount: in.Headcount, Status: "open",
		ClosesAt: optDate(in.ClosesAt), CreatedBy: uuid.NullUUID{UUID: actorID, Valid: actorID != uuid.Nil},
	})
}

func (s *Service) ListOpenings(ctx context.Context, tenantID, companyID uuid.UUID, limit, offset int32) ([]dbgen.JobOpening, error) {
	if limit <= 0 || limit > 100 {
		limit = 50
	}
	return dbgen.New(s.pg.Pool).ListJobOpenings(ctx, dbgen.ListJobOpeningsParams{TenantID: tenantID, CompanyID: companyID, Limit: limit, Offset: offset})
}

type CreateCandidateInput struct {
	FullName        string
	Email           string
	Phone           string
	CurrentCompany  string
	CurrentTitle    string
	YearsExperience *float64
	Source          string
}

func (s *Service) CreateCandidate(ctx context.Context, tenantID uuid.UUID, in CreateCandidateInput) (dbgen.CandidateProfile, error) {
	return dbgen.New(s.pg.Pool).CreateCandidateProfile(ctx, dbgen.CreateCandidateProfileParams{
		TenantID: tenantID, FullName: strings.TrimSpace(in.FullName), Email: strings.ToLower(strings.TrimSpace(in.Email)),
		Phone: optText(in.Phone), CurrentCompany: optText(in.CurrentCompany), CurrentTitle: optText(in.CurrentTitle),
		YearsExperience: optNum(in.YearsExperience), Source: optText(in.Source),
	})
}

func (s *Service) ApplyToOpening(ctx context.Context, tenantID, companyID, openingID, candidateID, actorID uuid.UUID, fullName, email string) (dbgen.JobApplicant, error) {
	var out dbgen.JobApplicant
	err := s.tx.WithinTransaction(ctx, func(ctx context.Context, q *dbgen.Queries) error {
		if candidateID == uuid.Nil {
			candidate, err := q.CreateCandidateProfile(ctx, dbgen.CreateCandidateProfileParams{TenantID: tenantID, FullName: strings.TrimSpace(fullName), Email: strings.ToLower(strings.TrimSpace(email))})
			if err != nil {
				if strings.Contains(err.Error(), "23505") {
					return ErrDuplicateApplication
				}
				return err
			}
			candidateID = candidate.ID
		}
		row, err := q.CreateJobApplicant(ctx, dbgen.CreateJobApplicantParams{
			TenantID: tenantID, CompanyID: companyID, JobOpeningID: openingID, CandidateProfileID: candidateID,
		})
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrInvalidTransition
		}
		if err != nil {
			if strings.Contains(err.Error(), "duplicate key") || strings.Contains(err.Error(), "23505") {
				return ErrDuplicateApplication
			}
			return err
		}
		out = row
		s.recordAudit(ctx, q, tenantID, companyID, actorID, "recruitment.applicant.create", "job_applicant", row.ID, nil)
		return nil
	})
	return out, err
}

func (s *Service) TransitionApplicantStage(ctx context.Context, tenantID, companyID, applicantID, actorID uuid.UUID, stage string, rating *float64) (dbgen.JobApplicant, error) {
	var out dbgen.JobApplicant
	err := s.tx.WithinTransaction(ctx, func(ctx context.Context, q *dbgen.Queries) error {
		row, err := q.UpdateJobApplicantStage(ctx, dbgen.UpdateJobApplicantStageParams{
			ID: applicantID, TenantID: tenantID, CompanyID: companyID, Stage: stage, OverallRating: optNum(rating),
		})
		if err != nil {
			return err
		}
		out = row
		s.recordAudit(ctx, q, tenantID, companyID, actorID, "recruitment.applicant.stage", "job_applicant", row.ID, map[string]any{"stage": stage})
		return nil
	})
	return out, err
}

func (s *Service) ListApplicants(ctx context.Context, tenantID, companyID uuid.UUID, openingID *uuid.UUID, maskPII bool, limit, offset int32) ([]dbgen.ListJobApplicantsRow, error) {
	if limit <= 0 || limit > 100 {
		limit = 50
	}
	var oid uuid.NullUUID
	if openingID != nil {
		oid = uuid.NullUUID{UUID: *openingID, Valid: true}
	}
	rows, err := dbgen.New(s.pg.Pool).ListJobApplicants(ctx, dbgen.ListJobApplicantsParams{
		TenantID: tenantID, CompanyID: companyID, JobOpeningID: oid, Limit: limit, Offset: offset,
	})
	if err != nil {
		return nil, err
	}
	if maskPII {
		for i := range rows {
			rows[i].CandidateEmail = "***@***"
			if rows[i].CandidatePhone.Valid {
				rows[i].CandidatePhone = pgtype.Text{String: "***", Valid: true}
			}
		}
	}
	return rows, nil
}

type ScheduleInterviewInput struct {
	ApplicantID   uuid.UUID
	RoundNumber   int16
	InterviewType string
	StartAt       time.Time
	EndAt         time.Time
	Location      string
}

func (s *Service) ScheduleInterview(ctx context.Context, tenantID, companyID, actorID uuid.UUID, in ScheduleInterviewInput) (dbgen.Interview, error) {
	if in.RoundNumber <= 0 {
		in.RoundNumber = 1
	}
	return dbgen.New(s.pg.Pool).CreateInterview(ctx, dbgen.CreateInterviewParams{
		TenantID: tenantID, CompanyID: companyID, JobApplicantID: in.ApplicantID, RoundNumber: in.RoundNumber,
		InterviewType: in.InterviewType, ScheduledStartAt: in.StartAt,
		ScheduledEndAt: in.EndAt, LocationOrLink: optText(in.Location),
		CreatedBy: uuid.NullUUID{UUID: actorID, Valid: actorID != uuid.Nil},
	})
}

func (s *Service) SubmitInterviewFeedback(ctx context.Context, tenantID, interviewID, interviewerID uuid.UUID, score float64, recommendation, strengths, concerns string) (dbgen.InterviewFeedback, error) {
	return dbgen.New(s.pg.Pool).CreateInterviewFeedback(ctx, dbgen.CreateInterviewFeedbackParams{
		TenantID: tenantID, InterviewID: interviewID, InterviewerID: interviewerID,
		Score: numFromFloat(score), Recommendation: recommendation, Strengths: optText(strengths), Concerns: optText(concerns),
	})
}

type CreateOfferInput struct {
	ApplicantID      uuid.UUID
	OfferNumber      string
	DesignationID    uuid.UUID
	DepartmentID     uuid.UUID
	BaseSalary       float64
	ProposedJoinDate time.Time
	ExpiresAt        *time.Time
}

func (s *Service) CreateOffer(ctx context.Context, tenantID, companyID, actorID uuid.UUID, in CreateOfferInput) (dbgen.JobOffer, error) {
	return dbgen.New(s.pg.Pool).CreateJobOffer(ctx, dbgen.CreateJobOfferParams{
		TenantID: tenantID, CompanyID: companyID, JobApplicantID: in.ApplicantID, OfferNumber: strings.TrimSpace(in.OfferNumber),
		OfferedDesignationID: in.DesignationID, OfferedDepartmentID: in.DepartmentID,
		OfferedBaseSalary: numFromFloat(in.BaseSalary), Currency: "IDR",
		ProposedJoinDate: pgtype.Date{Time: in.ProposedJoinDate, Valid: true}, ExpiresAt: optTS(in.ExpiresAt),
		CreatedBy: uuid.NullUUID{UUID: actorID, Valid: actorID != uuid.Nil},
	})
}

// ConvertOfferToEmployee links Recruitment -> Employee Management lifecycle in one transaction.
func (s *Service) ConvertOfferToEmployee(ctx context.Context, tenantID, companyID, offerID, actorID uuid.UUID, employeeNumber string) (uuid.UUID, error) {
	var empID uuid.UUID
	err := s.tx.WithinTransaction(ctx, func(ctx context.Context, q *dbgen.Queries) error {
		offer, err := q.GetJobOffer(ctx, dbgen.GetJobOfferParams{ID: offerID, TenantID: tenantID, CompanyID: companyID})
		if err != nil {
			return err
		}
		if offer.ConvertedEmployeeID.Valid || (offer.Status != "sent" && offer.Status != "accepted") || strings.TrimSpace(employeeNumber) == "" {
			return ErrInvalidTransition
		}
		app, err := q.GetJobApplicant(ctx, dbgen.GetJobApplicantParams{ID: offer.JobApplicantID, TenantID: tenantID, CompanyID: companyID})
		if err != nil {
			return err
		}
		cand, err := q.GetCandidateProfile(ctx, dbgen.GetCandidateProfileParams{ID: app.CandidateProfileID, TenantID: tenantID})
		if err != nil {
			return err
		}
		parts := strings.SplitN(strings.TrimSpace(cand.FullName), " ", 2)
		first, last := parts[0], "-"
		if len(parts) == 2 {
			last = parts[1]
		}
		tx, ok := database.TxFromContext(ctx)
		if !ok {
			return ErrInvalidTransition
		}
		err = tx.QueryRow(ctx, `
			INSERT INTO employees (tenant_id, company_id, department_id, designation_id, employee_number, first_name, last_name, work_email, hire_date, status, created_by)
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,'onboarding',$10) RETURNING id`,
			tenantID, companyID, offer.OfferedDepartmentID, offer.OfferedDesignationID,
			strings.TrimSpace(employeeNumber), first, last, cand.Email, offer.ProposedJoinDate.Time, actorID,
		).Scan(&empID)
		if err != nil {
			return err
		}
		if _, err := q.MarkJobOfferConverted(ctx, dbgen.MarkJobOfferConvertedParams{
			ID: offerID, TenantID: tenantID, CompanyID: companyID, ConvertedEmployeeID: uuid.NullUUID{UUID: empID, Valid: true},
		}); err != nil {
			return err
		}
		if _, err := q.UpdateJobApplicantStage(ctx, dbgen.UpdateJobApplicantStageParams{
			ID: app.ID, TenantID: tenantID, CompanyID: companyID, Stage: "hired",
		}); err != nil {
			return err
		}
		s.recordAudit(ctx, q, tenantID, companyID, actorID, "recruitment.offer.convert_employee", "job_offer", offerID, map[string]any{"employee_id": empID.String()})
		return nil
	})
	return empID, err
}
