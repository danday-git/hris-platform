# RUKUNO - Phase 5: Organization & Employee Management

## 1. Overview
Phase 5 implements **Module A (Organization Management)** and **Module B (Employee Management & Lifecycle)** on top of the Phase 2 PostgreSQL 17 schema, Phase 3 core foundation, and Phase 4 IAM RBAC/company-scoping layer.

## 2. Module A: Organization Management (`internal/modules/organization`)
- **Entities**: Companies, Branches, Work Locations (with optional geofence coordinates and radius), Departments (with nested parent-child hierarchy), Designations, Employment Types, Employee Grades, Job Positions, and effective-dated Reporting Relationships.
- **Multi-Company Enforcement**: Every company-scoped endpoint requires a verified `X-Company-ID` header checked by Phase 4 IAM `Authenticate` middleware, and every SQLC query filters by `(tenant_id, company_id)`.
- **Reporting Cycle Protection**: `AssignReportingRelationship` loads active direct-reporting edges inside a PostgreSQL transaction and runs `DetectCycle` before closing the prior reporting edge and inserting the new relationship, rejecting self-loops and multi-hop cycles with `422 Unprocessable Entity` (`REPORTING_CYCLE`).

## 3. Module B: Employee Management & Lifecycle (`internal/modules/employee`)
- **Employee Master & Sub-Entities**: Personal/employment profile, addresses, emergency contacts, dependents (with tax/BPJS flags), education history, work experience, and employee documents.
- **Business Rules**:
  - `employee_number` and `work_email` are unique per active employee within `company_id`.
  - Every employee references a valid company belonging to the tenant.
  - All 9 lifecycle operations (`onboarding` via create, `activate`, `transfer`, `promote`, `demote`, `suspend`, `resign`, `terminate`, `rehire`) run inside PostgreSQL transactions that close prior effective-dated rows in `employee_employment_histories`, append immutable new history rows and `employee_status_histories`, and record `employee_transfers`.
  - Termination and resignation never delete employee records.
- **Sensitive Data Protection**: `national_id_nik`, `tax_id_npwp`, `date_of_birth`, and `personal_email` are masked/redacted unless the caller holds `employees:pii:read` or is viewing their own linked employee record.
- **Bulk Import & Export**:
  - `POST /api/v1/employees/import`: CSV bulk import with row-level validation and per-row error reporting inside the authorized company boundary.
  - `GET /api/v1/employees/export?format=csv|xlsx`: CSV and Excel (`.xlsx` via `excelize/v2`) exports that enforce PII masking.
- **Audit Logging**: Organization mutations, employee creation/updates, documents, bulk imports, and all lifecycle transitions emit immutable `audit_logs` records.

## 4. Permissions
- `org:read`, `org:write`
- `employees:read`, `employees:write`, `employees:pii:read`

## 5. Verification
Verified with `go test -count=1 -race ./...` against PostgreSQL 17:
- Reporting cycle detection (unit + integration)
- Multi-company isolation (`403` for unauthorized company)
- Nested department hierarchy
- Duplicate `employee_number` rejection (`409`)
- PII masking vs `employees:pii:read`
- Full employee lifecycle chain (`onboarding -> activate -> promote -> transfer -> suspend -> activate -> terminate -> rehire`) with preserved employment history and transfer records
- Bulk CSV import (valid + invalid rows) and CSV/Excel (`.xlsx`) exports
