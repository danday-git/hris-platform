package advancedhr

import (
	"context"
	"strings"
	"time"

	"github.com/danday-git/hris-platform/internal/db/gen"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
)

// ======================== B. PERFORMANCE ========================

func (s *Service) CreatePerformanceCycle(ctx context.Context, tenantID, companyID, actorID uuid.UUID, code, name string, start, end time.Time) (dbgen.PerformanceCycle, error) {
	return dbgen.New(s.pg.Pool).CreatePerformanceCycle(ctx, dbgen.CreatePerformanceCycleParams{
		TenantID: tenantID, CompanyID: companyID, Code: strings.TrimSpace(code), Name: strings.TrimSpace(name),
		StartDate: pgtype.Date{Time: start, Valid: true}, EndDate: pgtype.Date{Time: end, Valid: true},
		Status: "active", CreatedBy: uuid.NullUUID{UUID: actorID, Valid: actorID != uuid.Nil},
	})
}

func (s *Service) ListPerformanceCycles(ctx context.Context, tenantID, companyID uuid.UUID, limit, offset int32) ([]dbgen.PerformanceCycle, error) {
	if limit <= 0 || limit > 100 {
		limit = 50
	}
	return dbgen.New(s.pg.Pool).ListPerformanceCycles(ctx, dbgen.ListPerformanceCyclesParams{TenantID: tenantID, CompanyID: companyID, Limit: limit, Offset: offset})
}

func (s *Service) CreatePerformanceGoal(ctx context.Context, tenantID, companyID, cycleID, employeeID uuid.UUID, title, description string, weight float64, target string) (dbgen.PerformanceGoal, error) {
	return dbgen.New(s.pg.Pool).CreatePerformanceGoal(ctx, dbgen.CreatePerformanceGoalParams{
		TenantID: tenantID, CompanyID: companyID, PerformanceCycleID: cycleID, EmployeeID: employeeID,
		Title: strings.TrimSpace(title), Description: optText(description), WeightPercent: numFromFloat(weight),
		TargetValue: optText(target), ProgressPercent: numFromFloat(0),
	})
}

func (s *Service) CreatePerformanceReview(ctx context.Context, tenantID, companyID, cycleID, employeeID, reviewerID, actorID uuid.UUID) (dbgen.PerformanceReview, error) {
	var out dbgen.PerformanceReview
	err := s.tx.WithinTransaction(ctx, func(ctx context.Context, q *dbgen.Queries) error {
		row, err := q.CreatePerformanceReview(ctx, dbgen.CreatePerformanceReviewParams{
			TenantID: tenantID, CompanyID: companyID, PerformanceCycleID: cycleID, EmployeeID: employeeID, ReviewerEmployeeID: reviewerID,
		})
		if err != nil {
			return err
		}
		out = row
		s.recordAudit(ctx, q, tenantID, companyID, actorID, "performance.review.create", "performance_review", row.ID, nil)
		return nil
	})
	return out, err
}

func (s *Service) CompletePerformanceReview(ctx context.Context, tenantID, companyID, reviewID, actorID uuid.UUID, finalScore float64, summary string) (dbgen.PerformanceReview, error) {
	var out dbgen.PerformanceReview
	err := s.tx.WithinTransaction(ctx, func(ctx context.Context, q *dbgen.Queries) error {
		row, err := q.UpdatePerformanceReviewScore(ctx, dbgen.UpdatePerformanceReviewScoreParams{
			ID: reviewID, TenantID: tenantID, CompanyID: companyID, FinalScore: numFromFloat(finalScore),
			Summary: optText(summary), Status: "completed",
		})
		if err != nil {
			return err
		}
		out = row
		s.recordAudit(ctx, q, tenantID, companyID, actorID, "performance.review.complete", "performance_review", row.ID, map[string]any{"final_score": finalScore})
		return nil
	})
	return out, err
}

func (s *Service) SubmitPerformanceFeedback(ctx context.Context, tenantID, reviewID, authorEmpID uuid.UUID, feedbackType, content string, anonymous bool) (dbgen.PerformanceFeedback, error) {
	return dbgen.New(s.pg.Pool).CreatePerformanceFeedback(ctx, dbgen.CreatePerformanceFeedbackParams{
		TenantID: tenantID, PerformanceReviewID: reviewID, AuthorEmployeeID: authorEmpID,
		FeedbackType: feedbackType, Content: strings.TrimSpace(content), IsAnonymous: anonymous,
	})
}

func (s *Service) ListPerformanceFeedback(ctx context.Context, tenantID, reviewID uuid.UUID, canViewConfidential bool) ([]dbgen.PerformanceFeedback, error) {
	rows, err := dbgen.New(s.pg.Pool).ListPerformanceFeedback(ctx, dbgen.ListPerformanceFeedbackParams{
		TenantID: tenantID, PerformanceReviewID: reviewID,
	})
	if err != nil {
		return nil, err
	}
	if !canViewConfidential {
		for i := range rows {
			if rows[i].IsAnonymous {
				rows[i].AuthorEmployeeID = uuid.Nil
			}
		}
	}
	return rows, nil
}
