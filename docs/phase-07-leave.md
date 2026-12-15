# Rukuno Phase 7: Leave Management

## Overview
Phase 7 delivers the configurable Leave Management module for **Rukuno** (*Harmony in Every Workplace.*) backed by an immutable append-only transaction ledger (`leave_ledger_entries`), materialized balances (`leave_balances`), company holiday calendars (`holiday_calendars`, `holidays`), and automatic attendance integration (`attendance_records`).

## Architecture
- **SQLC Queries**: `internal/db/queries/leave.sql` -> generated in `internal/db/gen/leave.sql.go`.
- **Calculation & Accrual Engine**: `internal/modules/leave/calculator.go` (`CalculateDays`, `ComputeAccrual`, `ComputeCarryForward`).
- **Leave Service**: `internal/modules/leave/service.go` (allocations, accruals, carry-forward, applications, submit, approve, cancel, immutable ledger entries, balance reconciliation, attendance sync, audit logging).
- **REST API**: `internal/modules/leave/handler.go` mounted under `/api/v1`.

## Immutable Ledger & Balance Reconciliation
Each application must stay within one calendar year. Submit separate requests for December and January. Existing cross-year drafts and pending requests must be cancelled and split before submission or approval. This guard does not repair historical balances. Reconcile any older cross-year approvals with HR.

For half-day leave use one working date, `is_half_day: true` and `half_day_period: morning` or `afternoon`. A type with `requires_attachment` needs a nonblank `attachment_key`, including on a draft. The presence of a key does not verify the contents of the document.

Every balance-affecting action writes an append-only row to `leave_ledger_entries` inside the same PostgreSQL transaction as `leave_balances` reconciliation:
- `allocation`: positive days from annual/period allocation.
- `accrual`: positive days from scheduled `monthly`, `biweekly`, or `annual` accruals.
- `carry_forward`: positive days carried over from prior year, capped by `max_carry_forward_days`.
- `usage`: negative days posted when a leave application is approved.
- `reversal`: positive days posted when an approved leave application is cancelled (historical `usage` row is never deleted or mutated).
- `encashment` / `adjustment`: explicit ledger deltas.

Materialized balance formula:
`available_days = SUM(leave_ledger_entries.days_delta for period_year) - SUM(submitted leave_applications.total_days for period_year)`

## Key Business Rules
1. **Weekend & Holiday Calculation**: `CalculateDays` expands `[start_date, end_date]` and excludes Saturdays, Sundays, and non-optional company holidays unless policy overrides it.
2. **Half-Day Support**: Supported when `leave_types.allow_half_day = TRUE`, producing `0.50` day with `morning` or `afternoon` period.
3. **Supporting Documents**: Enforced when `leave_types.requires_attachment = TRUE` (for example, medical certificates for sick leave).
4. **Negative Balance Policy**: Blocked (`422 INSUFFICIENT_BALANCE`) unless `leave_types.allow_negative_balance = TRUE` (for example, unpaid leave).
5. **Overlap Prevention**: Checks `leave_application_days` against existing `submitted` or `approved` applications (`409 LEAVE_CONFLICT`).
6. **Attendance Integration**: Approving a leave application upserts unlocked `attendance_records` for each approved leave date with `status = 'on_leave'`.

## REST Endpoints (`/api/v1`)
- `GET /leave/types` & `POST /leave/types`
- `GET /leave/balances`
- `POST /leave/allocations`
- `POST /leave/accruals`
- `POST /leave/carry-forward`
- `GET /leave/ledger`
- `POST /leave/applications` & `GET /leave/applications`
- `POST /leave/applications/{id}/submit`
- `POST /leave/applications/{id}/approve`
- `POST /leave/applications/{id}/cancel`
- `POST /holidays/calendars` & `POST /holidays`

## Verification
Unit and PostgreSQL 17 integration tests (`internal/modules/leave/phase7_test.go`) verify all 10 acceptance scenarios:
1. Annual leave allocation, application, and approval.
2. Sick leave supporting-document enforcement.
3. Unpaid leave negative-balance allowance.
4. Half-day leave (`0.50` day) draft -> submit -> approve flow.
5. Multi-day leave calculation.
6. Holiday and weekend exclusion calculation.
7. Year-end carry forward capped at `max_carry_forward_days`.
8. Periodic leave accrual (`monthly`, `biweekly`).
9. Approved leave cancellation via immutable `reversal` ledger entry.
10. Ledger-to-balance reconciliation and `attendance_records` (`on_leave`) sync.
