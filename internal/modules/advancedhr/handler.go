package advancedhr

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	dbgen "github.com/danday-git/hris-platform/internal/db/gen"
	"github.com/danday-git/hris-platform/internal/infrastructure/database"
	"github.com/danday-git/hris-platform/internal/modules/iam"
	"github.com/danday-git/hris-platform/internal/modules/iam/security"
	"github.com/danday-git/hris-platform/internal/modules/workflow"
	httptransport "github.com/danday-git/hris-platform/internal/transport/http"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

type Module struct {
	Service *Service
	Handler *Handler
}

func NewModule(pg *database.Postgres, audit *security.AuditLogger, iamMW *iam.Middleware) *Module {
	svc := NewService(pg, audit)
	return &Module{Service: svc, Handler: &Handler{svc: svc, mw: iamMW}}
}

func (m *Module) RegisterRoutes(v1 chi.Router) { m.Handler.RegisterRoutes(v1) }

type Handler struct {
	svc *Service
	mw  *iam.Middleware
}

func (h *Handler) RegisterRoutes(v1 chi.Router) {
	v1.Group(func(r chi.Router) {
		r.Use(h.mw.Authenticate)
		for path, perm := range map[string]string{
			"/recruitment/offers":   PermRecruitmentRead,
			"/performance/reviews":  PermPerformanceRead,
			"/training/sessions":    PermTrainingRead,
			"/training/enrollments": PermTrainingRead,
		} {
			r.With(h.mw.RequirePermission(perm)).Get(path, h.listRecords(path))
		}

		// Recruitment
		r.With(h.mw.RequirePermission(PermRecruitmentRead)).Get("/recruitment/requisitions", h.listRequisitions)
		r.With(h.mw.RequirePermission(PermRecruitmentWrite)).Post("/recruitment/requisitions", h.createRequisition)
		r.With(h.mw.RequirePermission(PermRecruitmentRead)).Get("/recruitment/openings", h.listOpenings)
		r.With(h.mw.RequirePermission(PermRecruitmentWrite)).Post("/recruitment/openings", h.createOpening)
		r.With(h.mw.RequirePermission(PermRecruitmentWrite)).Post("/recruitment/candidates", h.createCandidate)
		r.With(h.mw.RequirePermission(PermRecruitmentRead)).Get("/recruitment/applicants", h.listApplicants)
		r.With(h.mw.RequirePermission(PermRecruitmentWrite)).Post("/recruitment/applicants", h.applyToOpening)
		r.With(h.mw.RequirePermission(PermRecruitmentWrite)).Post("/recruitment/applicants/{id}/stage", h.transitionStage)
		r.With(h.mw.RequirePermission(PermRecruitmentWrite)).Post("/recruitment/interviews", h.scheduleInterview)
		r.With(h.mw.RequirePermission(PermRecruitmentWrite)).Post("/recruitment/interviews/{id}/feedback", h.interviewFeedback)
		r.With(h.mw.RequirePermission(PermRecruitmentWrite)).Post("/recruitment/offers", h.createOffer)
		r.With(h.mw.RequirePermission(PermRecruitmentWrite)).Post("/recruitment/offers/{id}/convert", h.convertOffer)

		// Performance
		r.With(h.mw.RequirePermission(PermPerformanceRead)).Get("/performance/cycles", h.listCycles)
		r.With(h.mw.RequirePermission(PermPerformanceWrite)).Post("/performance/cycles", h.createCycle)
		r.With(h.mw.RequirePermission(PermPerformanceWrite)).Post("/performance/goals", h.createGoal)
		r.With(h.mw.RequirePermission(PermPerformanceWrite)).Post("/performance/reviews", h.createReview)
		r.With(h.mw.RequirePermission(PermPerformanceWrite)).Post("/performance/reviews/{id}/complete", h.completeReview)
		r.With(h.mw.RequirePermission(PermPerformanceWrite)).Post("/performance/reviews/{id}/feedback", h.submitFeedback)
		r.With(h.mw.RequirePermission(PermPerformanceRead)).Get("/performance/reviews/{id}/feedback", h.listFeedback)

		// Expense
		r.With(h.mw.EmployeePermission(PermExpenseRead, "")).Get("/expenses/categories", h.listExpenseCategories)
		r.With(h.mw.RequirePermission(PermExpenseWrite)).Post("/expenses/categories", h.createExpenseCategory)
		r.With(h.mw.EmployeePermission(PermExpenseRead, "")).Get("/expenses/claims", h.listExpenseClaims)
		r.With(h.mw.EmployeePermission(PermExpenseWrite, "")).Post("/expenses/claims", h.createExpenseClaim)
		r.With(h.mw.EmployeePermission(PermExpenseWrite, "claim")).Post("/expenses/claims/{id}/submit", h.submitExpenseClaim)
		r.With(h.mw.EmployeePermission(PermExpenseApprove, "claim")).Post("/expenses/claims/{id}/approve", h.approveExpenseClaim)
		r.With(h.mw.EmployeePermission(PermExpenseApprove, "claim")).Post("/expenses/claims/{id}/reimburse", h.reimburseExpenseClaim)

		// Documents
		r.With(h.mw.RequirePermission(PermDocumentsRead)).Get("/documents/categories", h.listDocCategories)
		r.With(h.mw.RequirePermission(PermDocumentsWrite)).Post("/documents/categories", h.createDocCategory)
		r.With(h.mw.RequirePermission(PermDocumentsWrite)).Post("/documents/{id}/versions", h.addDocVersion)
		r.With(h.mw.RequirePermission(PermDocumentsRead)).Get("/documents/expiring", h.listExpiringDocs)

		// Training
		r.With(h.mw.RequirePermission(PermTrainingRead)).Get("/training/programs", h.listTrainingPrograms)
		r.With(h.mw.RequirePermission(PermTrainingWrite)).Post("/training/programs", h.createTrainingProgram)
		r.With(h.mw.RequirePermission(PermTrainingWrite)).Post("/training/sessions", h.createTrainingSession)
		r.With(h.mw.RequirePermission(PermTrainingWrite)).Post("/training/enrollments", h.enrollTraining)
		r.With(h.mw.RequirePermission(PermTrainingWrite)).Post("/training/enrollments/{id}/complete", h.completeTraining)
		r.With(h.mw.RequirePermission(PermTrainingWrite)).Post("/training/certifications", h.createCertification)

		// Reports & Analytics
		r.With(h.mw.RequirePermission(PermReportsRead)).Get("/reports/overview", h.reportsOverview)
	})
}

func parseDate(s string) (time.Time, error) { return time.Parse("2006-01-02", s) }

func listPage(r *http.Request) (int32, int32) {
	lq := httptransport.ParseListQuery(r, "", nil, nil)
	if !r.URL.Query().Has("per_page") && !r.URL.Query().Has("page") {
		return 50, 0
	}
	return int32(lq.PerPage), int32(lq.Offset)
}

func (h *Handler) listRecords(path string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		p, ok := getPrincipal(r)
		if !ok {
			httptransport.WriteError(w, r, http.StatusBadRequest, "COMPANY_REQUIRED", "Company required.", nil)
			return
		}
		limit, offset := listPage(r)
		q, ctx := dbgen.New(h.svc.pg.Pool), r.Context()
		var rows any
		var err error
		switch path {
		case "/recruitment/offers":
			rows, err = q.ListJobOffers(ctx, dbgen.ListJobOffersParams{TenantID: p.TenantID, CompanyID: p.CompanyID, Limit: limit, Offset: offset})
		case "/performance/reviews":
			rows, err = q.ListPerformanceReviews(ctx, dbgen.ListPerformanceReviewsParams{TenantID: p.TenantID, CompanyID: p.CompanyID, Limit: limit, Offset: offset})
		case "/training/sessions":
			rows, err = q.ListTrainingSessions(ctx, dbgen.ListTrainingSessionsParams{TenantID: p.TenantID, CompanyID: p.CompanyID, Limit: limit, Offset: offset})
		case "/training/enrollments":
			rows, err = q.ListTrainingEnrollments(ctx, dbgen.ListTrainingEnrollmentsParams{TenantID: p.TenantID, CompanyID: p.CompanyID, Limit: limit, Offset: offset})
		}
		if err != nil {
			handleErr(w, r, err)
			return
		}
		httptransport.WriteJSON(w, r, http.StatusOK, rows, nil)
	}
}

type principalCtx struct {
	TenantID  uuid.UUID
	CompanyID uuid.UUID
	UserID    uuid.UUID
}

func getPrincipal(r *http.Request) (principalCtx, bool) {
	p, ok := iam.PrincipalFromContext(r.Context())
	if !ok {
		return principalCtx{}, false
	}
	cid, ok := iam.CompanyIDFromContext(r.Context())
	if !ok || cid == nil {
		return principalCtx{}, false
	}
	return principalCtx{TenantID: p.TenantID, CompanyID: *cid, UserID: p.UserID}, true
}

func handleErr(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, ErrDuplicateApplication), errors.Is(err, ErrDuplicateExpense), errors.Is(err, ErrInvalidTransition):
		httptransport.WriteError(w, r, http.StatusConflict, "CONFLICT", err.Error(), nil)
	case errors.Is(err, ErrExpenseLimitExceeded):
		httptransport.WriteError(w, r, http.StatusUnprocessableEntity, "LIMIT_EXCEEDED", err.Error(), nil)
	case errors.Is(err, ErrConfidentialFeedback), errors.Is(err, workflow.ErrUnauthorized):
		httptransport.WriteError(w, r, http.StatusForbidden, "FORBIDDEN", err.Error(), nil)
	default:
		httptransport.WriteError(w, r, http.StatusInternalServerError, "INTERNAL_ERROR", err.Error(), nil)
	}
}

func (h *Handler) listRequisitions(w http.ResponseWriter, r *http.Request) {
	p, _ := getPrincipal(r)
	limit, offset := listPage(r)
	rows, err := h.svc.ListRequisitions(r.Context(), p.TenantID, p.CompanyID, limit, offset)
	if err != nil {
		handleErr(w, r, err)
		return
	}
	httptransport.WriteJSON(w, r, http.StatusOK, rows, nil)
}

func (h *Handler) createRequisition(w http.ResponseWriter, r *http.Request) {
	p, _ := getPrincipal(r)
	var body struct {
		DepartmentID    uuid.UUID `json:"department_id"`
		DesignationID   uuid.UUID `json:"designation_id"`
		RequestedBy     uuid.UUID `json:"requested_by"`
		RequisitionCode string    `json:"requisition_code"`
		Title           string    `json:"title"`
		Headcount       int32     `json:"headcount"`
		BudgetMin       *float64  `json:"budget_min"`
		BudgetMax       *float64  `json:"budget_max"`
		Justification   string    `json:"justification"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		httptransport.WriteError(w, r, http.StatusBadRequest, "INVALID_JSON", err.Error(), nil)
		return
	}
	row, err := h.svc.CreateRequisition(r.Context(), p.TenantID, p.CompanyID, p.UserID, CreateRequisitionInput{
		DepartmentID: body.DepartmentID, DesignationID: body.DesignationID, RequestedBy: body.RequestedBy,
		RequisitionCode: body.RequisitionCode, Title: body.Title, Headcount: body.Headcount,
		BudgetMin: body.BudgetMin, BudgetMax: body.BudgetMax, Justification: body.Justification,
	})
	if err != nil {
		handleErr(w, r, err)
		return
	}
	httptransport.WriteJSON(w, r, http.StatusCreated, row, nil)
}

func (h *Handler) listOpenings(w http.ResponseWriter, r *http.Request) {
	p, _ := getPrincipal(r)
	limit, offset := listPage(r)
	rows, err := h.svc.ListOpenings(r.Context(), p.TenantID, p.CompanyID, limit, offset)
	if err != nil {
		handleErr(w, r, err)
		return
	}
	httptransport.WriteJSON(w, r, http.StatusOK, rows, nil)
}

func (h *Handler) createOpening(w http.ResponseWriter, r *http.Request) {
	p, _ := getPrincipal(r)
	var body struct {
		RequisitionID *uuid.UUID `json:"job_requisition_id"`
		DepartmentID  uuid.UUID  `json:"department_id"`
		DesignationID uuid.UUID  `json:"designation_id"`
		BranchID      *uuid.UUID `json:"branch_id"`
		Title         string     `json:"title"`
		Description   string     `json:"description"`
		Headcount     int32      `json:"headcount"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		httptransport.WriteError(w, r, http.StatusBadRequest, "INVALID_JSON", err.Error(), nil)
		return
	}
	row, err := h.svc.CreateOpening(r.Context(), p.TenantID, p.CompanyID, p.UserID, CreateOpeningInput{
		RequisitionID: body.RequisitionID, DepartmentID: body.DepartmentID, DesignationID: body.DesignationID,
		BranchID: body.BranchID, Title: body.Title, Description: body.Description, Headcount: body.Headcount,
	})
	if err != nil {
		handleErr(w, r, err)
		return
	}
	httptransport.WriteJSON(w, r, http.StatusCreated, row, nil)
}

func (h *Handler) createCandidate(w http.ResponseWriter, r *http.Request) {
	p, _ := getPrincipal(r)
	var body CreateCandidateInput
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		httptransport.WriteError(w, r, http.StatusBadRequest, "INVALID_JSON", err.Error(), nil)
		return
	}
	row, err := h.svc.CreateCandidate(r.Context(), p.TenantID, body)
	if err != nil {
		handleErr(w, r, err)
		return
	}
	httptransport.WriteJSON(w, r, http.StatusCreated, row, nil)
}

func (h *Handler) listApplicants(w http.ResponseWriter, r *http.Request) {
	p, _ := getPrincipal(r)
	var oid *uuid.UUID
	if s := r.URL.Query().Get("job_opening_id"); s != "" {
		if id, err := uuid.Parse(s); err == nil {
			oid = &id
		}
	}
	maskPII := r.URL.Query().Get("mask_pii") == "true"
	limit, offset := listPage(r)
	rows, err := h.svc.ListApplicants(r.Context(), p.TenantID, p.CompanyID, oid, maskPII, limit, offset)
	if err != nil {
		handleErr(w, r, err)
		return
	}
	httptransport.WriteJSON(w, r, http.StatusOK, rows, nil)
}

func (h *Handler) applyToOpening(w http.ResponseWriter, r *http.Request) {
	p, _ := getPrincipal(r)
	var body struct {
		JobOpeningID       uuid.UUID `json:"job_opening_id"`
		CandidateProfileID uuid.UUID `json:"candidate_profile_id"`
		FullName           string    `json:"full_name"`
		Email              string    `json:"email"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		httptransport.WriteError(w, r, http.StatusBadRequest, "INVALID_JSON", err.Error(), nil)
		return
	}
	if body.JobOpeningID == uuid.Nil || (body.CandidateProfileID == uuid.Nil && (strings.TrimSpace(body.FullName) == "" || !strings.Contains(body.Email, "@"))) {
		httptransport.WriteError(w, r, http.StatusBadRequest, "INVALID_INPUT", "Opening and candidate required.", nil)
		return
	}
	row, err := h.svc.ApplyToOpening(r.Context(), p.TenantID, p.CompanyID, body.JobOpeningID, body.CandidateProfileID, p.UserID, body.FullName, body.Email)
	if err != nil {
		handleErr(w, r, err)
		return
	}
	httptransport.WriteJSON(w, r, http.StatusCreated, row, nil)
}

func (h *Handler) transitionStage(w http.ResponseWriter, r *http.Request) {
	p, _ := getPrincipal(r)
	id, _ := uuid.Parse(chi.URLParam(r, "id"))
	var body struct {
		Stage  string   `json:"stage"`
		Rating *float64 `json:"overall_rating"`
	}
	_ = json.NewDecoder(r.Body).Decode(&body)
	row, err := h.svc.TransitionApplicantStage(r.Context(), p.TenantID, p.CompanyID, id, p.UserID, body.Stage, body.Rating)
	if err != nil {
		handleErr(w, r, err)
		return
	}
	httptransport.WriteJSON(w, r, http.StatusOK, row, nil)
}

func (h *Handler) scheduleInterview(w http.ResponseWriter, r *http.Request) {
	p, _ := getPrincipal(r)
	var body struct {
		ApplicantID   uuid.UUID `json:"job_applicant_id"`
		RoundNumber   int16     `json:"round_number"`
		InterviewType string    `json:"interview_type"`
		StartAt       time.Time `json:"scheduled_start_at"`
		EndAt         time.Time `json:"scheduled_end_at"`
		Location      string    `json:"location_or_link"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		httptransport.WriteError(w, r, http.StatusBadRequest, "INVALID_JSON", err.Error(), nil)
		return
	}
	row, err := h.svc.ScheduleInterview(r.Context(), p.TenantID, p.CompanyID, p.UserID, ScheduleInterviewInput{
		ApplicantID: body.ApplicantID, RoundNumber: body.RoundNumber, InterviewType: body.InterviewType,
		StartAt: body.StartAt, EndAt: body.EndAt, Location: body.Location,
	})
	if err != nil {
		handleErr(w, r, err)
		return
	}
	httptransport.WriteJSON(w, r, http.StatusCreated, row, nil)
}

func (h *Handler) interviewFeedback(w http.ResponseWriter, r *http.Request) {
	p, _ := getPrincipal(r)
	id, _ := uuid.Parse(chi.URLParam(r, "id"))
	var body struct {
		InterviewerID  uuid.UUID `json:"interviewer_id"`
		Score          float64   `json:"score"`
		Recommendation string    `json:"recommendation"`
		Strengths      string    `json:"strengths"`
		Concerns       string    `json:"concerns"`
	}
	_ = json.NewDecoder(r.Body).Decode(&body)
	row, err := h.svc.SubmitInterviewFeedback(r.Context(), p.TenantID, id, body.InterviewerID, body.Score, body.Recommendation, body.Strengths, body.Concerns)
	if err != nil {
		handleErr(w, r, err)
		return
	}
	httptransport.WriteJSON(w, r, http.StatusCreated, row, nil)
}

func (h *Handler) createOffer(w http.ResponseWriter, r *http.Request) {
	p, _ := getPrincipal(r)
	var body struct {
		ApplicantID      uuid.UUID `json:"job_applicant_id"`
		OfferNumber      string    `json:"offer_number"`
		DesignationID    uuid.UUID `json:"offered_designation_id"`
		DepartmentID     uuid.UUID `json:"offered_department_id"`
		BaseSalary       float64   `json:"offered_base_salary"`
		ProposedJoinDate string    `json:"proposed_join_date"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		httptransport.WriteError(w, r, http.StatusBadRequest, "INVALID_JSON", err.Error(), nil)
		return
	}
	jd, err := parseDate(body.ProposedJoinDate)
	if err != nil {
		httptransport.WriteError(w, r, http.StatusBadRequest, "INVALID_DATE", err.Error(), nil)
		return
	}
	row, err := h.svc.CreateOffer(r.Context(), p.TenantID, p.CompanyID, p.UserID, CreateOfferInput{
		ApplicantID: body.ApplicantID, OfferNumber: body.OfferNumber, DesignationID: body.DesignationID,
		DepartmentID: body.DepartmentID, BaseSalary: body.BaseSalary, ProposedJoinDate: jd,
	})
	if err != nil {
		handleErr(w, r, err)
		return
	}
	httptransport.WriteJSON(w, r, http.StatusCreated, row, nil)
}

func (h *Handler) convertOffer(w http.ResponseWriter, r *http.Request) {
	p, _ := getPrincipal(r)
	id, _ := uuid.Parse(chi.URLParam(r, "id"))
	var body struct {
		EmployeeNumber string `json:"employee_number"`
	}
	_ = json.NewDecoder(r.Body).Decode(&body)
	empID, err := h.svc.ConvertOfferToEmployee(r.Context(), p.TenantID, p.CompanyID, id, p.UserID, body.EmployeeNumber)
	if err != nil {
		handleErr(w, r, err)
		return
	}
	httptransport.WriteJSON(w, r, http.StatusCreated, map[string]any{"employee_id": empID}, nil)
}

func (h *Handler) listCycles(w http.ResponseWriter, r *http.Request) {
	p, _ := getPrincipal(r)
	limit, offset := listPage(r)
	rows, err := h.svc.ListPerformanceCycles(r.Context(), p.TenantID, p.CompanyID, limit, offset)
	if err != nil {
		handleErr(w, r, err)
		return
	}
	httptransport.WriteJSON(w, r, http.StatusOK, rows, nil)
}

func (h *Handler) createCycle(w http.ResponseWriter, r *http.Request) {
	p, _ := getPrincipal(r)
	var body struct{ Code, Name, StartDate, EndDate string }
	_ = json.NewDecoder(r.Body).Decode(&body)
	sd, _ := parseDate(body.StartDate)
	ed, _ := parseDate(body.EndDate)
	row, err := h.svc.CreatePerformanceCycle(r.Context(), p.TenantID, p.CompanyID, p.UserID, body.Code, body.Name, sd, ed)
	if err != nil {
		handleErr(w, r, err)
		return
	}
	httptransport.WriteJSON(w, r, http.StatusCreated, row, nil)
}

func (h *Handler) createGoal(w http.ResponseWriter, r *http.Request) {
	p, _ := getPrincipal(r)
	var body struct {
		CycleID     uuid.UUID `json:"performance_cycle_id"`
		EmployeeID  uuid.UUID `json:"employee_id"`
		Title       string    `json:"title"`
		Description string    `json:"description"`
		Weight      float64   `json:"weight_percent"`
		Target      string    `json:"target_value"`
	}
	_ = json.NewDecoder(r.Body).Decode(&body)
	row, err := h.svc.CreatePerformanceGoal(r.Context(), p.TenantID, p.CompanyID, body.CycleID, body.EmployeeID, body.Title, body.Description, body.Weight, body.Target)
	if err != nil {
		handleErr(w, r, err)
		return
	}
	httptransport.WriteJSON(w, r, http.StatusCreated, row, nil)
}

func (h *Handler) createReview(w http.ResponseWriter, r *http.Request) {
	p, _ := getPrincipal(r)
	var body struct {
		CycleID    uuid.UUID `json:"performance_cycle_id"`
		EmployeeID uuid.UUID `json:"employee_id"`
		ReviewerID uuid.UUID `json:"reviewer_employee_id"`
	}
	_ = json.NewDecoder(r.Body).Decode(&body)
	row, err := h.svc.CreatePerformanceReview(r.Context(), p.TenantID, p.CompanyID, body.CycleID, body.EmployeeID, body.ReviewerID, p.UserID)
	if err != nil {
		handleErr(w, r, err)
		return
	}
	httptransport.WriteJSON(w, r, http.StatusCreated, row, nil)
}

func (h *Handler) completeReview(w http.ResponseWriter, r *http.Request) {
	p, _ := getPrincipal(r)
	id, _ := uuid.Parse(chi.URLParam(r, "id"))
	var body struct {
		FinalScore float64 `json:"final_score"`
		Summary    string  `json:"summary"`
	}
	_ = json.NewDecoder(r.Body).Decode(&body)
	row, err := h.svc.CompletePerformanceReview(r.Context(), p.TenantID, p.CompanyID, id, p.UserID, body.FinalScore, body.Summary)
	if err != nil {
		handleErr(w, r, err)
		return
	}
	httptransport.WriteJSON(w, r, http.StatusOK, row, nil)
}

func (h *Handler) submitFeedback(w http.ResponseWriter, r *http.Request) {
	p, _ := getPrincipal(r)
	id, _ := uuid.Parse(chi.URLParam(r, "id"))
	var body struct {
		AuthorEmployeeID uuid.UUID `json:"author_employee_id"`
		FeedbackType     string    `json:"feedback_type"`
		Content          string    `json:"content"`
		IsAnonymous      bool      `json:"is_anonymous"`
	}
	_ = json.NewDecoder(r.Body).Decode(&body)
	row, err := h.svc.SubmitPerformanceFeedback(r.Context(), p.TenantID, id, body.AuthorEmployeeID, body.FeedbackType, body.Content, body.IsAnonymous)
	if err != nil {
		handleErr(w, r, err)
		return
	}
	httptransport.WriteJSON(w, r, http.StatusCreated, row, nil)
}

func (h *Handler) listFeedback(w http.ResponseWriter, r *http.Request) {
	p, _ := getPrincipal(r)
	id, _ := uuid.Parse(chi.URLParam(r, "id"))
	rows, err := h.svc.ListPerformanceFeedback(r.Context(), p.TenantID, id, false)
	if err != nil {
		handleErr(w, r, err)
		return
	}
	httptransport.WriteJSON(w, r, http.StatusOK, rows, nil)
}

func (h *Handler) listExpenseCategories(w http.ResponseWriter, r *http.Request) {
	p, _ := getPrincipal(r)
	rows, err := h.svc.ListExpenseCategories(r.Context(), p.TenantID, p.CompanyID)
	if err != nil {
		handleErr(w, r, err)
		return
	}
	httptransport.WriteJSON(w, r, http.StatusOK, rows, nil)
}

func (h *Handler) createExpenseCategory(w http.ResponseWriter, r *http.Request) {
	p, _ := getPrincipal(r)
	var body struct {
		Code            string   `json:"code"`
		Name            string   `json:"name"`
		MaxAmountLimit  *float64 `json:"max_amount_limit"`
		RequiresReceipt bool     `json:"requires_receipt"`
	}
	_ = json.NewDecoder(r.Body).Decode(&body)
	row, err := h.svc.CreateExpenseCategory(r.Context(), p.TenantID, p.CompanyID, body.Code, body.Name, body.MaxAmountLimit, body.RequiresReceipt)
	if err != nil {
		handleErr(w, r, err)
		return
	}
	httptransport.WriteJSON(w, r, http.StatusCreated, row, nil)
}

func (h *Handler) listExpenseClaims(w http.ResponseWriter, r *http.Request) {
	p, _ := getPrincipal(r)
	limit, offset := listPage(r)
	rows, err := h.svc.ListExpenseClaims(r.Context(), p.TenantID, p.CompanyID, nil, limit, offset)
	if err != nil {
		handleErr(w, r, err)
		return
	}
	httptransport.WriteJSON(w, r, http.StatusOK, rows, nil)
}

func (h *Handler) createExpenseClaim(w http.ResponseWriter, r *http.Request) {
	p, _ := getPrincipal(r)
	var body struct {
		EmployeeID  uuid.UUID `json:"employee_id"`
		ClaimNumber string    `json:"claim_number"`
		Title       string    `json:"title"`
		Items       []struct {
			CategoryID    uuid.UUID `json:"expense_category_id"`
			ExpenseDate   string    `json:"expense_date"`
			MerchantName  string    `json:"merchant_name"`
			Description   string    `json:"description"`
			ClaimedAmount float64   `json:"claimed_amount"`
		} `json:"items"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		httptransport.WriteError(w, r, http.StatusBadRequest, "INVALID_JSON", err.Error(), nil)
		return
	}
	if !h.mw.AllowEmployee(w, r, body.EmployeeID) {
		return
	}
	items := make([]ExpenseItemInput, 0, len(body.Items))
	if len(body.Items) == 0 || strings.TrimSpace(body.ClaimNumber) == "" || strings.TrimSpace(body.Title) == "" {
		httptransport.WriteError(w, r, http.StatusBadRequest, "INVALID_INPUT", "Claim number, title and items required.", nil)
		return
	}
	for _, it := range body.Items {
		dt, err := parseDate(it.ExpenseDate)
		if err != nil || it.ClaimedAmount <= 0 || it.CategoryID == uuid.Nil {
			httptransport.WriteError(w, r, http.StatusBadRequest, "INVALID_INPUT", "Invalid expense date, category or amount.", nil)
			return
		}
		items = append(items, ExpenseItemInput{
			CategoryID: it.CategoryID, ExpenseDate: dt, MerchantName: it.MerchantName,
			Description: it.Description, ClaimedAmount: it.ClaimedAmount,
		})
	}
	row, err := h.svc.CreateExpenseClaim(r.Context(), p.TenantID, p.CompanyID, p.UserID, CreateExpenseClaimInput{
		EmployeeID: body.EmployeeID, ClaimNumber: body.ClaimNumber, Title: body.Title, Items: items,
	})
	if err != nil {
		handleErr(w, r, err)
		return
	}
	httptransport.WriteJSON(w, r, http.StatusCreated, row, nil)
}

func (h *Handler) submitExpenseClaim(w http.ResponseWriter, r *http.Request) {
	p, _ := getPrincipal(r)
	id, _ := uuid.Parse(chi.URLParam(r, "id"))
	row, err := h.svc.TransitionExpenseClaim(r.Context(), p.TenantID, p.CompanyID, id, p.UserID, "submitted", nil)
	if err != nil {
		handleErr(w, r, err)
		return
	}
	httptransport.WriteJSON(w, r, http.StatusOK, row, nil)
}

func (h *Handler) approveExpenseClaim(w http.ResponseWriter, r *http.Request) {
	p, _ := getPrincipal(r)
	id, _ := uuid.Parse(chi.URLParam(r, "id"))
	row, err := h.svc.TransitionExpenseClaim(r.Context(), p.TenantID, p.CompanyID, id, p.UserID, "approved", nil)
	if err != nil {
		handleErr(w, r, err)
		return
	}
	httptransport.WriteJSON(w, r, http.StatusOK, row, nil)
}

func (h *Handler) reimburseExpenseClaim(w http.ResponseWriter, r *http.Request) {
	p, _ := getPrincipal(r)
	id, _ := uuid.Parse(chi.URLParam(r, "id"))
	var body struct {
		PaymentMethod    string `json:"payment_method"`
		PaymentReference string `json:"payment_reference"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil ||
		(body.PaymentMethod != "bank_transfer" && body.PaymentMethod != "cash" && body.PaymentMethod != "payroll") {
		httptransport.WriteError(w, r, http.StatusBadRequest, "INVALID_PAYMENT", "A valid payment method is required.", nil)
		return
	}
	row, err := h.svc.ReimburseExpenseClaim(r.Context(), p.TenantID, p.CompanyID, id, p.UserID, body.PaymentMethod, body.PaymentReference)
	if err != nil {
		handleErr(w, r, err)
		return
	}
	httptransport.WriteJSON(w, r, http.StatusCreated, row, nil)
}

func (h *Handler) listDocCategories(w http.ResponseWriter, r *http.Request) {
	p, _ := getPrincipal(r)
	rows, err := h.svc.ListDocumentCategories(r.Context(), p.TenantID, p.CompanyID)
	if err != nil {
		handleErr(w, r, err)
		return
	}
	httptransport.WriteJSON(w, r, http.StatusOK, rows, nil)
}

func (h *Handler) createDocCategory(w http.ResponseWriter, r *http.Request) {
	p, _ := getPrincipal(r)
	var body struct {
		Code         string `json:"code"`
		Name         string `json:"name"`
		AccessPolicy string `json:"access_policy"`
		ReminderDays int32  `json:"reminder_days_before"`
	}
	_ = json.NewDecoder(r.Body).Decode(&body)
	row, err := h.svc.CreateDocumentCategory(r.Context(), p.TenantID, p.CompanyID, body.Code, body.Name, body.AccessPolicy, body.ReminderDays)
	if err != nil {
		handleErr(w, r, err)
		return
	}
	httptransport.WriteJSON(w, r, http.StatusCreated, row, nil)
}

func (h *Handler) addDocVersion(w http.ResponseWriter, r *http.Request) {
	p, _ := getPrincipal(r)
	id, _ := uuid.Parse(chi.URLParam(r, "id"))
	var body struct {
		VersionNumber int32  `json:"version_number"`
		StorageKey    string `json:"storage_key"`
		MimeType      string `json:"mime_type"`
		FileSizeBytes int64  `json:"file_size_bytes"`
		ChangeNote    string `json:"change_note"`
	}
	_ = json.NewDecoder(r.Body).Decode(&body)
	row, err := h.svc.AddDocumentVersion(r.Context(), p.TenantID, id, p.UserID, body.VersionNumber, body.StorageKey, body.MimeType, body.FileSizeBytes, body.ChangeNote)
	if err != nil {
		handleErr(w, r, err)
		return
	}
	httptransport.WriteJSON(w, r, http.StatusCreated, row, nil)
}

func (h *Handler) listExpiringDocs(w http.ResponseWriter, r *http.Request) {
	p, _ := getPrincipal(r)
	days, _ := strconv.Atoi(r.URL.Query().Get("days"))
	rows, err := h.svc.ListExpiringDocuments(r.Context(), p.TenantID, p.CompanyID, days)
	if err != nil {
		handleErr(w, r, err)
		return
	}
	httptransport.WriteJSON(w, r, http.StatusOK, rows, nil)
}

func (h *Handler) listTrainingPrograms(w http.ResponseWriter, r *http.Request) {
	p, _ := getPrincipal(r)
	limit, offset := listPage(r)
	rows, err := h.svc.ListTrainingPrograms(r.Context(), p.TenantID, p.CompanyID, limit, offset)
	if err != nil {
		handleErr(w, r, err)
		return
	}
	httptransport.WriteJSON(w, r, http.StatusOK, rows, nil)
}

func (h *Handler) createTrainingProgram(w http.ResponseWriter, r *http.Request) {
	p, _ := getPrincipal(r)
	var body struct {
		Code          string  `json:"code"`
		Title         string  `json:"title"`
		Category      string  `json:"category"`
		Provider      string  `json:"provider"`
		DurationHours float64 `json:"duration_hours"`
		IsMandatory   bool    `json:"is_mandatory"`
	}
	_ = json.NewDecoder(r.Body).Decode(&body)
	row, err := h.svc.CreateTrainingProgram(r.Context(), p.TenantID, p.CompanyID, body.Code, body.Title, body.Category, body.Provider, body.DurationHours, body.IsMandatory)
	if err != nil {
		handleErr(w, r, err)
		return
	}
	httptransport.WriteJSON(w, r, http.StatusCreated, row, nil)
}

func (h *Handler) createTrainingSession(w http.ResponseWriter, r *http.Request) {
	p, _ := getPrincipal(r)
	var body struct {
		ProgramID   uuid.UUID `json:"training_program_id"`
		SessionCode string    `json:"session_code"`
		Instructor  string    `json:"instructor"`
		Location    string    `json:"location"`
		StartAt     time.Time `json:"start_at"`
		EndAt       time.Time `json:"end_at"`
		Capacity    int32     `json:"capacity"`
	}
	_ = json.NewDecoder(r.Body).Decode(&body)
	row, err := h.svc.CreateTrainingSession(r.Context(), p.TenantID, p.CompanyID, body.ProgramID, body.SessionCode, body.Instructor, body.Location, body.StartAt, body.EndAt, body.Capacity)
	if err != nil {
		handleErr(w, r, err)
		return
	}
	httptransport.WriteJSON(w, r, http.StatusCreated, row, nil)
}

func (h *Handler) enrollTraining(w http.ResponseWriter, r *http.Request) {
	p, _ := getPrincipal(r)
	var body struct {
		SessionID  uuid.UUID `json:"training_session_id"`
		EmployeeID uuid.UUID `json:"employee_id"`
	}
	_ = json.NewDecoder(r.Body).Decode(&body)
	row, err := h.svc.EnrollTraining(r.Context(), p.TenantID, p.CompanyID, body.SessionID, body.EmployeeID)
	if err != nil {
		handleErr(w, r, err)
		return
	}
	httptransport.WriteJSON(w, r, http.StatusCreated, row, nil)
}

func (h *Handler) completeTraining(w http.ResponseWriter, r *http.Request) {
	p, _ := getPrincipal(r)
	id, _ := uuid.Parse(chi.URLParam(r, "id"))
	var body struct {
		Status string   `json:"status"`
		Score  *float64 `json:"score"`
	}
	_ = json.NewDecoder(r.Body).Decode(&body)
	if body.Status == "" {
		body.Status = "completed"
	}
	row, err := h.svc.CompleteTrainingEnrollment(r.Context(), p.TenantID, p.CompanyID, id, body.Status, body.Score)
	if err != nil {
		handleErr(w, r, err)
		return
	}
	httptransport.WriteJSON(w, r, http.StatusOK, row, nil)
}

func (h *Handler) createCertification(w http.ResponseWriter, r *http.Request) {
	p, _ := getPrincipal(r)
	var body struct {
		EmployeeID       uuid.UUID  `json:"employee_id"`
		ProgramID        *uuid.UUID `json:"training_program_id"`
		Name             string     `json:"name"`
		IssuingAuthority string     `json:"issuing_authority"`
		CredentialNumber string     `json:"credential_number"`
		IssuedAt         string     `json:"issued_at"`
		ExpiresAt        string     `json:"expires_at"`
	}
	_ = json.NewDecoder(r.Body).Decode(&body)
	iss, _ := parseDate(body.IssuedAt)
	var exp *time.Time
	if body.ExpiresAt != "" {
		if t, err := parseDate(body.ExpiresAt); err == nil {
			exp = &t
		}
	}
	row, err := h.svc.CreateCertification(r.Context(), p.TenantID, p.CompanyID, body.EmployeeID, body.ProgramID, body.Name, body.IssuingAuthority, body.CredentialNumber, iss, exp)
	if err != nil {
		handleErr(w, r, err)
		return
	}
	httptransport.WriteJSON(w, r, http.StatusCreated, row, nil)
}

func (h *Handler) reportsOverview(w http.ResponseWriter, r *http.Request) {
	p, _ := getPrincipal(r)
	now := time.Now().UTC()
	from := time.Date(now.Year(), 1, 1, 0, 0, 0, 0, time.UTC)
	to := time.Date(now.Year(), 12, 31, 0, 0, 0, 0, time.UTC)
	for key, dest := range map[string]*time.Time{"from": &from, "to": &to} {
		if s := r.URL.Query().Get(key); s != "" {
			t, err := parseDate(s)
			if err != nil {
				httptransport.WriteError(w, r, http.StatusBadRequest, "INVALID_DATE", "Use YYYY-MM-DD.", nil)
				return
			}
			*dest = t
		}
	}
	if to.Before(from) {
		httptransport.WriteError(w, r, http.StatusBadRequest, "INVALID_RANGE", "End date precedes start date.", nil)
		return
	}
	out, err := h.svc.GetAnalyticsOverview(r.Context(), p.TenantID, p.CompanyID, from, to)
	if err != nil {
		handleErr(w, r, err)
		return
	}
	httptransport.WriteJSON(w, r, http.StatusOK, out, nil)
}
