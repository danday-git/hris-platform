-- Phase 9: Payroll & Compensation Management (Indonesia PPh 21 TER, BPJS, THR) SQLC Queries

-- Salary Components & Structures
-- name: CreateSalaryComponent :one
INSERT INTO salary_components (
    tenant_id, company_id, code, name, component_type,
    is_taxable, is_fixed_for_thr, is_bpjs_base, is_statutory, display_order
) VALUES ($1, $2, UPPER($3), $4, $5, $6, $7, $8, $9, $10)
RETURNING *;

-- name: CreateSalaryStructure :one
INSERT INTO salary_structures (tenant_id, company_id, code, name, pay_frequency, currency, created_by)
VALUES ($1, $2, UPPER($3), $4, $5, $6, $7)
RETURNING *;

-- name: AddSalaryStructureComponent :one
INSERT INTO salary_structure_components (
    tenant_id, salary_structure_id, salary_component_id, calculation_type, amount, percentage, formula_expression
) VALUES ($1, $2, $3, $4, $5, $6, $7)
RETURNING *;

-- name: ListStructureComponentsWithDetails :many
SELECT ssc.*, sc.code AS component_code, sc.name AS component_name, sc.component_type,
       sc.is_taxable, sc.is_fixed_for_thr, sc.is_bpjs_base, sc.is_statutory
FROM salary_structure_components ssc
JOIN salary_components sc ON sc.id = ssc.salary_component_id
WHERE ssc.tenant_id = $1 AND ssc.salary_structure_id = $2 AND sc.is_active = TRUE AND sc.deleted_at IS NULL
ORDER BY sc.display_order ASC, sc.code ASC;

-- Effective-Dated Salary Assignments
-- name: CreateSalaryAssignment :one
INSERT INTO salary_assignments (
    tenant_id, company_id, employee_id, salary_structure_id,
    base_salary, currency, tax_method, effective_from, effective_to, created_by
) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)
RETURNING *;

-- name: ListActiveSalaryAssignmentsForPeriod :many
SELECT sa.*, e.hire_date, e.termination_date, e.ptkp_status, e.employee_number, e.first_name, e.last_name, e.status AS employee_status
FROM salary_assignments sa
JOIN employees e ON e.id = sa.employee_id
WHERE sa.tenant_id = $1
  AND sa.company_id = $2
  AND e.deleted_at IS NULL
  AND sa.effective_from <= $4
  AND (sa.effective_to IS NULL OR sa.effective_to >= $3)
  AND e.hire_date <= $4
  AND (e.termination_date IS NULL OR e.termination_date >= $3)
ORDER BY e.employee_number ASC, sa.effective_from DESC;

-- Effective-Dated Statutory Configurations (Tax & BPJS - Zero Hardcoded Rates)
-- name: CreateTaxConfiguration :one
INSERT INTO tax_configurations (
    tenant_id, company_id, country_code, scheme, ter_category,
    min_income, max_income, rate_percent, effective_from, effective_to, regulation_ref
) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)
RETURNING *;

-- name: ListEffectiveTaxConfigs :many
SELECT * FROM tax_configurations
WHERE tenant_id = $1
  AND (company_id = $2 OR company_id IS NULL)
  AND scheme = $3
  AND effective_from <= $4
  AND (effective_to IS NULL OR effective_to >= $4)
ORDER BY (CASE WHEN company_id IS NOT NULL THEN 0 ELSE 1 END), ter_category ASC, min_income ASC;

-- name: CreateBPJSConfiguration :one
INSERT INTO bpjs_configurations (
    tenant_id, company_id, program_code, employer_rate_percent, employee_rate_percent,
    wage_cap_amount, effective_from, effective_to, regulation_ref
) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
RETURNING *;

-- name: ListEffectiveBPJSConfigs :many
SELECT DISTINCT ON (program_code) *
FROM bpjs_configurations
WHERE tenant_id = $1
  AND (company_id = $2 OR company_id IS NULL)
  AND effective_from <= $3
  AND (effective_to IS NULL OR effective_to >= $3)
ORDER BY program_code, (CASE WHEN company_id IS NOT NULL THEN 0 ELSE 1 END), effective_from DESC;

-- Attendance & Leave Payroll Inputs
-- name: SumEmployeeOvertimeMinutesForPeriod :one
SELECT COALESCE(SUM(overtime_minutes), 0)::int
FROM attendance_records
WHERE tenant_id = $1
  AND company_id = $2
  AND employee_id = $3
  AND work_date >= $4
  AND work_date <= $5;

-- name: SumEmployeeUnpaidLeaveDaysForPeriod :one
SELECT COALESCE(SUM(lad.day_portion), 0)::numeric(6,2)
FROM leave_application_days lad
JOIN leave_applications la ON la.id = lad.leave_application_id
JOIN leave_types lt ON lt.id = la.leave_type_id
WHERE la.tenant_id = $1
  AND la.company_id = $2
  AND lad.employee_id = $3
  AND la.status = 'approved'
  AND lt.is_paid = FALSE
  AND lad.leave_date >= $4
  AND lad.leave_date <= $5;

-- Payroll Adjustments
-- name: CreatePayrollAdjustment :one
INSERT INTO payroll_adjustments (
    tenant_id, company_id, employee_id, payroll_period_id, salary_component_id,
    reference_slip_id, adjustment_type, amount, reason, status, created_by
) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, 'pending', $10)
RETURNING *;

-- name: ListPendingAdjustmentsForEmployeePeriod :many
SELECT pa.*, sc.code AS component_code, sc.name AS component_name, sc.component_type, sc.is_taxable
FROM payroll_adjustments pa
JOIN salary_components sc ON sc.id = pa.salary_component_id
WHERE pa.tenant_id = $1
  AND pa.company_id = $2
  AND pa.employee_id = $3
  AND pa.payroll_period_id = $4
  AND pa.status = 'pending'
ORDER BY pa.created_at ASC;

-- name: MarkAdjustmentsApplied :exec
UPDATE payroll_adjustments
SET status = 'applied', applied_in_run_id = $5
WHERE tenant_id = $1 AND company_id = $2 AND employee_id = $3 AND payroll_period_id = $4 AND status = 'pending';

-- Payroll Periods
-- name: ListPayrollPeriods :many
SELECT * FROM payroll_periods
WHERE tenant_id = $1 AND company_id = $2
ORDER BY start_date DESC;

-- name: GetPayrollPeriodByID :one
SELECT * FROM payroll_periods
WHERE id = $1 AND tenant_id = $2 AND company_id = $3;

-- name: CreatePayrollPeriod :one
INSERT INTO payroll_periods (tenant_id, company_id, code, name, start_date, end_date, pay_date, status)
VALUES ($1, $2, UPPER($3), $4, $5, $6, $7, 'open')
RETURNING *;

-- Payroll Runs & Workflow
-- name: CreatePayrollRun :one
INSERT INTO payroll_runs (tenant_id, company_id, payroll_period_id, run_code, run_type, include_thr, status, created_by)
VALUES ($1, $2, $3, UPPER($4), $5, $6, 'draft', $7)
RETURNING *;

-- name: ListPayrollRuns :many
SELECT * FROM payroll_runs
WHERE tenant_id = $1 AND company_id = $2
ORDER BY created_at DESC;

-- name: GetPayrollRunByID :one
SELECT * FROM payroll_runs
WHERE id = $1 AND tenant_id = $2 AND company_id = $3;

-- name: GetPayrollRunForUpdate :one
SELECT * FROM payroll_runs
WHERE id = $1 AND tenant_id = $2 AND company_id = $3
FOR UPDATE;

-- name: UpdatePayrollRunTotalsAndStatus :one
UPDATE payroll_runs
SET total_gross = $4,
    total_deductions = $5,
    total_net = $6,
    status = sqlc.arg('status')::varchar(24),
    finalized_at = CASE WHEN sqlc.arg('status')::varchar(24) = 'finalized' THEN NOW() ELSE finalized_at END,
    finalized_by = CASE WHEN sqlc.arg('status')::varchar(24) = 'finalized' THEN $7 ELSE finalized_by END,
    updated_at = NOW()
WHERE id = $1 AND tenant_id = $2 AND company_id = $3
RETURNING *;

-- Draft Recalculation Cleanup (only allowed while run is NOT finalized)
-- name: DeleteDraftSlipComponentsByRun :exec
DELETE FROM salary_slip_components
WHERE salary_slip_components.tenant_id = $1
  AND salary_slip_id IN (SELECT ss.id FROM salary_slips ss WHERE ss.payroll_run_id = $2 AND ss.status = 'draft');

-- name: DeleteDraftSlipsByRun :exec
DELETE FROM salary_slips
WHERE tenant_id = $1 AND payroll_run_id = $2 AND status = 'draft';

-- name: DeletePayrollRunEmployeesByRun :exec
DELETE FROM payroll_run_employees
WHERE tenant_id = $1 AND payroll_run_id = $2;

-- name: InsertPayrollRunEmployee :one
INSERT INTO payroll_run_employees (tenant_id, payroll_run_id, employee_id, salary_assignment_id, status)
VALUES ($1, $2, $3, $4, $5)
RETURNING *;

-- Salary Slips & Components
-- name: InsertSalarySlip :one
INSERT INTO salary_slips (
    tenant_id, company_id, payroll_run_id, payroll_period_id, employee_id, salary_structure_id,
    slip_number, currency, ptkp_status_snapshot, tax_method_snapshot,
    working_days, paid_days, base_salary, thr_amount, gross_pay, total_deductions,
    pph21_tax, bpjs_employee_total, bpjs_employer_total, net_pay, status, calculation_snapshot
) VALUES (
    $1, $2, $3, $4, $5, $6,
    $7, $8, $9, $10,
    $11, $12, $13, $14, $15, $16,
    $17, $18, $19, $20, 'draft', $21
) RETURNING *;

-- name: InsertSalarySlipComponent :one
INSERT INTO salary_slip_components (
    tenant_id, salary_slip_id, salary_component_id, component_code, component_name, component_type, amount
) VALUES ($1, $2, $3, $4, $5, $6, $7)
RETURNING *;

-- name: FinalizeSlipsByRun :exec
UPDATE salary_slips
SET status = 'finalized', finalized_at = NOW()
WHERE tenant_id = $1 AND company_id = $2 AND payroll_run_id = $3 AND status = 'draft';

-- name: ListSalarySlips :many
SELECT * FROM salary_slips
WHERE tenant_id = $1
  AND (sqlc.narg('visible_ids')::uuid[] IS NULL OR employee_id = ANY(sqlc.narg('visible_ids')::uuid[]))
  AND (sqlc.narg('visible_ids')::uuid[] IS NULL OR status='finalized')
  AND company_id = $2
  AND (sqlc.narg('payroll_run_id')::uuid IS NULL OR payroll_run_id = sqlc.narg('payroll_run_id'))
  AND (sqlc.narg('employee_id')::uuid IS NULL OR employee_id = sqlc.narg('employee_id'))
ORDER BY created_at DESC
LIMIT $3 OFFSET $4;

-- name: GetSalarySlipByID :one
SELECT * FROM salary_slips
WHERE id = $1 AND tenant_id = $2 AND company_id = $3;

-- name: ListSalarySlipComponents :many
SELECT * FROM salary_slip_components
WHERE tenant_id = $1 AND salary_slip_id = $2
ORDER BY component_type ASC, component_code ASC;
