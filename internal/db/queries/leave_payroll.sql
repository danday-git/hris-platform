-- Example SQLC queries: Leave Ledger & Payroll Configuration

-- name: AppendLeaveLedgerEntry :one
INSERT INTO leave_ledger_entries (
    tenant_id, company_id, employee_id, leave_type_id,
    entry_type, days_delta, effective_date, reference_type, reference_id, notes, created_by
) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)
RETURNING *;

-- name: ComputeEmployeeLeaveBalanceFromLedger :one
SELECT COALESCE(SUM(days_delta), 0)::numeric(6,2) AS available_days
FROM leave_ledger_entries
WHERE company_id = $1
  AND employee_id = $2
  AND leave_type_id = $3
  AND (expires_on IS NULL OR expires_on >= $4);

-- name: GetEffectiveTaxRateTER :one
SELECT id, rate_percent, regulation_ref
FROM tax_configurations
WHERE country_code = 'ID'
  AND scheme = 'pph21_ter'
  AND ter_category = $1
  AND min_income <= $2
  AND (max_income IS NULL OR max_income >= $2)
  AND effective_from <= $3
  AND (effective_to IS NULL OR effective_to >= $3)
ORDER BY effective_from DESC
LIMIT 1;

-- name: GetEffectiveBPJSConfigs :many
SELECT id, program_code, employer_rate_percent, employee_rate_percent, wage_cap_amount, regulation_ref
FROM bpjs_configurations
WHERE effective_from <= $1
  AND (effective_to IS NULL OR effective_to >= $1)
ORDER BY program_code ASC, effective_from DESC;
