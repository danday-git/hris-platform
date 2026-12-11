# Rukuno Phase 10: Advanced HR Modules

## 1. Modules Implemented

1. **Recruitment Management**: job requisitions, job openings, candidate profiles, duplicate application prevention (`UNIQUE (job_opening_id, candidate_profile_id)`), pipeline transitions, interview scheduling & feedback, job offers, candidate PII masking (`mask_pii=true`), and transactional offer-to-employee onboarding conversion (`POST /api/v1/recruitment/offers/{id}/convert`).
2. **Performance Management**: configurable performance cycles, weighted goals/KPIs, self/manager reviews, final scoring & history preservation, and anonymous peer feedback with author redaction for non-privileged viewers.
3. **Expense Management**: company-scoped expense categories with configurable `max_amount_limit`, duplicate claim item detection (same employee, date, merchant, and amount), submission/approval transitions, and reimbursement recording (`bank_transfer`, `payroll`, `cash`).
4. **Employee Documents**: document categories with access policy (`employee_self`, `manager_and_hr`, `hr_only`), immutable version history (`employee_document_versions`), object storage key references, and expiring document queries (`GET /api/v1/documents/expiring?days=30`).
5. **Training & Development**: training programs, instructor-led sessions, employee enrollments, completion & scoring, and employee certifications with expiry tracking.
6. **Reports & Analytics**: single company-scoped endpoint (`GET /api/v1/reports/overview`) aggregating headcount, attendance (late/overtime), leave, finalized payroll totals, recruitment funnel, performance scores, expense claims, and training enrollments.

## 2. Database Migration

- Added `migrations/000013_create_training_and_document_extensions.{up,down}.sql` for `document_categories`, `employee_document_versions`, `training_programs`, `training_sessions`, `training_enrollments`, and `employee_certifications`.
- Reused Phase 2 migrations `000009` (Recruitment), `000010` (Performance), `000011` (Expense), and `000003` (`employee_documents`) without modifying approved schemas.

## 3. Authorization & Audit

- Every endpoint requires JWT authentication, `X-Company-ID` company scoping, and granular RBAC permissions (`recruitment:*`, `performance:*`, `expense:*`, `documents:*`, `training:*`, `reports:read`).
- Mutating lifecycle actions record immutable audit events in `audit_logs`.
