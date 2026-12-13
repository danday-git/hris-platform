-- Phase 10: Advanced HR Modules (Recruitment, Performance, Expense, Documents, Training, Reports)

-- ======================== A. RECRUITMENT ========================

-- name: CreateJobRequisition :one
INSERT INTO job_requisitions (
    tenant_id, company_id, department_id, designation_id, requested_by,
    requisition_code, title, headcount, budget_min, budget_max, target_hire_date, justification, status, created_by
) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14)
RETURNING *;

-- name: ListJobRequisitions :many
SELECT * FROM job_requisitions
WHERE tenant_id = $1 AND company_id = $2 AND deleted_at IS NULL
ORDER BY created_at DESC LIMIT $3 OFFSET $4;

-- name: CreateJobOpening :one
INSERT INTO job_openings (
    tenant_id, company_id, job_requisition_id, department_id, designation_id, branch_id,
    title, description, headcount, status, published_at, closes_at, created_by
) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, NOW(), $11, $12)
RETURNING *;

-- name: ListJobOpenings :many
SELECT * FROM job_openings
WHERE tenant_id = $1 AND company_id = $2 AND deleted_at IS NULL
ORDER BY created_at DESC LIMIT $3 OFFSET $4;

-- name: CreateCandidateProfile :one
INSERT INTO candidate_profiles (
    tenant_id, full_name, email, phone, current_company, current_title, years_experience, resume_storage_key, linkedin_url, source
) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)
RETURNING *;

-- name: GetCandidateProfile :one
SELECT * FROM candidate_profiles
WHERE id = $1 AND tenant_id = $2 AND deleted_at IS NULL;

-- name: CreateJobApplicant :one
INSERT INTO job_applicants (tenant_id, company_id, job_opening_id, candidate_profile_id, stage)
VALUES ($1, $2, $3, $4, 'applied')
RETURNING *;

-- name: GetJobApplicant :one
SELECT * FROM job_applicants
WHERE id = $1 AND tenant_id = $2 AND company_id = $3;

-- name: UpdateJobApplicantStage :one
UPDATE job_applicants
SET stage = $4, overall_rating = COALESCE($5, overall_rating), updated_at = NOW()
WHERE id = $1 AND tenant_id = $2 AND company_id = $3
RETURNING *;

-- name: ListJobApplicants :many
SELECT ja.*, cp.full_name AS candidate_name, cp.email AS candidate_email, cp.phone AS candidate_phone
FROM job_applicants ja
JOIN candidate_profiles cp ON cp.id = ja.candidate_profile_id
WHERE ja.tenant_id = $1 AND ja.company_id = $2
  AND (sqlc.narg('job_opening_id')::uuid IS NULL OR ja.job_opening_id = sqlc.narg('job_opening_id')::uuid)
ORDER BY ja.applied_at DESC LIMIT $3 OFFSET $4;

-- name: CreateInterview :one
INSERT INTO interviews (
    tenant_id, company_id, job_applicant_id, round_number, interview_type,
    scheduled_start_at, scheduled_end_at, location_or_link, status, created_by
) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, 'scheduled', $9)
RETURNING *;

-- name: CreateInterviewFeedback :one
INSERT INTO interview_feedback (
    tenant_id, interview_id, interviewer_id, score, recommendation, strengths, concerns
) VALUES ($1, $2, $3, $4, $5, $6, $7)
RETURNING *;

-- name: CreateJobOffer :one
INSERT INTO job_offers (
    tenant_id, company_id, job_applicant_id, offer_number, offered_designation_id, offered_department_id,
    offered_base_salary, currency, proposed_join_date, expires_at, status, created_by
) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, 'sent', $11)
RETURNING *;

-- name: GetJobOffer :one
SELECT * FROM job_offers
WHERE id = $1 AND tenant_id = $2 AND company_id = $3;

-- name: MarkJobOfferConverted :one
UPDATE job_offers
SET status = 'accepted', accepted_at = COALESCE(accepted_at, NOW()), converted_employee_id = $4, updated_at = NOW()
WHERE id = $1 AND tenant_id = $2 AND company_id = $3
RETURNING *;

-- ======================== B. PERFORMANCE ========================

-- name: CreatePerformanceCycle :one
INSERT INTO performance_cycles (tenant_id, company_id, code, name, start_date, end_date, status, created_by)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
RETURNING *;

-- name: ListPerformanceCycles :many
SELECT * FROM performance_cycles
WHERE tenant_id = $1 AND company_id = $2
ORDER BY start_date DESC LIMIT $3 OFFSET $4;

-- name: CreatePerformanceRating :one
INSERT INTO performance_ratings (tenant_id, company_id, code, label, min_score, max_score)
VALUES ($1, $2, $3, $4, $5, $6)
RETURNING *;

-- name: CreatePerformanceGoal :one
INSERT INTO performance_goals (
    tenant_id, company_id, performance_cycle_id, employee_id, title, description, weight_percent, target_value, progress_percent, status
) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, 'active')
RETURNING *;

-- name: ListPerformanceGoals :many
SELECT * FROM performance_goals
WHERE tenant_id = $1 AND company_id = $2
  AND (sqlc.narg('employee_id')::uuid IS NULL OR employee_id = sqlc.narg('employee_id')::uuid)
ORDER BY created_at DESC LIMIT $3 OFFSET $4;

-- name: CreatePerformanceReview :one
INSERT INTO performance_reviews (
    tenant_id, company_id, performance_cycle_id, employee_id, reviewer_employee_id, status
) VALUES ($1, $2, $3, $4, $5, 'self_review')
RETURNING *;

-- name: GetPerformanceReview :one
SELECT * FROM performance_reviews
WHERE id = $1 AND tenant_id = $2 AND company_id = $3;

-- name: UpdatePerformanceReviewScore :one
UPDATE performance_reviews
SET final_score = $4, performance_rating_id = $5, summary = $6,
    status = sqlc.arg('status')::varchar(24),
    completed_at = CASE WHEN sqlc.arg('status')::varchar(24) = 'completed' THEN NOW() ELSE completed_at END,
    updated_at = NOW()
WHERE id = $1 AND tenant_id = $2 AND company_id = $3
RETURNING *;

-- name: CreatePerformanceReviewDetail :one
INSERT INTO performance_review_details (
    tenant_id, performance_review_id, performance_goal_id, criterion_name, weight_percent, self_score, manager_score, comments
) VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
RETURNING *;

-- name: CreatePerformanceFeedback :one
INSERT INTO performance_feedback (
    tenant_id, performance_review_id, author_employee_id, feedback_type, content, is_anonymous
) VALUES ($1, $2, $3, $4, $5, $6)
RETURNING *;

-- name: ListPerformanceFeedback :many
SELECT * FROM performance_feedback
WHERE tenant_id = $1 AND performance_review_id = $2
ORDER BY created_at ASC;

-- ======================== C. EXPENSE ========================

-- name: CreateExpenseCategory :one
INSERT INTO expense_categories (tenant_id, company_id, code, name, max_amount_limit, requires_receipt)
VALUES ($1, $2, $3, $4, $5, $6)
RETURNING *;

-- name: GetExpenseCategory :one
SELECT * FROM expense_categories
WHERE id = $1 AND tenant_id = $2 AND company_id = $3 AND deleted_at IS NULL;

-- name: ListExpenseCategories :many
SELECT * FROM expense_categories
WHERE tenant_id = $1 AND company_id = $2 AND deleted_at IS NULL
ORDER BY name ASC;

-- name: CreateExpenseClaim :one
INSERT INTO expense_claims (
    tenant_id, company_id, employee_id, claim_number, title, currency, total_claimed_amount, status, created_by
) VALUES ($1, $2, $3, $4, $5, $6, $7, 'draft', $8)
RETURNING *;

-- name: GetExpenseClaim :one
SELECT * FROM expense_claims
WHERE id = $1 AND tenant_id = $2 AND company_id = $3;

-- name: ListExpenseClaims :many
SELECT * FROM expense_claims
WHERE tenant_id = $1 AND company_id = $2
  AND (sqlc.narg('visible_ids')::uuid[] IS NULL OR employee_id = ANY(sqlc.narg('visible_ids')::uuid[]))
  AND (sqlc.narg('employee_id')::uuid IS NULL OR employee_id = sqlc.narg('employee_id')::uuid)
ORDER BY created_at DESC LIMIT $3 OFFSET $4;

-- name: CreateExpenseClaimItem :one
INSERT INTO expense_claim_items (
    tenant_id, expense_claim_id, expense_category_id, expense_date, merchant_name, description, claimed_amount
) VALUES ($1, $2, $3, $4, $5, $6, $7)
RETURNING *;

-- name: CountDuplicateExpenseItem :one
SELECT COUNT(*) FROM expense_claim_items i
JOIN expense_claims c ON c.id = i.expense_claim_id
WHERE c.tenant_id = $1 AND c.company_id = $2 AND c.employee_id = $3
  AND i.expense_date = $4 AND i.claimed_amount = $5
  AND COALESCE(LOWER(i.merchant_name), '') = LOWER($6)
  AND c.status NOT IN ('rejected', 'cancelled');

-- name: UpdateExpenseClaimStatus :one
UPDATE expense_claims
SET status = sqlc.arg('status')::varchar(24),
    total_approved_amount = COALESCE($4, total_approved_amount),
    submitted_at = CASE WHEN sqlc.arg('status')::varchar(24) = 'submitted' THEN NOW() ELSE submitted_at END,
    approved_at = CASE WHEN sqlc.arg('status')::varchar(24) = 'approved' THEN NOW() ELSE approved_at END,
    updated_at = NOW()
WHERE id = $1 AND tenant_id = $2 AND company_id = $3
RETURNING *;

-- name: CreateExpenseReimbursement :one
INSERT INTO expense_reimbursements (
    tenant_id, company_id, expense_claim_id, payroll_run_id, payment_method, paid_amount, payment_reference, paid_by
) VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
RETURNING *;

-- ======================== D. DOCUMENTS ========================

-- name: CreateDocumentCategory :one
INSERT INTO document_categories (tenant_id, company_id, code, name, access_policy, reminder_days_before)
VALUES ($1, $2, $3, $4, $5, $6)
RETURNING *;

-- name: ListDocumentCategories :many
SELECT * FROM document_categories
WHERE tenant_id = $1 AND company_id = $2
ORDER BY name ASC;

-- name: CreateEmployeeDocumentVersion :one
INSERT INTO employee_document_versions (
    tenant_id, employee_document_id, version_number, storage_key, mime_type, file_size_bytes, change_note, uploaded_by
) VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
RETURNING *;

-- name: ListEmployeeDocumentVersions :many
SELECT * FROM employee_document_versions
WHERE tenant_id = $1 AND employee_document_id = $2
ORDER BY version_number DESC;

-- name: ListExpiringDocuments :many
SELECT * FROM employee_documents
WHERE tenant_id = $1 AND company_id = $2 AND deleted_at IS NULL
  AND expires_at IS NOT NULL AND expires_at <= $3
ORDER BY expires_at ASC LIMIT $4;

-- ======================== E. TRAINING ========================

-- name: CreateTrainingProgram :one
INSERT INTO training_programs (tenant_id, company_id, code, title, category, provider, duration_hours, is_mandatory)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
RETURNING *;

-- name: ListTrainingPrograms :many
SELECT * FROM training_programs
WHERE tenant_id = $1 AND company_id = $2
ORDER BY created_at DESC LIMIT $3 OFFSET $4;

-- name: CreateTrainingSession :one
INSERT INTO training_sessions (
    tenant_id, company_id, training_program_id, session_code, instructor, location, start_at, end_at, capacity
) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
RETURNING *;

-- name: EnrollEmployeeInTraining :one
INSERT INTO training_enrollments (tenant_id, company_id, training_session_id, employee_id, status)
VALUES ($1, $2, $3, $4, 'enrolled')
RETURNING *;

-- name: UpdateTrainingEnrollment :one
UPDATE training_enrollments
SET status = sqlc.arg('status')::varchar(24),
    score = COALESCE($4, score),
    completed_at = CASE WHEN sqlc.arg('status')::varchar(24) = 'completed' THEN NOW() ELSE completed_at END,
    updated_at = NOW()
WHERE id = $1 AND tenant_id = $2 AND company_id = $3
RETURNING *;

-- name: CreateEmployeeCertification :one
INSERT INTO employee_certifications (
    tenant_id, company_id, employee_id, training_program_id, name, issuing_authority, credential_number, issued_at, expires_at, storage_key
) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)
RETURNING *;

-- name: ListExpiringCertifications :many
SELECT * FROM employee_certifications
WHERE tenant_id = $1 AND company_id = $2
  AND expires_at IS NOT NULL AND expires_at <= $3
ORDER BY expires_at ASC LIMIT $4;

-- ======================== F. REPORTS & ANALYTICS ========================

-- name: ReportHeadcountByStatus :many
SELECT status, COUNT(*)::bigint AS total
FROM employees
WHERE tenant_id = $1 AND company_id = $2 AND deleted_at IS NULL
GROUP BY status;

-- name: ReportAttendanceSummary :many
SELECT status, COUNT(*)::bigint AS total, COALESCE(SUM(late_minutes), 0)::bigint AS total_late_minutes, COALESCE(SUM(overtime_minutes), 0)::bigint AS total_overtime_minutes
FROM attendance_records
WHERE tenant_id = $1 AND company_id = $2 AND work_date BETWEEN $3 AND $4
GROUP BY status;

-- name: ReportLeaveSummary :many
SELECT status, COUNT(*)::bigint AS total_applications, COALESCE(SUM(total_days), 0)::numeric(12,2) AS total_days
FROM leave_applications
WHERE tenant_id = $1 AND company_id = $2 AND start_date BETWEEN $3 AND $4
GROUP BY status;

-- name: ReportPayrollSummary :one
SELECT COUNT(*)::bigint AS total_runs,
       COALESCE(SUM(total_gross), 0)::numeric(15,2) AS total_gross,
       COALESCE(SUM(total_deductions), 0)::numeric(15,2) AS total_deductions,
       COALESCE(SUM(total_net), 0)::numeric(15,2) AS total_net
FROM payroll_runs
WHERE tenant_id = $1 AND company_id = $2 AND status = 'finalized';

-- name: ReportRecruitmentFunnel :many
SELECT stage, COUNT(*)::bigint AS total
FROM job_applicants
WHERE tenant_id = $1 AND company_id = $2
GROUP BY stage;

-- name: ReportPerformanceSummary :many
SELECT status, COUNT(*)::bigint AS total, COALESCE(AVG(final_score), 0)::numeric(4,2) AS avg_score
FROM performance_reviews
WHERE tenant_id = $1 AND company_id = $2
GROUP BY status;

-- name: ReportExpenseSummary :many
SELECT status, COUNT(*)::bigint AS total_claims,
       COALESCE(SUM(total_claimed_amount), 0)::numeric(15,2) AS total_claimed,
       COALESCE(SUM(total_approved_amount), 0)::numeric(15,2) AS total_approved
FROM expense_claims
WHERE tenant_id = $1 AND company_id = $2
GROUP BY status;

-- name: ReportTrainingSummary :many
SELECT status, COUNT(*)::bigint AS total_enrollments
FROM training_enrollments
WHERE tenant_id = $1 AND company_id = $2
GROUP BY status;
