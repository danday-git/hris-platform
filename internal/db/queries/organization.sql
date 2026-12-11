-- Phase 5 Module A: Organization Management SQLC Queries

-- Companies
-- name: ListCompaniesByTenant :many
SELECT id, tenant_id, code, name, legal_name, tax_id_npwp, currency, country_code, default_timezone, is_active, created_at, updated_at
FROM companies
WHERE tenant_id = $1 AND deleted_at IS NULL
ORDER BY code ASC;

-- name: GetCompanyByID :one
SELECT id, tenant_id, code, name, legal_name, tax_id_npwp, currency, country_code, default_timezone, is_active, created_at, updated_at
FROM companies
WHERE id = $1 AND tenant_id = $2 AND deleted_at IS NULL;

-- name: CreateCompany :one
INSERT INTO companies (tenant_id, code, name, legal_name, tax_id_npwp, currency, country_code, default_timezone, is_active, created_by, updated_by)
VALUES ($1, UPPER($2), $3, $4, $5, $6, $7, $8, $9, $10, $10)
RETURNING id, tenant_id, code, name, legal_name, tax_id_npwp, currency, country_code, default_timezone, is_active, created_at, updated_at;

-- name: UpdateCompany :one
UPDATE companies
SET name = COALESCE(sqlc.narg('name'), name),
    legal_name = COALESCE(sqlc.narg('legal_name'), legal_name),
    tax_id_npwp = COALESCE(sqlc.narg('tax_id_npwp'), tax_id_npwp),
    default_timezone = COALESCE(sqlc.narg('default_timezone'), default_timezone),
    is_active = COALESCE(sqlc.narg('is_active'), is_active),
    updated_by = $3,
    updated_at = NOW()
WHERE id = $1 AND tenant_id = $2 AND deleted_at IS NULL
RETURNING id, tenant_id, code, name, legal_name, tax_id_npwp, currency, country_code, default_timezone, is_active, created_at, updated_at;

-- Branches
-- name: ListBranchesByCompany :many
SELECT id, tenant_id, company_id, code, name, city, province, country_code, timezone, is_active, created_at, updated_at
FROM branches
WHERE tenant_id = $1 AND company_id = $2 AND deleted_at IS NULL
ORDER BY code ASC;

-- name: CreateBranch :one
INSERT INTO branches (tenant_id, company_id, code, name, city, province, country_code, timezone, is_active, created_by, updated_by)
VALUES ($1, $2, UPPER($3), $4, $5, $6, $7, $8, TRUE, $9, $9)
RETURNING id, tenant_id, company_id, code, name, city, province, country_code, timezone, is_active, created_at, updated_at;

-- Work Locations
-- name: ListWorkLocationsByCompany :many
SELECT id, tenant_id, company_id, branch_id, code, name, address_line, latitude, longitude, geofence_radius_m, timezone, is_remote, is_active, created_at, updated_at
FROM work_locations
WHERE tenant_id = $1 AND company_id = $2 AND deleted_at IS NULL
ORDER BY code ASC;

-- name: CreateWorkLocation :one
INSERT INTO work_locations (tenant_id, company_id, branch_id, code, name, address_line, latitude, longitude, geofence_radius_m, timezone, is_remote, created_by, updated_by)
VALUES ($1, $2, $3, UPPER($4), $5, $6, $7, $8, $9, $10, $11, $12, $12)
RETURNING id, tenant_id, company_id, branch_id, code, name, address_line, latitude, longitude, geofence_radius_m, timezone, is_remote, is_active, created_at, updated_at;

-- Departments
-- name: ListDepartmentsByCompany :many
SELECT id, tenant_id, company_id, parent_id, code, name, cost_center, is_active, created_at, updated_at
FROM departments
WHERE tenant_id = $1 AND company_id = $2 AND deleted_at IS NULL
ORDER BY code ASC;

-- name: GetDepartmentByID :one
SELECT id, tenant_id, company_id, parent_id, code, name, cost_center, is_active, created_at, updated_at
FROM departments
WHERE id = $1 AND tenant_id = $2 AND company_id = $3 AND deleted_at IS NULL;

-- name: CreateDepartment :one
INSERT INTO departments (tenant_id, company_id, parent_id, code, name, cost_center, is_active, created_by, updated_by)
VALUES ($1, $2, $3, UPPER($4), $5, $6, TRUE, $7, $7)
RETURNING id, tenant_id, company_id, parent_id, code, name, cost_center, is_active, created_at, updated_at;

-- Designations
-- name: ListDesignationsByCompany :many
SELECT id, tenant_id, company_id, code, name, description, is_active, created_at, updated_at
FROM designations
WHERE tenant_id = $1 AND company_id = $2 AND deleted_at IS NULL
ORDER BY code ASC;

-- name: CreateDesignation :one
INSERT INTO designations (tenant_id, company_id, code, name, description, is_active, created_by, updated_by)
VALUES ($1, $2, UPPER($3), $4, $5, TRUE, $6, $6)
RETURNING id, tenant_id, company_id, code, name, description, is_active, created_at, updated_at;

-- Employment Types
-- name: ListEmploymentTypesByCompany :many
SELECT id, tenant_id, company_id, code, name, is_fixed_term, is_active, created_at, updated_at
FROM employment_types
WHERE tenant_id = $1 AND company_id = $2 AND deleted_at IS NULL
ORDER BY code ASC;

-- name: CreateEmploymentType :one
INSERT INTO employment_types (tenant_id, company_id, code, name, is_fixed_term, is_active, created_by, updated_by)
VALUES ($1, $2, UPPER($3), $4, $5, TRUE, $6, $6)
RETURNING id, tenant_id, company_id, code, name, is_fixed_term, is_active, created_at, updated_at;

-- Employee Grades
-- name: ListEmployeeGradesByCompany :many
SELECT id, tenant_id, company_id, code, name, level_rank, min_salary, max_salary, is_active, created_at, updated_at
FROM employee_grades
WHERE tenant_id = $1 AND company_id = $2 AND deleted_at IS NULL
ORDER BY level_rank ASC, code ASC;

-- name: CreateEmployeeGrade :one
INSERT INTO employee_grades (tenant_id, company_id, code, name, level_rank, min_salary, max_salary, is_active, created_by, updated_by)
VALUES ($1, $2, UPPER($3), $4, $5, $6, $7, TRUE, $8, $8)
RETURNING id, tenant_id, company_id, code, name, level_rank, min_salary, max_salary, is_active, created_at, updated_at;

-- Job Positions
-- name: ListJobPositionsByCompany :many
SELECT id, tenant_id, company_id, department_id, designation_id, branch_id, grade_id, reports_to_pos_id, code, title, headcount_budget, is_active, created_at, updated_at
FROM job_positions
WHERE tenant_id = $1 AND company_id = $2 AND deleted_at IS NULL
ORDER BY code ASC;

-- name: CreateJobPosition :one
INSERT INTO job_positions (tenant_id, company_id, department_id, designation_id, branch_id, grade_id, reports_to_pos_id, code, title, headcount_budget, is_active, created_by, updated_by)
VALUES ($1, $2, $3, $4, $5, $6, $7, UPPER($8), $9, $10, TRUE, $11, $11)
RETURNING id, tenant_id, company_id, department_id, designation_id, branch_id, grade_id, reports_to_pos_id, code, title, headcount_budget, is_active, created_at, updated_at;

-- Reporting Relationships (active direct edges for cycle detection and org chart)
-- name: ListActiveDirectReportingEdges :many
SELECT employee_id, manager_id
FROM reporting_relationships
WHERE company_id = $1
  AND relationship_type = 'direct'
  AND effective_from <= $2
  AND (effective_to IS NULL OR effective_to >= $2);

-- name: CloseActiveDirectReporting :exec
UPDATE reporting_relationships
SET effective_to = ($3::date - INTERVAL '1 day')::date,
    updated_by = $4,
    updated_at = NOW()
WHERE company_id = $1
  AND employee_id = $2
  AND relationship_type = 'direct'
  AND effective_from < $3
  AND (effective_to IS NULL OR effective_to >= $3);

-- name: CreateReportingRelationship :one
INSERT INTO reporting_relationships (tenant_id, company_id, employee_id, manager_id, relationship_type, effective_from, effective_to, created_by, updated_by)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $8)
RETURNING id, tenant_id, company_id, employee_id, manager_id, relationship_type, effective_from, effective_to, created_at;

-- name: ListReportingRelationshipsByCompany :many
SELECT id, tenant_id, company_id, employee_id, manager_id, relationship_type, effective_from, effective_to, created_at
FROM reporting_relationships
WHERE tenant_id = $1 AND company_id = $2
ORDER BY effective_from DESC;
