# Rukuno Phase 10: Advanced HR Modules

## 1. Modules Implemented

1. **Recruitment Management**: job requisitions, job openings, candidate profiles, duplicate application prevention (`UNIQUE (job_opening_id, candidate_profile_id)`), pipeline transitions, interview scheduling & feedback, job offers, candidate PII masking (`mask_pii=true`), and transactional offer-to-employee onboarding conversion (`POST /api/v1/recruitment/offers/{id}/convert`).
2. **Performance Management**: configurable performance cycles, weighted goals/KPIs, self/manager reviews, final scoring & history preservation, and anonymous peer feedback with author redaction for non-privileged viewers.
3. **Expense Management**: create a draft, submit it, then approve or reject through a linked workflow. Without a published workflow, use direct approval. The claimant cannot approve their own claim. Only approved claims can be reimbursed. Send `payment_method` (`bank_transfer`, `payroll` or `cash`). Recording a reimbursement does not transfer funds.
4. **Employee Documents**: document categories with access policy (`employee_self`, `manager_and_hr`, `hr_only`), immutable version history (`employee_document_versions`), object storage key references, and expiring document queries (`GET /api/v1/documents/expiring?days=30`).
5. **Training & Development**: training programs, instructor-led sessions, employee enrollments, completion & scoring, and employee certifications with expiry tracking.
6. **Reports & Analytics**: `GET /api/v1/reports/overview?from=2026-01-01&to=2026-12-31` applies inclusive dates to attendance, leave, finalized payroll by pay date, and expense claims by UTC creation date. The default is the current UTC year. Invalid or reversed dates return 400. Headcount, recruitment stages, performance and training remain unfiltered summaries.

## 2. Database Migration

- Added `migrations/000013_create_training_and_document_extensions.{up,down}.sql` for `document_categories`, `employee_document_versions`, `training_programs`, `training_sessions`, `training_enrollments`, and `employee_certifications`.
- Reused Phase 2 migrations `000009` (Recruitment), `000010` (Performance), `000011` (Expense), and `000003` (`employee_documents`) without modifying approved schemas.

## 3. Authorization & Audit

- Every endpoint requires JWT authentication, `X-Company-ID` company scoping, and granular RBAC permissions (`recruitment:*`, `performance:*`, `expense:*`, `documents:*`, `training:*`, `reports:read`).
- Mutating lifecycle actions record immutable audit events in `audit_logs`.
