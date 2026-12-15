package advancedhr

import (
	"context"
	"strings"
	"time"

	"github.com/danday-git/hris-platform/internal/db/gen"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
)

// ======================== D. DOCUMENTS ========================

func (s *Service) CreateDocumentCategory(ctx context.Context, tenantID, companyID uuid.UUID, code, name, accessPolicy string, reminderDays int32) (dbgen.DocumentCategory, error) {
	if accessPolicy == "" {
		accessPolicy = "hr_only"
	}
	return dbgen.New(s.pg.Pool).CreateDocumentCategory(ctx, dbgen.CreateDocumentCategoryParams{
		TenantID: tenantID, CompanyID: companyID, Code: strings.TrimSpace(code), Name: strings.TrimSpace(name),
		AccessPolicy: accessPolicy, ReminderDaysBefore: reminderDays,
	})
}

func (s *Service) ListDocumentCategories(ctx context.Context, tenantID, companyID uuid.UUID) ([]dbgen.DocumentCategory, error) {
	return dbgen.New(s.pg.Pool).ListDocumentCategories(ctx, dbgen.ListDocumentCategoriesParams{TenantID: tenantID, CompanyID: companyID})
}

func (s *Service) AddDocumentVersion(ctx context.Context, tenantID, docID, actorID uuid.UUID, version int32, storageKey, mimeType string, sizeBytes int64, note string) (dbgen.EmployeeDocumentVersion, error) {
	return dbgen.New(s.pg.Pool).CreateEmployeeDocumentVersion(ctx, dbgen.CreateEmployeeDocumentVersionParams{
		TenantID: tenantID, EmployeeDocumentID: docID, VersionNumber: version, StorageKey: storageKey,
		MimeType: optText(mimeType), FileSizeBytes: pgtype.Int8{Int64: sizeBytes, Valid: sizeBytes > 0},
		ChangeNote: optText(note), UploadedBy: uuid.NullUUID{UUID: actorID, Valid: actorID != uuid.Nil},
	})
}

func (s *Service) ListExpiringDocuments(ctx context.Context, tenantID, companyID uuid.UUID, withinDays int) ([]dbgen.EmployeeDocument, error) {
	if withinDays <= 0 {
		withinDays = 30
	}
	cutoff := time.Now().UTC().AddDate(0, 0, withinDays)
	return dbgen.New(s.pg.Pool).ListExpiringDocuments(ctx, dbgen.ListExpiringDocumentsParams{
		TenantID: tenantID, CompanyID: companyID, ExpiresAt: pgtype.Date{Time: cutoff, Valid: true}, Limit: 100,
	})
}

// ======================== E. TRAINING ========================

func (s *Service) CreateTrainingProgram(ctx context.Context, tenantID, companyID uuid.UUID, code, title, category, provider string, durationHours float64, mandatory bool) (dbgen.TrainingProgram, error) {
	if category == "" {
		category = "technical"
	}
	return dbgen.New(s.pg.Pool).CreateTrainingProgram(ctx, dbgen.CreateTrainingProgramParams{
		TenantID: tenantID, CompanyID: companyID, Code: strings.TrimSpace(code), Title: strings.TrimSpace(title),
		Category: category, Provider: optText(provider), DurationHours: numFromFloat(durationHours), IsMandatory: mandatory,
	})
}

func (s *Service) ListTrainingPrograms(ctx context.Context, tenantID, companyID uuid.UUID, limit, offset int32) ([]dbgen.TrainingProgram, error) {
	if limit <= 0 || limit > 100 {
		limit = 50
	}
	return dbgen.New(s.pg.Pool).ListTrainingPrograms(ctx, dbgen.ListTrainingProgramsParams{TenantID: tenantID, CompanyID: companyID, Limit: limit, Offset: offset})
}

func (s *Service) CreateTrainingSession(ctx context.Context, tenantID, companyID, programID uuid.UUID, code, instructor, location string, start, end time.Time, capacity int32) (dbgen.TrainingSession, error) {
	if capacity <= 0 {
		capacity = 30
	}
	return dbgen.New(s.pg.Pool).CreateTrainingSession(ctx, dbgen.CreateTrainingSessionParams{
		TenantID: tenantID, CompanyID: companyID, TrainingProgramID: programID, SessionCode: strings.TrimSpace(code),
		Instructor: optText(instructor), Location: optText(location),
		StartAt: start, EndAt: end, Capacity: capacity,
	})
}

func (s *Service) EnrollTraining(ctx context.Context, tenantID, companyID, sessionID, employeeID uuid.UUID) (dbgen.TrainingEnrollment, error) {
	return dbgen.New(s.pg.Pool).EnrollEmployeeInTraining(ctx, dbgen.EnrollEmployeeInTrainingParams{
		TenantID: tenantID, CompanyID: companyID, TrainingSessionID: sessionID, EmployeeID: employeeID,
	})
}

func (s *Service) CompleteTrainingEnrollment(ctx context.Context, tenantID, companyID, enrollmentID uuid.UUID, status string, score *float64) (dbgen.TrainingEnrollment, error) {
	return dbgen.New(s.pg.Pool).UpdateTrainingEnrollment(ctx, dbgen.UpdateTrainingEnrollmentParams{
		ID: enrollmentID, TenantID: tenantID, CompanyID: companyID, Score: optNum(score), Status: status,
	})
}

func (s *Service) CreateCertification(ctx context.Context, tenantID, companyID, employeeID uuid.UUID, programID *uuid.UUID, name, authority, credNo string, issuedAt time.Time, expiresAt *time.Time) (dbgen.EmployeeCertification, error) {
	var pid uuid.NullUUID
	if programID != nil {
		pid = uuid.NullUUID{UUID: *programID, Valid: true}
	}
	return dbgen.New(s.pg.Pool).CreateEmployeeCertification(ctx, dbgen.CreateEmployeeCertificationParams{
		TenantID: tenantID, CompanyID: companyID, EmployeeID: employeeID, TrainingProgramID: pid,
		Name: strings.TrimSpace(name), IssuingAuthority: strings.TrimSpace(authority), CredentialNumber: optText(credNo),
		IssuedAt: pgtype.Date{Time: issuedAt, Valid: true}, ExpiresAt: optDate(expiresAt),
	})
}

// ======================== F. REPORTS & ANALYTICS ========================

type AnalyticsOverview struct {
	Headcount   []dbgen.ReportHeadcountByStatusRow  `json:"headcount"`
	Attendance  []dbgen.ReportAttendanceSummaryRow  `json:"attendance"`
	Leave       []dbgen.ReportLeaveSummaryRow       `json:"leave"`
	Payroll     dbgen.ReportPayrollSummaryRow       `json:"payroll"`
	Recruitment []dbgen.ReportRecruitmentFunnelRow  `json:"recruitment"`
	Performance []dbgen.ReportPerformanceSummaryRow `json:"performance"`
	Expenses    []dbgen.ReportExpenseSummaryRow     `json:"expenses"`
	Training    []dbgen.ReportTrainingSummaryRow    `json:"training"`
}

func (s *Service) GetAnalyticsOverview(ctx context.Context, tenantID, companyID uuid.UUID, from, to time.Time) (AnalyticsOverview, error) {
	q := dbgen.New(s.pg.Pool)
	var out AnalyticsOverview
	var err error
	if out.Headcount, err = q.ReportHeadcountByStatus(ctx, dbgen.ReportHeadcountByStatusParams{TenantID: tenantID, CompanyID: companyID}); err != nil {
		return out, err
	}
	if out.Attendance, err = q.ReportAttendanceSummary(ctx, dbgen.ReportAttendanceSummaryParams{
		TenantID: tenantID, CompanyID: companyID, WorkDate: pgtype.Date{Time: from, Valid: true}, WorkDate_2: pgtype.Date{Time: to, Valid: true},
	}); err != nil {
		return out, err
	}
	if out.Leave, err = q.ReportLeaveSummary(ctx, dbgen.ReportLeaveSummaryParams{
		TenantID: tenantID, CompanyID: companyID, StartDate: pgtype.Date{Time: from, Valid: true}, StartDate_2: pgtype.Date{Time: to, Valid: true},
	}); err != nil {
		return out, err
	}
	start, end := pgtype.Date{Time: from, Valid: true}, pgtype.Date{Time: to, Valid: true}
	if out.Payroll, err = q.ReportPayrollSummary(ctx, dbgen.ReportPayrollSummaryParams{TenantID: tenantID, CompanyID: companyID, FromDate: start, ToDate: end}); err != nil {
		return out, err
	}
	if out.Recruitment, err = q.ReportRecruitmentFunnel(ctx, dbgen.ReportRecruitmentFunnelParams{TenantID: tenantID, CompanyID: companyID}); err != nil {
		return out, err
	}
	if out.Performance, err = q.ReportPerformanceSummary(ctx, dbgen.ReportPerformanceSummaryParams{TenantID: tenantID, CompanyID: companyID}); err != nil {
		return out, err
	}
	if out.Expenses, err = q.ReportExpenseSummary(ctx, dbgen.ReportExpenseSummaryParams{TenantID: tenantID, CompanyID: companyID, FromDate: start, ToDate: end}); err != nil {
		return out, err
	}
	if out.Training, err = q.ReportTrainingSummary(ctx, dbgen.ReportTrainingSummaryParams{TenantID: tenantID, CompanyID: companyID}); err != nil {
		return out, err
	}
	return out, nil
}
