-- name: PermissionScopes :many
SELECT DISTINCT r.data_scope
FROM user_roles ur
JOIN roles r ON r.id=ur.role_id AND r.tenant_id=ur.tenant_id AND r.deleted_at IS NULL
JOIN role_permissions rp ON rp.role_id=r.id
JOIN permissions p ON p.id=rp.permission_id
WHERE ur.tenant_id=$1 AND ur.user_id=$2 AND p.code=$3
  AND (ur.company_id IS NULL OR ur.company_id=sqlc.narg('company_id')::uuid);

-- name: VisibleEmployees :many
SELECT e.id
FROM employees me JOIN employees e ON e.tenant_id=me.tenant_id AND e.company_id=me.company_id
WHERE me.tenant_id=$1 AND me.company_id=$2 AND me.user_id=$3
  AND me.deleted_at IS NULL AND e.deleted_at IS NULL
  AND (me.id=e.id OR (sqlc.arg(department)::boolean AND me.department_id=e.department_id)
    OR (sqlc.arg(branch)::boolean AND me.branch_id=e.branch_id));

-- name: ScopedOwner :one
SELECT employee_id FROM (
    SELECT 'attendance' AS kind, id, tenant_id, company_id, employee_id FROM attendance_records
    UNION ALL SELECT 'correction', id, tenant_id, company_id, employee_id FROM attendance_corrections
    UNION ALL SELECT 'leave', id, tenant_id, company_id, employee_id FROM leave_applications
    UNION ALL SELECT 'claim', id, tenant_id, company_id, employee_id FROM expense_claims
    UNION ALL SELECT 'slip', id, tenant_id, company_id, employee_id FROM salary_slips WHERE status='finalized'
) owners
WHERE owners.tenant_id=sqlc.arg(tenant_id)::uuid AND owners.company_id=sqlc.arg(company_id)::uuid
AND owners.id=sqlc.arg(resource_id)::uuid AND owners.kind=sqlc.arg(kind)::text;
