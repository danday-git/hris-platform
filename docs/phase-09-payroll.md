# Rukuno Phase 9: Payroll & Compensation Management

## 1. Documented Indonesian Payroll & Statutory Assumptions
Before implementing the deterministic payroll engine, all regulatory and calculation assumptions are documented below. **No statutory tax or BPJS rates are hardcoded in Go code**; every rate, bracket, and wage cap is stored as an effective-dated record in `tax_configurations` and `bpjs_configurations` so regulatory updates require only inserting a new effective-dated row.

### 1.1 Effective-Dated Statutory Configuration
- **Tax Table (`tax_configurations`)**:
  - `scheme = 'pph21_ter'` (PP 58/2023 and PMK 168/2023 Effective Average Rate / Tarif Efektif Rata-Rata):
    - Category **A**: `TK/0`, `TK/1`, `K/0`
    - Category **B**: `TK/2`, `TK/3`, `K/1`, `K/2`
    - Category **C**: `K/3`
  - Lookup matches `effective_from <= pay_date AND (effective_to IS NULL OR effective_to >= pay_date)` and `min_income <= taxable_gross AND (max_income IS NULL OR taxable_gross <= max_income)`.
  - Company-specific overrides (`company_id = $company`) take precedence over tenant-wide rows (`company_id IS NULL`).
  - **Legal Compliance Notice**: Companies must load and verify the official full PP 58/2023 / PMK 168/2023 TER bracket table and annual December Pasal 17 reconciliation table against current DJP regulations before production payroll disbursement.
- **BPJS Table (`bpjs_configurations`)**:
  - Effective-dated per `program_code` (`bpjs_kes`, `jht`, `jp`, `jkm`, `jkk_very_low` .. `jkk_very_high`) with `employer_rate_percent`, `employee_rate_percent`, and optional `wage_cap_amount`.
  - When `wage_cap_amount` is present (for example BPJS Kesehatan cap or JP wage cap updated annually by BPJS Ketenagakerjaan), the contribution base is `min(bpjs_base_wage, wage_cap_amount)`.
  - Employer contributions for `bpjs_kes`, `jkk_*`, and `jkm` are included in taxable gross income for PPh 21 TER per PMK 168/2023; `jht` and `jp` employer contributions are not added to monthly TER taxable gross.

### 1.2 Earnings, Proration, Unpaid Leave, Overtime & THR
- **Working Days & Proration**:
  - For active employees working the full period: `proration_factor = 1.0`.
  - For mid-period hires (`hire_date > period.start_date`) or terminations (`termination_date < period.end_date`): `active_days` is clamped to `[max(period.start, hire_date), min(period.end, termination_date)]`, and `proration_factor = paid_days / working_days`.
- **Unpaid Leave Deduction**:
  - Derived from approved unpaid `leave_applications` (`leave_types.is_paid = FALSE`) overlapping the payroll period: `unpaid_deduction = round(base_salary * (unpaid_leave_days / working_days))`.
- **Overtime Calculation (PP 35/2021 / Kepmenaker)**:
  - Hourly base rate: `hourly_wage = fixed_monthly_wage / 173`.
  - Standard workday overtime multiplier: first hour `1.5x`, subsequent hours `2.0x` (calculated per day from approved `attendance_records.overtime_minutes` or explicit overtime hours input).
- **THR (Tunjangan Hari Raya - Permenaker No. 6/2016)**:
  - Included when `payroll_runs.include_thr = TRUE` or `run_type = 'thr'`.
  - Base wage for THR = `base_salary + sum(earnings where is_fixed_for_thr = TRUE)`.
  - Service >= 12 months: `1.0 * thr_base`.
  - Service 1 to < 12 months: `(service_months / 12.0) * thr_base`.
  - Service < 1 month: `0`.
  - THR is taxable under PPh 21 TER in the month paid.
- **Tax Method (`gross`, `gross_up`, `net`)**:
  - `gross`: PPh 21 is deducted from employee net pay.
  - `net`: PPh 21 is borne by employer (not deducted from employee net pay).
  - `gross_up`: Employer adds a tax allowance equal to the computed PPh 21 (converging iteratively or via `tax / (1 - rate)` bounded by TER bracket) so take-home pay equals pre-tax net.
- **Rounding Policy**:
  - IDR monetary amounts are rounded to nearest `1` IDR (or configurable rounding step, default `1` IDR, `math.Round`), with `0.01` precision stored in `NUMERIC(15,2)`.

### 1.3 Immutability, Reproducibility & Audit
- Every calculated `salary_slip` persists a JSONB `calculation_snapshot` containing:
  - `engine_version` (`rukuno-payroll-v2`)
  - Explicit calculation inputs (base salary, working/paid days, overtime, unpaid leave, adjustments, THR)
  - Exact statutory rate snapshots (`tax_configuration_id`, `rate_percent`, `bpjs_configurations`)
- Calculate a `draft` or recalculate a `processing` run before submission. Calculation requires eligible assignments, effective BPJS configuration and a matching PPh 21 TER bracket for each employee. Missing rates are not zero rates. Verify the complete program list, dates, caps, brackets and employee population with Payroll before approving. Configuration presence alone is not regulatory validation.
- One assignment must cover each employee's employed dates in the period. Mid-period salary changes stop calculation for review. Do not extend an assignment to bypass this check.
- Submission, approval and finalization reconcile nonempty draft slips against calculated employees, totals and engine version. Recalculate older draft/processing runs. Replace obsolete pending or approved runs under payroll supervision. Do not alter finalized history.
- Finalization applies only the adjustment IDs, components and amounts captured in the calculation. Changed or cancelled inputs block finalization. Later additions stay pending: recalculate before submission to include them, or review them separately. Reconcile earlier releases against the source payroll, especially runs over 500 slips.
- Once a run reaches `finalized`, its slips become `finalized` and **immutable**; recalculation, edits, or deletion are rejected (`409 PAYROLL_FINALIZED`). Post-finalization corrections must be recorded as auditable `payroll_adjustments` referencing `reference_slip_id` and applied in a subsequent or off-cycle run.

## 2. Architecture
- **SQLC Queries**: `internal/db/queries/payroll.sql` -> `internal/db/gen/payroll.sql.go`.
- **Deterministic Calculation Engine**: `internal/modules/payroll/engine.go` (pure Go, zero DB/HTTP dependencies, explicit inputs & outputs, reproducible snapshot).
- **Payroll Service**: `internal/modules/payroll/service.go` (salary components/structures/assignments, tax/BPJS configs, periods, runs, calculate, submit, approve, finalize, cancel, adjustments, payslips, audit logging).
- **REST API**: `internal/modules/payroll/handler.go` mounted under `/api/v1`.

## 3. REST Endpoints (`/api/v1`)
- `GET` and `POST` on `/payroll/components`, `/payroll/structures`, `/payroll/assignments`, `/payroll/tax-configs`, `/payroll/bpjs-configs` and `/payroll/adjustments` require company-level read and write permissions respectively.
- `GET /payroll/periods`, `POST /payroll/periods`
- `POST /payroll/runs`, `GET /payroll/runs`, `GET /payroll/runs/{id}`
- `POST /payroll/runs/{id}/calculate`
- `POST /payroll/runs/{id}/submit`
- `POST /payroll/runs/{id}/approve`
- `POST /payroll/runs/{id}/finalize`
- `GET /payroll/slips`, `GET /payroll/slips/{id}`
