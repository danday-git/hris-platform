-- Phase 5 Module B: Employee Management & Lifecycle SQLC Queries

-- name: ListEmployees :many
SELECT id, tenant_id, company_id, user_id, employee_number,
       first_name, last_name, preferred_name, date_of_birth, gender, marital_status,
       nationality, national_id_nik, tax_id_npwp, ptkp_status, work_email, personal_email,
       branch_id, work_location_id, department_id, designation_id, job_position_id, grade_id, employment_type_id,
       hire_date, probation_end_date, termination_date, status, created_at, updated_at
FROM employees
WHERE tenant_id = $1
  AND (sqlc.narg('visible_ids')::uuid[] IS NULL OR id = ANY(sqlc.narg('visible_ids')::uuid[]))
  AND company_id = $2
  AND deleted_at IS NULL
  AND (sqlc.narg('status')::text IS NULL OR status = sqlc.narg('status'))
  AND (sqlc.narg('department_id')::uuid IS NULL OR department_id = sqlc.narg('department_id'))
  AND (sqlc.narg('branch_id')::uuid IS NULL OR branch_id = sqlc.narg('branch_id'))
  AND (
    sqlc.narg('search')::text IS NULL
    OR LOWER(first_name || ' ' || last_name) LIKE '%' || LOWER(sqlc.narg('search')) || '%'
    OR LOWER(employee_number) LIKE '%' || LOWER(sqlc.narg('search')) || '%'
    OR LOWER(work_email) LIKE '%' || LOWER(sqlc.narg('search')) || '%'
  )
ORDER BY employee_number ASC
LIMIT $3 OFFSET $4;

-- name: CountEmployees :one
SELECT COUNT(*)::bigint
FROM employees
WHERE tenant_id = $1
  AND (sqlc.narg('visible_ids')::uuid[] IS NULL OR id = ANY(sqlc.narg('visible_ids')::uuid[]))
  AND company_id = $2
  AND deleted_at IS NULL
  AND (sqlc.narg('status')::text IS NULL OR status = sqlc.narg('status'))
  AND (sqlc.narg('department_id')::uuid IS NULL OR department_id = sqlc.narg('department_id'))
  AND (sqlc.narg('branch_id')::uuid IS NULL OR branch_id = sqlc.narg('branch_id'))
  AND (
    sqlc.narg('search')::text IS NULL
    OR LOWER(first_name || ' ' || last_name) LIKE '%' || LOWER(sqlc.narg('search')) || '%'
    OR LOWER(employee_number) LIKE '%' || LOWER(sqlc.narg('search')) || '%'
    OR LOWER(work_email) LIKE '%' || LOWER(sqlc.narg('search')) || '%'
  );

-- name: GetEmployeeByID :one
SELECT id, tenant_id, company_id, user_id, employee_number,
       first_name, last_name, preferred_name, date_of_birth, gender, marital_status,
       nationality, national_id_nik, tax_id_npwp, ptkp_status, work_email, personal_email,
       branch_id, work_location_id, department_id, designation_id, job_position_id, grade_id, employment_type_id,
       hire_date, probation_end_date, termination_date, status, created_at, updated_at
FROM employees
WHERE id = $1 AND tenant_id = $2 AND company_id = $3 AND deleted_at IS NULL;

-- name: CreateEmployee :one
INSERT INTO employees (
    tenant_id, company_id, user_id, employee_number,
    first_name, last_name, preferred_name, date_of_birth, gender, marital_status,
    nationality, national_id_nik, tax_id_npwp, ptkp_status, work_email, personal_email,
    branch_id, work_location_id, department_id, designation_id, job_position_id, grade_id, employment_type_id,
    hire_date, probation_end_date, status, created_by, updated_by
) VALUES (
    $1, $2, $3, UPPER($4),
    $5, $6, $7, $8, $9, $10,
    $11, $12, $13, $14, LOWER($15), $16,
    $17, $18, $19, $20, $21, $22, $23,
    $24, $25, $26, $27, $27
)
RETURNING id, tenant_id, company_id, user_id, employee_number,
          first_name, last_name, preferred_name, date_of_birth, gender, marital_status,
          nationality, national_id_nik, tax_id_npwp, ptkp_status, work_email, personal_email,
          branch_id, work_location_id, department_id, designation_id, job_position_id, grade_id, employment_type_id,
          hire_date, probation_end_date, termination_date, status, created_at, updated_at;

-- name: UpdateEmployeeProfile :one
UPDATE employees
SET first_name = COALESCE(sqlc.narg('first_name'), first_name),
    last_name = COALESCE(sqlc.narg('last_name'), last_name),
    preferred_name = COALESCE(sqlc.narg('preferred_name'), preferred_name),
    marital_status = COALESCE(sqlc.narg('marital_status'), marital_status),
    national_id_nik = COALESCE(sqlc.narg('national_id_nik'), national_id_nik),
    tax_id_npwp = COALESCE(sqlc.narg('tax_id_npwp'), tax_id_npwp),
    ptkp_status = COALESCE(sqlc.narg('ptkp_status'), ptkp_status),
    personal_email = COALESCE(sqlc.narg('personal_email'), personal_email),
    updated_by = $4,
    updated_at = NOW()
WHERE id = $1 AND tenant_id = $2 AND company_id = $3 AND deleted_at IS NULL
RETURNING id, tenant_id, company_id, user_id, employee_number,
          first_name, last_name, preferred_name, date_of_birth, gender, marital_status,
          nationality, national_id_nik, tax_id_npwp, ptkp_status, work_email, personal_email,
          branch_id, work_location_id, department_id, designation_id, job_position_id, grade_id, employment_type_id,
          hire_date, probation_end_date, termination_date, status, created_at, updated_at;

-- name: UpdateEmployeePlacementAndStatus :one
UPDATE employees
SET company_id = $4,
    branch_id = $5,
    work_location_id = $6,
    department_id = $7,
    designation_id = $8,
    job_position_id = $9,
    grade_id = $10,
    employment_type_id = $11,
    status = $12,
    termination_date = $13,
    updated_by = $14,
    updated_at = NOW()
WHERE id = $1 AND tenant_id = $2 AND company_id = $3 AND deleted_at IS NULL
RETURNING id, tenant_id, company_id, user_id, employee_number,
          first_name, last_name, preferred_name, date_of_birth, gender, marital_status,
          nationality, national_id_nik, tax_id_npwp, ptkp_status, work_email, personal_email,
          branch_id, work_location_id, department_id, designation_id, job_position_id, grade_id, employment_type_id,
          hire_date, probation_end_date, termination_date, status, created_at, updated_at;

-- name: GetEmployeeForLifecycle :one
SELECT company_id, branch_id, work_location_id, department_id, designation_id,
       job_position_id, grade_id, employment_type_id, hire_date, termination_date, status
FROM employees
WHERE id = $1 AND tenant_id = $2 AND company_id = $3 AND deleted_at IS NULL
FOR UPDATE;

-- name: CompleteHirePlacement :execrows
UPDATE employee_employment_histories
SET branch_id = $1, work_location_id = $2, department_id = $3, designation_id = $4,
    job_position_id = $5, grade_id = $6, employment_type_id = $7
WHERE tenant_id = $8 AND company_id = $9 AND employee_id = $10
  AND change_type = 'hire' AND effective_from = $11 AND effective_to IS NULL
  AND (branch_id IS NULL OR branch_id = $1)
  AND (work_location_id IS NULL OR work_location_id = $2)
  AND (department_id IS NULL OR department_id = $3)
  AND (designation_id IS NULL OR designation_id = $4)
  AND (job_position_id IS NULL OR job_position_id = $5)
  AND (grade_id IS NULL OR grade_id = $6)
  AND (employment_type_id IS NULL OR employment_type_id = $7);

-- Employment & Status Histories (Effective-dated, immutable)
-- name: CloseActiveEmploymentHistory :exec
UPDATE employee_employment_histories
SET effective_to = ($2::date - INTERVAL '1 day')::date
WHERE employee_id = $1
  AND effective_from < $2
  AND (effective_to IS NULL OR effective_to >= $2);

-- name: InsertEmploymentHistory :one
INSERT INTO employee_employment_histories (
    tenant_id, company_id, employee_id, branch_id, work_location_id,
    department_id, designation_id, job_position_id, grade_id, employment_type_id,
    change_type, effective_from, effective_to, remarks, created_by
) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15)
RETURNING id, tenant_id, company_id, employee_id, branch_id, work_location_id,
          department_id, designation_id, job_position_id, grade_id, employment_type_id,
          change_type, effective_from, effective_to, remarks, created_at;

-- name: ListEmploymentHistories :many
SELECT id, tenant_id, company_id, employee_id, branch_id, work_location_id,
       department_id, designation_id, job_position_id, grade_id, employment_type_id,
       change_type, effective_from, effective_to, remarks, created_at
FROM employee_employment_histories
WHERE employee_id = $1 AND tenant_id = $2 AND company_id = $3
ORDER BY effective_from DESC;

-- name: InsertEmployeeStatusHistory :one
INSERT INTO employee_status_histories (tenant_id, company_id, employee_id, from_status, to_status, effective_date, reason, changed_by)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
RETURNING id, tenant_id, company_id, employee_id, from_status, to_status, effective_date, reason, created_at;

-- name: ListEmployeeStatusHistories :many
SELECT id, tenant_id, company_id, employee_id, from_status, to_status, effective_date, reason, created_at
FROM employee_status_histories
WHERE employee_id = $1 AND tenant_id = $2 AND company_id = $3
ORDER BY effective_date DESC, created_at DESC;

-- name: InsertEmployeeTransfer :one
INSERT INTO employee_transfers (
    tenant_id, employee_id, from_company_id, to_company_id,
    from_branch_id, to_branch_id, from_department_id, to_department_id,
    from_designation_id, to_designation_id, effective_date, status, reason, created_by, updated_by
) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $14)
RETURNING id, tenant_id, employee_id, from_company_id, to_company_id, from_branch_id, to_branch_id, from_department_id, to_department_id, from_designation_id, to_designation_id, effective_date, status, reason, created_at;

-- name: ListEmployeeTransfers :many
SELECT id, tenant_id, employee_id, from_company_id, to_company_id, from_branch_id, to_branch_id, from_department_id, to_department_id, from_designation_id, to_designation_id, effective_date, status, reason, created_at
FROM employee_transfers
WHERE employee_id = $1 AND tenant_id = $2 AND (from_company_id = $3 OR to_company_id = $3)
ORDER BY effective_date DESC;

-- Employee Sub-entities: Addresses, Emergency Contacts, Dependents, Educations, Experiences, Documents
-- name: CreateEmployeeAddress :one
INSERT INTO employee_addresses (tenant_id, employee_id, address_type, street_line1, street_line2, city, province, postal_code, country_code, is_primary)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)
RETURNING *;

-- name: ListEmployeeAddresses :many
SELECT * FROM employee_addresses WHERE employee_id = $1 AND tenant_id = $2 AND deleted_at IS NULL ORDER BY is_primary DESC, created_at DESC;

-- name: CreateEmployeeEmergencyContact :one
INSERT INTO employee_emergency_contacts (tenant_id, employee_id, full_name, relationship, phone, alt_phone, address, priority)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
RETURNING *;

-- name: ListEmployeeEmergencyContacts :many
SELECT * FROM employee_emergency_contacts WHERE employee_id = $1 AND tenant_id = $2 AND deleted_at IS NULL ORDER BY priority ASC;

-- name: CreateEmployeeDependent :one
INSERT INTO employee_dependents (tenant_id, employee_id, full_name, relationship, date_of_birth, national_id_nik, is_tax_dependent, is_bpjs_covered)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
RETURNING *;

-- name: ListEmployeeDependents :many
SELECT * FROM employee_dependents WHERE employee_id = $1 AND tenant_id = $2 AND deleted_at IS NULL ORDER BY created_at ASC;

-- name: CreateEmployeeEducation :one
INSERT INTO employee_educations (tenant_id, employee_id, institution_name, degree_level, field_of_study, start_year, end_year, gpa)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
RETURNING *;

-- name: ListEmployeeEducations :many
SELECT * FROM employee_educations WHERE employee_id = $1 AND tenant_id = $2 AND deleted_at IS NULL ORDER BY end_year DESC NULLS FIRST;

-- name: CreateEmployeeExperience :one
INSERT INTO employee_experiences (tenant_id, employee_id, company_name, job_title, start_date, end_date, responsibilities)
VALUES ($1, $2, $3, $4, $5, $6, $7)
RETURNING *;

-- name: ListEmployeeExperiences :many
SELECT * FROM employee_experiences WHERE employee_id = $1 AND tenant_id = $2 AND deleted_at IS NULL ORDER BY start_date DESC;

-- name: CreateEmployeeDocument :one
INSERT INTO employee_documents (tenant_id, company_id, employee_id, document_type, document_number, title, storage_key, mime_type, file_size_bytes, issued_at, expires_at, created_by)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12)
RETURNING *;

-- name: ListEmployeeDocuments :many
SELECT d.* FROM employee_documents d
WHERE d.employee_id = $1 AND d.tenant_id = $2 AND d.company_id = $3 AND d.deleted_at IS NULL
AND (sqlc.arg(hr_access)::boolean OR EXISTS (
    SELECT 1 FROM document_categories c JOIN employees e ON e.tenant_id=c.tenant_id AND e.company_id=c.company_id
    WHERE c.tenant_id=d.tenant_id AND c.company_id=d.company_id AND lower(c.code)=d.document_type
    AND e.id=d.employee_id AND e.deleted_at IS NULL AND c.access_policy='employee_self'
    AND e.user_id=sqlc.arg(viewer)::uuid
)) ORDER BY d.created_at DESC;
