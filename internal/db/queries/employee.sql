-- Example SQLC queries: Identity & Employee Directory

-- name: GetUserByEmail :one
SELECT id, tenant_id, email, password_hash, full_name, is_active, must_change_password
FROM users
WHERE tenant_id = $1 AND LOWER(email) = LOWER($2) AND deleted_at IS NULL;

-- name: ListUserRolesByCompany :many
SELECT r.id, r.code, r.name, r.data_scope
FROM user_roles ur
JOIN roles r ON r.id = ur.role_id AND r.deleted_at IS NULL
WHERE ur.user_id = $1
  AND (ur.company_id = $2 OR ur.company_id IS NULL);

-- name: ListActiveEmployeesByCompany :many
SELECT e.id, e.employee_number, e.first_name, e.last_name, e.work_email,
       e.status, e.hire_date, d.name AS department_name, g.name AS designation_name
FROM employees e
LEFT JOIN departments d ON d.id = e.department_id
LEFT JOIN designations g ON g.id = e.designation_id
WHERE e.company_id = $1 AND e.deleted_at IS NULL
ORDER BY e.employee_number ASC
LIMIT $2 OFFSET $3;
