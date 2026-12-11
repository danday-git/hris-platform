-- RUKUNO HRIS Platform - Complete PostgreSQL 17 Schema (Phase 2)
-- Generated from ordered domain migrations 000001 through 000012.

-- Migration 000001: Identity & Access Management (Domain A)
-- Extensions required for UUID generation and non-overlapping effective-date exclusion constraints.
CREATE EXTENSION IF NOT EXISTS pgcrypto;
CREATE EXTENSION IF NOT EXISTS btree_gist;

CREATE TABLE tenants (
    id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    name        VARCHAR(150) NOT NULL,
    slug        VARCHAR(80)  NOT NULL,
    is_active   BOOLEAN      NOT NULL DEFAULT TRUE,
    created_at  TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    updated_at  TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    deleted_at  TIMESTAMPTZ
);
CREATE UNIQUE INDEX uq_tenants_slug_active ON tenants (LOWER(slug)) WHERE deleted_at IS NULL;

CREATE TABLE users (
    id                UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id         UUID         NOT NULL REFERENCES tenants(id) ON DELETE RESTRICT,
    email             VARCHAR(255) NOT NULL,
    password_hash     TEXT         NOT NULL,
    full_name         VARCHAR(150) NOT NULL,
    is_active         BOOLEAN      NOT NULL DEFAULT TRUE,
    must_change_password BOOLEAN   NOT NULL DEFAULT FALSE,
    last_login_at     TIMESTAMPTZ,
    created_at        TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    updated_at        TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    created_by        UUID         REFERENCES users(id) ON DELETE SET NULL,
    updated_by        UUID         REFERENCES users(id) ON DELETE SET NULL,
    deleted_at        TIMESTAMPTZ
);
CREATE UNIQUE INDEX uq_users_tenant_email_active ON users (tenant_id, LOWER(email)) WHERE deleted_at IS NULL;
CREATE INDEX idx_users_tenant_active ON users (tenant_id, is_active) WHERE deleted_at IS NULL;

CREATE TABLE roles (
    id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id   UUID        NOT NULL REFERENCES tenants(id) ON DELETE RESTRICT,
    code        VARCHAR(64) NOT NULL,
    name        VARCHAR(120) NOT NULL,
    description TEXT,
    data_scope  VARCHAR(24) NOT NULL DEFAULT 'self'
                CHECK (data_scope IN ('self', 'department', 'branch', 'company', 'tenant')),
    is_system   BOOLEAN     NOT NULL DEFAULT FALSE,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    created_by  UUID        REFERENCES users(id) ON DELETE SET NULL,
    updated_by  UUID        REFERENCES users(id) ON DELETE SET NULL,
    deleted_at  TIMESTAMPTZ
);
CREATE UNIQUE INDEX uq_roles_tenant_code_active ON roles (tenant_id, LOWER(code)) WHERE deleted_at IS NULL;

CREATE TABLE permissions (
    id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    code        VARCHAR(100) NOT NULL UNIQUE,
    module      VARCHAR(50)  NOT NULL,
    action      VARCHAR(50)  NOT NULL,
    description TEXT,
    created_at  TIMESTAMPTZ  NOT NULL DEFAULT NOW()
);
CREATE INDEX idx_permissions_module ON permissions (module);

CREATE TABLE role_permissions (
    role_id       UUID        NOT NULL REFERENCES roles(id) ON DELETE CASCADE,
    permission_id UUID        NOT NULL REFERENCES permissions(id) ON DELETE CASCADE,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    created_by    UUID        REFERENCES users(id) ON DELETE SET NULL,
    PRIMARY KEY (role_id, permission_id)
);

-- company_id FK is attached in migration 000002 once companies exists, avoiding circular dependency.
CREATE TABLE user_roles (
    id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id   UUID        NOT NULL REFERENCES tenants(id) ON DELETE RESTRICT,
    user_id     UUID        NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    role_id     UUID        NOT NULL REFERENCES roles(id) ON DELETE CASCADE,
    company_id  UUID,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    created_by  UUID        REFERENCES users(id) ON DELETE SET NULL
);
CREATE UNIQUE INDEX uq_user_roles_scope ON user_roles (user_id, role_id, COALESCE(company_id, '00000000-0000-0000-0000-000000000000'::uuid));
CREATE INDEX idx_user_roles_user_company ON user_roles (user_id, company_id);

CREATE TABLE user_sessions (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id       UUID        NOT NULL REFERENCES tenants(id) ON DELETE RESTRICT,
    user_id         UUID        NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    device_label    VARCHAR(150),
    ip_address      INET,
    user_agent      TEXT,
    last_seen_at    TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    expires_at      TIMESTAMPTZ NOT NULL,
    revoked_at      TIMESTAMPTZ,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CHECK (expires_at > created_at)
);
CREATE INDEX idx_user_sessions_user_active ON user_sessions (user_id, expires_at) WHERE revoked_at IS NULL;

CREATE TABLE refresh_tokens (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id       UUID        NOT NULL REFERENCES tenants(id) ON DELETE RESTRICT,
    user_id         UUID        NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    session_id      UUID        REFERENCES user_sessions(id) ON DELETE CASCADE,
    token_hash      CHAR(64)    NOT NULL UNIQUE,
    family_id       UUID        NOT NULL,
    replaced_by_id  UUID        REFERENCES refresh_tokens(id) ON DELETE SET NULL,
    expires_at      TIMESTAMPTZ NOT NULL,
    revoked_at      TIMESTAMPTZ,
    user_agent      TEXT,
    ip_address      INET,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CHECK (expires_at > created_at)
);
CREATE INDEX idx_refresh_tokens_family ON refresh_tokens (family_id) WHERE revoked_at IS NULL;
CREATE INDEX idx_refresh_tokens_user ON refresh_tokens (user_id, expires_at);

CREATE TABLE password_reset_tokens (
    id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id   UUID        NOT NULL REFERENCES tenants(id) ON DELETE RESTRICT,
    user_id     UUID        NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    token_hash  CHAR(64)    NOT NULL UNIQUE,
    expires_at  TIMESTAMPTZ NOT NULL,
    used_at     TIMESTAMPTZ,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CHECK (expires_at > created_at)
);
CREATE INDEX idx_password_reset_tokens_user ON password_reset_tokens (user_id, expires_at) WHERE used_at IS NULL;

-- Migration 000002: Company & Organization (Domain B)

CREATE TABLE companies (
    id               UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id        UUID         NOT NULL REFERENCES tenants(id) ON DELETE RESTRICT,
    code             VARCHAR(32)  NOT NULL,
    name             VARCHAR(150) NOT NULL,
    legal_name       VARCHAR(200),
    tax_id_npwp      VARCHAR(32),
    currency         CHAR(3)      NOT NULL DEFAULT 'IDR',
    country_code     CHAR(2)      NOT NULL DEFAULT 'ID',
    default_timezone VARCHAR(64)  NOT NULL DEFAULT 'Asia/Jakarta',
    is_active        BOOLEAN      NOT NULL DEFAULT TRUE,
    created_at       TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    updated_at       TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    created_by       UUID         REFERENCES users(id) ON DELETE SET NULL,
    updated_by       UUID         REFERENCES users(id) ON DELETE SET NULL,
    deleted_at       TIMESTAMPTZ
);
CREATE UNIQUE INDEX uq_companies_tenant_code_active ON companies (tenant_id, LOWER(code)) WHERE deleted_at IS NULL;
CREATE INDEX idx_companies_tenant ON companies (tenant_id) WHERE deleted_at IS NULL;

-- Attach company foreign key to user_roles now that companies exists.
ALTER TABLE user_roles
    ADD CONSTRAINT fk_user_roles_company
    FOREIGN KEY (company_id) REFERENCES companies(id) ON DELETE CASCADE;

CREATE TABLE branches (
    id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id   UUID         NOT NULL REFERENCES tenants(id) ON DELETE RESTRICT,
    company_id  UUID         NOT NULL REFERENCES companies(id) ON DELETE RESTRICT,
    code        VARCHAR(32)  NOT NULL,
    name        VARCHAR(150) NOT NULL,
    city        VARCHAR(100),
    province    VARCHAR(100),
    country_code CHAR(2)     NOT NULL DEFAULT 'ID',
    timezone    VARCHAR(64)  NOT NULL DEFAULT 'Asia/Jakarta',
    is_active   BOOLEAN      NOT NULL DEFAULT TRUE,
    created_at  TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    updated_at  TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    created_by  UUID         REFERENCES users(id) ON DELETE SET NULL,
    updated_by  UUID         REFERENCES users(id) ON DELETE SET NULL,
    deleted_at  TIMESTAMPTZ
);
CREATE UNIQUE INDEX uq_branches_company_code_active ON branches (company_id, LOWER(code)) WHERE deleted_at IS NULL;
CREATE INDEX idx_branches_company ON branches (company_id) WHERE deleted_at IS NULL;

CREATE TABLE work_locations (
    id            UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id     UUID          NOT NULL REFERENCES tenants(id) ON DELETE RESTRICT,
    company_id    UUID          NOT NULL REFERENCES companies(id) ON DELETE RESTRICT,
    branch_id     UUID          REFERENCES branches(id) ON DELETE SET NULL,
    code          VARCHAR(32)   NOT NULL,
    name          VARCHAR(150)  NOT NULL,
    address_line  TEXT,
    latitude      NUMERIC(9,6),
    longitude     NUMERIC(9,6),
    geofence_radius_m INT       CHECK (geofence_radius_m IS NULL OR geofence_radius_m > 0),
    timezone      VARCHAR(64)   NOT NULL DEFAULT 'Asia/Jakarta',
    is_remote     BOOLEAN       NOT NULL DEFAULT FALSE,
    is_active     BOOLEAN       NOT NULL DEFAULT TRUE,
    created_at    TIMESTAMPTZ   NOT NULL DEFAULT NOW(),
    updated_at    TIMESTAMPTZ   NOT NULL DEFAULT NOW(),
    created_by    UUID          REFERENCES users(id) ON DELETE SET NULL,
    updated_by    UUID          REFERENCES users(id) ON DELETE SET NULL,
    deleted_at    TIMESTAMPTZ
);
CREATE UNIQUE INDEX uq_work_locations_company_code_active ON work_locations (company_id, LOWER(code)) WHERE deleted_at IS NULL;
CREATE INDEX idx_work_locations_company_branch ON work_locations (company_id, branch_id) WHERE deleted_at IS NULL;

CREATE TABLE departments (
    id           UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id    UUID         NOT NULL REFERENCES tenants(id) ON DELETE RESTRICT,
    company_id   UUID         NOT NULL REFERENCES companies(id) ON DELETE RESTRICT,
    parent_id    UUID         REFERENCES departments(id) ON DELETE SET NULL,
    code         VARCHAR(32)  NOT NULL,
    name         VARCHAR(150) NOT NULL,
    cost_center  VARCHAR(64),
    is_active    BOOLEAN      NOT NULL DEFAULT TRUE,
    created_at   TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    updated_at   TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    created_by   UUID         REFERENCES users(id) ON DELETE SET NULL,
    updated_by   UUID         REFERENCES users(id) ON DELETE SET NULL,
    deleted_at   TIMESTAMPTZ,
    CHECK (parent_id IS NULL OR parent_id <> id)
);
CREATE UNIQUE INDEX uq_departments_company_code_active ON departments (company_id, LOWER(code)) WHERE deleted_at IS NULL;
CREATE INDEX idx_departments_company_parent ON departments (company_id, parent_id) WHERE deleted_at IS NULL;

CREATE TABLE designations (
    id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id   UUID         NOT NULL REFERENCES tenants(id) ON DELETE RESTRICT,
    company_id  UUID         NOT NULL REFERENCES companies(id) ON DELETE RESTRICT,
    code        VARCHAR(32)  NOT NULL,
    name        VARCHAR(150) NOT NULL,
    description TEXT,
    is_active   BOOLEAN      NOT NULL DEFAULT TRUE,
    created_at  TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    updated_at  TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    created_by  UUID         REFERENCES users(id) ON DELETE SET NULL,
    updated_by  UUID         REFERENCES users(id) ON DELETE SET NULL,
    deleted_at  TIMESTAMPTZ
);
CREATE UNIQUE INDEX uq_designations_company_code_active ON designations (company_id, LOWER(code)) WHERE deleted_at IS NULL;

CREATE TABLE employment_types (
    id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id   UUID         NOT NULL REFERENCES tenants(id) ON DELETE RESTRICT,
    company_id  UUID         NOT NULL REFERENCES companies(id) ON DELETE RESTRICT,
    code        VARCHAR(32)  NOT NULL,
    name        VARCHAR(120) NOT NULL,
    is_fixed_term BOOLEAN    NOT NULL DEFAULT FALSE,
    is_active   BOOLEAN      NOT NULL DEFAULT TRUE,
    created_at  TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    updated_at  TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    created_by  UUID         REFERENCES users(id) ON DELETE SET NULL,
    updated_by  UUID         REFERENCES users(id) ON DELETE SET NULL,
    deleted_at  TIMESTAMPTZ
);
CREATE UNIQUE INDEX uq_employment_types_company_code_active ON employment_types (company_id, LOWER(code)) WHERE deleted_at IS NULL;

CREATE TABLE employee_grades (
    id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id   UUID          NOT NULL REFERENCES tenants(id) ON DELETE RESTRICT,
    company_id  UUID          NOT NULL REFERENCES companies(id) ON DELETE RESTRICT,
    code        VARCHAR(32)   NOT NULL,
    name        VARCHAR(120)  NOT NULL,
    level_rank  SMALLINT      NOT NULL DEFAULT 1 CHECK (level_rank > 0),
    min_salary  NUMERIC(15,2) CHECK (min_salary IS NULL OR min_salary >= 0),
    max_salary  NUMERIC(15,2) CHECK (max_salary IS NULL OR max_salary >= 0),
    is_active   BOOLEAN       NOT NULL DEFAULT TRUE,
    created_at  TIMESTAMPTZ   NOT NULL DEFAULT NOW(),
    updated_at  TIMESTAMPTZ   NOT NULL DEFAULT NOW(),
    created_by  UUID          REFERENCES users(id) ON DELETE SET NULL,
    updated_by  UUID          REFERENCES users(id) ON DELETE SET NULL,
    deleted_at  TIMESTAMPTZ,
    CHECK (min_salary IS NULL OR max_salary IS NULL OR max_salary >= min_salary)
);
CREATE UNIQUE INDEX uq_employee_grades_company_code_active ON employee_grades (company_id, LOWER(code)) WHERE deleted_at IS NULL;

CREATE TABLE job_positions (
    id                 UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id          UUID         NOT NULL REFERENCES tenants(id) ON DELETE RESTRICT,
    company_id         UUID         NOT NULL REFERENCES companies(id) ON DELETE RESTRICT,
    department_id      UUID         NOT NULL REFERENCES departments(id) ON DELETE RESTRICT,
    designation_id     UUID         NOT NULL REFERENCES designations(id) ON DELETE RESTRICT,
    branch_id          UUID         REFERENCES branches(id) ON DELETE SET NULL,
    grade_id           UUID         REFERENCES employee_grades(id) ON DELETE SET NULL,
    reports_to_pos_id  UUID         REFERENCES job_positions(id) ON DELETE SET NULL,
    code               VARCHAR(40)  NOT NULL,
    title              VARCHAR(150) NOT NULL,
    headcount_budget   INT          NOT NULL DEFAULT 1 CHECK (headcount_budget > 0),
    is_active          BOOLEAN      NOT NULL DEFAULT TRUE,
    created_at         TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    updated_at         TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    created_by         UUID         REFERENCES users(id) ON DELETE SET NULL,
    updated_by         UUID         REFERENCES users(id) ON DELETE SET NULL,
    deleted_at         TIMESTAMPTZ,
    CHECK (reports_to_pos_id IS NULL OR reports_to_pos_id <> id)
);
CREATE UNIQUE INDEX uq_job_positions_company_code_active ON job_positions (company_id, LOWER(code)) WHERE deleted_at IS NULL;
CREATE INDEX idx_job_positions_company_dept ON job_positions (company_id, department_id) WHERE deleted_at IS NULL;

-- Migration 000003: Employee Management & Reporting Relationships (Domain C + Domain B reporting_relationships)

CREATE TABLE employees (
    id                 UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id          UUID         NOT NULL REFERENCES tenants(id) ON DELETE RESTRICT,
    company_id         UUID         NOT NULL REFERENCES companies(id) ON DELETE RESTRICT,
    user_id            UUID         REFERENCES users(id) ON DELETE SET NULL,
    employee_number    VARCHAR(40)  NOT NULL,
    -- Personal identity attributes
    first_name         VARCHAR(100) NOT NULL,
    last_name          VARCHAR(100) NOT NULL DEFAULT '',
    preferred_name     VARCHAR(100),
    date_of_birth      DATE,
    gender             VARCHAR(24)  CHECK (gender IS NULL OR gender IN ('male', 'female', 'other', 'prefer_not_to_say')),
    marital_status     VARCHAR(24)  CHECK (marital_status IS NULL OR marital_status IN ('single', 'married', 'divorced', 'widowed')),
    nationality        CHAR(2)      DEFAULT 'ID',
    national_id_nik    VARCHAR(32),
    tax_id_npwp        VARCHAR(32),
    ptkp_status        VARCHAR(12)  NOT NULL DEFAULT 'TK/0'
                       CHECK (ptkp_status IN ('TK/0','TK/1','TK/2','TK/3','K/0','K/1','K/2','K/3','K/I/0','K/I/1','K/I/2','K/I/3')),
    work_email         VARCHAR(255) NOT NULL,
    personal_email     VARCHAR(255),
    -- Current active employment pointers (historical changes live in employee_employment_histories)
    branch_id          UUID         REFERENCES branches(id) ON DELETE SET NULL,
    work_location_id   UUID         REFERENCES work_locations(id) ON DELETE SET NULL,
    department_id      UUID         REFERENCES departments(id) ON DELETE SET NULL,
    designation_id     UUID         REFERENCES designations(id) ON DELETE SET NULL,
    job_position_id    UUID         REFERENCES job_positions(id) ON DELETE SET NULL,
    grade_id           UUID         REFERENCES employee_grades(id) ON DELETE SET NULL,
    employment_type_id UUID         REFERENCES employment_types(id) ON DELETE SET NULL,
    hire_date          DATE         NOT NULL,
    probation_end_date DATE,
    termination_date   DATE,
    status             VARCHAR(24)  NOT NULL DEFAULT 'onboarding'
                       CHECK (status IN ('onboarding', 'active', 'probation', 'suspended', 'on_leave', 'resigned', 'terminated', 'retired')),
    created_at         TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    updated_at         TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    created_by         UUID         REFERENCES users(id) ON DELETE SET NULL,
    updated_by         UUID         REFERENCES users(id) ON DELETE SET NULL,
    deleted_at         TIMESTAMPTZ,
    CHECK (termination_date IS NULL OR termination_date >= hire_date)
);
CREATE UNIQUE INDEX uq_employees_company_number_active ON employees (company_id, LOWER(employee_number)) WHERE deleted_at IS NULL;
CREATE UNIQUE INDEX uq_employees_company_email_active ON employees (company_id, LOWER(work_email)) WHERE deleted_at IS NULL;
CREATE UNIQUE INDEX uq_employees_user_active ON employees (user_id) WHERE user_id IS NOT NULL AND deleted_at IS NULL;
CREATE INDEX idx_employees_company_status ON employees (company_id, status) WHERE deleted_at IS NULL;
CREATE INDEX idx_employees_company_dept ON employees (company_id, department_id) WHERE deleted_at IS NULL;
CREATE INDEX idx_employees_company_branch ON employees (company_id, branch_id) WHERE deleted_at IS NULL;
CREATE INDEX idx_employees_name_search ON employees (company_id, LOWER(first_name), LOWER(last_name)) WHERE deleted_at IS NULL;

-- Effective-dated reporting relationships (prevents overlapping primary managers for the same employee).
CREATE TABLE reporting_relationships (
    id                UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id         UUID        NOT NULL REFERENCES tenants(id) ON DELETE RESTRICT,
    company_id        UUID        NOT NULL REFERENCES companies(id) ON DELETE RESTRICT,
    employee_id       UUID        NOT NULL REFERENCES employees(id) ON DELETE CASCADE,
    manager_id        UUID        NOT NULL REFERENCES employees(id) ON DELETE RESTRICT,
    relationship_type VARCHAR(24) NOT NULL DEFAULT 'direct'
                      CHECK (relationship_type IN ('direct', 'dotted', 'functional')),
    effective_from    DATE        NOT NULL,
    effective_to      DATE,
    created_at        TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at        TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    created_by        UUID        REFERENCES users(id) ON DELETE SET NULL,
    updated_by        UUID        REFERENCES users(id) ON DELETE SET NULL,
    CHECK (employee_id <> manager_id),
    CHECK (effective_to IS NULL OR effective_to >= effective_from),
    CONSTRAINT excl_reporting_direct_no_overlap
        EXCLUDE USING gist (
            employee_id WITH =,
            daterange(effective_from, COALESCE(effective_to, 'infinity'::date), '[]') WITH &&
        ) WHERE (relationship_type = 'direct')
);
CREATE INDEX idx_reporting_manager ON reporting_relationships (company_id, manager_id, effective_from);
CREATE INDEX idx_reporting_employee ON reporting_relationships (employee_id, effective_from);

CREATE TABLE employee_addresses (
    id           UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id    UUID         NOT NULL REFERENCES tenants(id) ON DELETE RESTRICT,
    employee_id  UUID         NOT NULL REFERENCES employees(id) ON DELETE CASCADE,
    address_type VARCHAR(24)  NOT NULL CHECK (address_type IN ('residential', 'permanent', 'correspondence')),
    street_line1 VARCHAR(255) NOT NULL,
    street_line2 VARCHAR(255),
    city         VARCHAR(100) NOT NULL,
    province     VARCHAR(100),
    postal_code  VARCHAR(20),
    country_code CHAR(2)      NOT NULL DEFAULT 'ID',
    is_primary   BOOLEAN      NOT NULL DEFAULT FALSE,
    created_at   TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    updated_at   TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    deleted_at   TIMESTAMPTZ
);
CREATE INDEX idx_employee_addresses_emp ON employee_addresses (employee_id) WHERE deleted_at IS NULL;

CREATE TABLE employee_contacts (
    id            UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id     UUID         NOT NULL REFERENCES tenants(id) ON DELETE RESTRICT,
    employee_id   UUID         NOT NULL REFERENCES employees(id) ON DELETE CASCADE,
    contact_type  VARCHAR(24)  NOT NULL CHECK (contact_type IN ('mobile', 'home_phone', 'work_phone', 'personal_email', 'whatsapp')),
    contact_value VARCHAR(150) NOT NULL,
    is_primary    BOOLEAN      NOT NULL DEFAULT FALSE,
    created_at    TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    updated_at    TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    deleted_at    TIMESTAMPTZ
);
CREATE INDEX idx_employee_contacts_emp ON employee_contacts (employee_id) WHERE deleted_at IS NULL;

CREATE TABLE employee_dependents (
    id                  UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id           UUID         NOT NULL REFERENCES tenants(id) ON DELETE RESTRICT,
    employee_id         UUID         NOT NULL REFERENCES employees(id) ON DELETE CASCADE,
    full_name           VARCHAR(150) NOT NULL,
    relationship        VARCHAR(32)  NOT NULL CHECK (relationship IN ('spouse', 'child', 'parent', 'sibling', 'other')),
    date_of_birth       DATE,
    national_id_nik     VARCHAR(32),
    is_tax_dependent    BOOLEAN      NOT NULL DEFAULT FALSE,
    is_bpjs_covered     BOOLEAN      NOT NULL DEFAULT FALSE,
    created_at          TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    updated_at          TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    deleted_at          TIMESTAMPTZ
);
CREATE INDEX idx_employee_dependents_emp ON employee_dependents (employee_id) WHERE deleted_at IS NULL;

CREATE TABLE employee_emergency_contacts (
    id           UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id    UUID         NOT NULL REFERENCES tenants(id) ON DELETE RESTRICT,
    employee_id  UUID         NOT NULL REFERENCES employees(id) ON DELETE CASCADE,
    full_name    VARCHAR(150) NOT NULL,
    relationship VARCHAR(64)  NOT NULL,
    phone        VARCHAR(40)  NOT NULL,
    alt_phone    VARCHAR(40),
    address      TEXT,
    priority     SMALLINT     NOT NULL DEFAULT 1 CHECK (priority > 0),
    created_at   TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    updated_at   TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    deleted_at   TIMESTAMPTZ
);
CREATE INDEX idx_employee_emergency_emp ON employee_emergency_contacts (employee_id, priority) WHERE deleted_at IS NULL;

CREATE TABLE employee_documents (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id       UUID         NOT NULL REFERENCES tenants(id) ON DELETE RESTRICT,
    company_id      UUID         NOT NULL REFERENCES companies(id) ON DELETE RESTRICT,
    employee_id     UUID         NOT NULL REFERENCES employees(id) ON DELETE CASCADE,
    document_type   VARCHAR(48)  NOT NULL CHECK (document_type IN ('ktp', 'npwp', 'bpjs_kes', 'bpjs_tk', 'contract', 'diploma', 'certificate', 'other')),
    document_number VARCHAR(100),
    title           VARCHAR(200) NOT NULL,
    storage_key     TEXT         NOT NULL,
    mime_type       VARCHAR(100),
    file_size_bytes BIGINT       CHECK (file_size_bytes IS NULL OR file_size_bytes >= 0),
    issued_at       DATE,
    expires_at      DATE,
    verified_at     TIMESTAMPTZ,
    verified_by     UUID         REFERENCES users(id) ON DELETE SET NULL,
    created_at      TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    updated_at      TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    created_by      UUID         REFERENCES users(id) ON DELETE SET NULL,
    deleted_at      TIMESTAMPTZ
);
CREATE INDEX idx_employee_documents_emp ON employee_documents (employee_id, document_type) WHERE deleted_at IS NULL;
CREATE INDEX idx_employee_documents_expiry ON employee_documents (company_id, expires_at) WHERE expires_at IS NOT NULL AND deleted_at IS NULL;

CREATE TABLE employee_educations (
    id               UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id        UUID         NOT NULL REFERENCES tenants(id) ON DELETE RESTRICT,
    employee_id      UUID         NOT NULL REFERENCES employees(id) ON DELETE CASCADE,
    institution_name VARCHAR(200) NOT NULL,
    degree_level     VARCHAR(48)  NOT NULL,
    field_of_study   VARCHAR(150),
    start_year       SMALLINT     CHECK (start_year IS NULL OR start_year BETWEEN 1950 AND 2100),
    end_year         SMALLINT     CHECK (end_year IS NULL OR end_year BETWEEN 1950 AND 2100),
    gpa              NUMERIC(4,2),
    created_at       TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    updated_at       TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    deleted_at       TIMESTAMPTZ,
    CHECK (start_year IS NULL OR end_year IS NULL OR end_year >= start_year)
);
CREATE INDEX idx_employee_educations_emp ON employee_educations (employee_id) WHERE deleted_at IS NULL;

CREATE TABLE employee_experiences (
    id               UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id        UUID         NOT NULL REFERENCES tenants(id) ON DELETE RESTRICT,
    employee_id      UUID         NOT NULL REFERENCES employees(id) ON DELETE CASCADE,
    company_name     VARCHAR(200) NOT NULL,
    job_title        VARCHAR(150) NOT NULL,
    start_date       DATE         NOT NULL,
    end_date         DATE,
    responsibilities TEXT,
    created_at       TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    updated_at       TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    deleted_at       TIMESTAMPTZ,
    CHECK (end_date IS NULL OR end_date >= start_date)
);
CREATE INDEX idx_employee_experiences_emp ON employee_experiences (employee_id) WHERE deleted_at IS NULL;

-- Effective-dated employment history (captures promotions, department/designation/company changes without overlap).
CREATE TABLE employee_employment_histories (
    id                 UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id          UUID        NOT NULL REFERENCES tenants(id) ON DELETE RESTRICT,
    company_id         UUID        NOT NULL REFERENCES companies(id) ON DELETE RESTRICT,
    employee_id        UUID        NOT NULL REFERENCES employees(id) ON DELETE RESTRICT,
    branch_id          UUID        REFERENCES branches(id) ON DELETE RESTRICT,
    work_location_id   UUID        REFERENCES work_locations(id) ON DELETE RESTRICT,
    department_id      UUID        REFERENCES departments(id) ON DELETE RESTRICT,
    designation_id     UUID        REFERENCES designations(id) ON DELETE RESTRICT,
    job_position_id    UUID        REFERENCES job_positions(id) ON DELETE RESTRICT,
    grade_id           UUID        REFERENCES employee_grades(id) ON DELETE RESTRICT,
    employment_type_id UUID        REFERENCES employment_types(id) ON DELETE RESTRICT,
    change_type        VARCHAR(32) NOT NULL
                       CHECK (change_type IN ('hire', 'confirmation', 'promotion', 'demotion', 'transfer', 'reorganization', 'separation')),
    effective_from     DATE        NOT NULL,
    effective_to       DATE,
    remarks            TEXT,
    created_at         TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    created_by         UUID        REFERENCES users(id) ON DELETE SET NULL,
    CHECK (effective_to IS NULL OR effective_to >= effective_from),
    CONSTRAINT excl_emp_history_no_overlap
        EXCLUDE USING gist (
            employee_id WITH =,
            daterange(effective_from, COALESCE(effective_to, 'infinity'::date), '[]') WITH &&
        )
);
CREATE INDEX idx_emp_history_emp_dates ON employee_employment_histories (employee_id, effective_from DESC);
CREATE INDEX idx_emp_history_company ON employee_employment_histories (company_id, effective_from);

-- Immutable status transition log (no deleted_at).
CREATE TABLE employee_status_histories (
    id             UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id      UUID        NOT NULL REFERENCES tenants(id) ON DELETE RESTRICT,
    company_id     UUID        NOT NULL REFERENCES companies(id) ON DELETE RESTRICT,
    employee_id    UUID        NOT NULL REFERENCES employees(id) ON DELETE RESTRICT,
    from_status    VARCHAR(24),
    to_status      VARCHAR(24) NOT NULL,
    effective_date DATE        NOT NULL,
    reason         TEXT,
    changed_by     UUID        REFERENCES users(id) ON DELETE SET NULL,
    created_at     TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX idx_emp_status_hist_emp ON employee_status_histories (employee_id, effective_date DESC);

-- Supports inter-department, inter-branch, and cross-company transfers cleanly.
CREATE TABLE employee_transfers (
    id                  UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id           UUID        NOT NULL REFERENCES tenants(id) ON DELETE RESTRICT,
    employee_id         UUID        NOT NULL REFERENCES employees(id) ON DELETE RESTRICT,
    from_company_id     UUID        NOT NULL REFERENCES companies(id) ON DELETE RESTRICT,
    to_company_id       UUID        NOT NULL REFERENCES companies(id) ON DELETE RESTRICT,
    from_branch_id      UUID        REFERENCES branches(id) ON DELETE RESTRICT,
    to_branch_id        UUID        REFERENCES branches(id) ON DELETE RESTRICT,
    from_department_id  UUID        REFERENCES departments(id) ON DELETE RESTRICT,
    to_department_id    UUID        REFERENCES departments(id) ON DELETE RESTRICT,
    from_designation_id UUID        REFERENCES designations(id) ON DELETE RESTRICT,
    to_designation_id   UUID        REFERENCES designations(id) ON DELETE RESTRICT,
    effective_date      DATE        NOT NULL,
    status              VARCHAR(24) NOT NULL DEFAULT 'draft'
                        CHECK (status IN ('draft', 'pending_approval', 'approved', 'completed', 'rejected', 'cancelled')),
    reason              TEXT,
    created_at          TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at          TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    created_by          UUID        REFERENCES users(id) ON DELETE SET NULL,
    updated_by          UUID        REFERENCES users(id) ON DELETE SET NULL
);
CREATE INDEX idx_emp_transfers_emp ON employee_transfers (employee_id, effective_date DESC);
CREATE INDEX idx_emp_transfers_companies ON employee_transfers (from_company_id, to_company_id, status);

-- Phase 1 Rukuno UI alignment: Employee Devices & Onboarding Tasks.
CREATE TABLE employee_devices (
    id            UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id     UUID         NOT NULL REFERENCES tenants(id) ON DELETE RESTRICT,
    company_id    UUID         NOT NULL REFERENCES companies(id) ON DELETE RESTRICT,
    employee_id   UUID         NOT NULL REFERENCES employees(id) ON DELETE RESTRICT,
    device_name   VARCHAR(150) NOT NULL,
    model_version VARCHAR(100),
    serial_number VARCHAR(100),
    category      VARCHAR(32)  NOT NULL DEFAULT 'laptop' CHECK (category IN ('laptop', 'phone', 'monitor', 'accessory', 'other')),
    status        VARCHAR(24)  NOT NULL DEFAULT 'assigned' CHECK (status IN ('assigned', 'returned', 'repair', 'lost')),
    assigned_at   DATE         NOT NULL DEFAULT CURRENT_DATE,
    returned_at   DATE,
    created_at    TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    updated_at    TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    deleted_at    TIMESTAMPTZ,
    CHECK (returned_at IS NULL OR returned_at >= assigned_at)
);
CREATE INDEX idx_employee_devices_emp ON employee_devices (company_id, employee_id) WHERE deleted_at IS NULL;

CREATE TABLE onboarding_tasks (
    id           UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id    UUID         NOT NULL REFERENCES tenants(id) ON DELETE RESTRICT,
    company_id   UUID         NOT NULL REFERENCES companies(id) ON DELETE RESTRICT,
    employee_id  UUID         NOT NULL REFERENCES employees(id) ON DELETE CASCADE,
    title        VARCHAR(180) NOT NULL,
    description  TEXT,
    due_at       TIMESTAMPTZ,
    is_completed BOOLEAN      NOT NULL DEFAULT FALSE,
    completed_at TIMESTAMPTZ,
    sort_order   SMALLINT     NOT NULL DEFAULT 1,
    created_at   TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    updated_at   TIMESTAMPTZ  NOT NULL DEFAULT NOW()
);
CREATE INDEX idx_onboarding_tasks_emp ON onboarding_tasks (company_id, employee_id, sort_order);

-- Migration 000004: Workflow & Approval Engine (Domain G)
-- Ordered before Shift/Attendance/Leave/Payroll/Expense so transactional records can reference workflow_instances(id).

CREATE TABLE workflows (
    id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id   UUID         NOT NULL REFERENCES tenants(id) ON DELETE RESTRICT,
    company_id  UUID         NOT NULL REFERENCES companies(id) ON DELETE RESTRICT,
    code        VARCHAR(64)  NOT NULL,
    name        VARCHAR(150) NOT NULL,
    entity_type VARCHAR(48)  NOT NULL
                CHECK (entity_type IN ('leave_application', 'attendance_correction', 'shift_swap', 'expense_claim', 'payroll_run', 'employee_transfer', 'job_requisition')),
    is_active   BOOLEAN      NOT NULL DEFAULT TRUE,
    created_at  TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    updated_at  TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    created_by  UUID         REFERENCES users(id) ON DELETE SET NULL,
    updated_by  UUID         REFERENCES users(id) ON DELETE SET NULL,
    deleted_at  TIMESTAMPTZ
);
CREATE UNIQUE INDEX uq_workflows_company_code_active ON workflows (company_id, LOWER(code)) WHERE deleted_at IS NULL;

-- Immutable versioned snapshots allow workflows to evolve without altering historical approvals.
CREATE TABLE workflow_versions (
    id             UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id      UUID        NOT NULL REFERENCES tenants(id) ON DELETE RESTRICT,
    workflow_id    UUID        NOT NULL REFERENCES workflows(id) ON DELETE RESTRICT,
    version_number INT         NOT NULL CHECK (version_number > 0),
    is_published   BOOLEAN     NOT NULL DEFAULT FALSE,
    published_at   TIMESTAMPTZ,
    created_at     TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    created_by     UUID        REFERENCES users(id) ON DELETE SET NULL,
    UNIQUE (workflow_id, version_number)
);

CREATE TABLE workflow_steps (
    id                  UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id           UUID         NOT NULL REFERENCES tenants(id) ON DELETE RESTRICT,
    workflow_version_id UUID         NOT NULL REFERENCES workflow_versions(id) ON DELETE CASCADE,
    step_order          SMALLINT     NOT NULL CHECK (step_order > 0),
    name                VARCHAR(120) NOT NULL,
    approver_type       VARCHAR(32)  NOT NULL
                        CHECK (approver_type IN ('direct_manager', 'department_head', 'role', 'specific_user')),
    approver_role_id    UUID         REFERENCES roles(id) ON DELETE RESTRICT,
    approver_user_id    UUID         REFERENCES users(id) ON DELETE RESTRICT,
    approval_mode       VARCHAR(16)  NOT NULL DEFAULT 'any' CHECK (approval_mode IN ('any', 'all')),
    sla_hours           INT          CHECK (sla_hours IS NULL OR sla_hours > 0),
    created_at          TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    UNIQUE (workflow_version_id, step_order)
);

CREATE TABLE workflow_conditions (
    id                  UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id           UUID        NOT NULL REFERENCES tenants(id) ON DELETE RESTRICT,
    workflow_version_id UUID        NOT NULL REFERENCES workflow_versions(id) ON DELETE CASCADE,
    workflow_step_id    UUID        REFERENCES workflow_steps(id) ON DELETE CASCADE,
    field_name          VARCHAR(80) NOT NULL,
    operator            VARCHAR(16) NOT NULL CHECK (operator IN ('eq', 'neq', 'gt', 'gte', 'lt', 'lte', 'in')),
    comparison_value    TEXT        NOT NULL,
    created_at          TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX idx_workflow_conditions_version ON workflow_conditions (workflow_version_id);

CREATE TABLE workflow_delegations (
    id                UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id         UUID        NOT NULL REFERENCES tenants(id) ON DELETE RESTRICT,
    company_id        UUID        NOT NULL REFERENCES companies(id) ON DELETE RESTRICT,
    delegator_user_id UUID        NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
    delegate_user_id  UUID        NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
    entity_type       VARCHAR(48),
    effective_from    TIMESTAMPTZ NOT NULL,
    effective_to      TIMESTAMPTZ NOT NULL,
    is_active         BOOLEAN     NOT NULL DEFAULT TRUE,
    reason            TEXT,
    created_at        TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    created_by        UUID        REFERENCES users(id) ON DELETE SET NULL,
    CHECK (delegator_user_id <> delegate_user_id),
    CHECK (effective_to > effective_from)
);
CREATE INDEX idx_workflow_delegations_lookup ON workflow_delegations (company_id, delegator_user_id, is_active, effective_from, effective_to);

CREATE TABLE workflow_instances (
    id                  UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id           UUID        NOT NULL REFERENCES tenants(id) ON DELETE RESTRICT,
    company_id          UUID        NOT NULL REFERENCES companies(id) ON DELETE RESTRICT,
    workflow_version_id UUID        NOT NULL REFERENCES workflow_versions(id) ON DELETE RESTRICT,
    entity_type         VARCHAR(48) NOT NULL,
    entity_id           UUID        NOT NULL,
    requester_user_id   UUID        NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
    current_step_order  SMALLINT    NOT NULL DEFAULT 1,
    status              VARCHAR(24) NOT NULL DEFAULT 'pending'
                        CHECK (status IN ('pending', 'approved', 'rejected', 'cancelled')),
    completed_at        TIMESTAMPTZ,
    created_at          TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at          TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (entity_type, entity_id)
);
CREATE INDEX idx_workflow_instances_company_status ON workflow_instances (company_id, status, created_at DESC);

CREATE TABLE workflow_approvals (
    id                   UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id            UUID        NOT NULL REFERENCES tenants(id) ON DELETE RESTRICT,
    workflow_instance_id UUID        NOT NULL REFERENCES workflow_instances(id) ON DELETE RESTRICT,
    workflow_step_id     UUID        NOT NULL REFERENCES workflow_steps(id) ON DELETE RESTRICT,
    step_order           SMALLINT    NOT NULL,
    assigned_approver_id UUID        NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
    acted_by_user_id     UUID        REFERENCES users(id) ON DELETE RESTRICT,
    delegation_id        UUID        REFERENCES workflow_delegations(id) ON DELETE RESTRICT,
    decision             VARCHAR(24) NOT NULL DEFAULT 'pending'
                         CHECK (decision IN ('pending', 'approved', 'rejected', 'skipped')),
    comment              TEXT,
    acted_at             TIMESTAMPTZ,
    created_at           TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX idx_workflow_approvals_inbox ON workflow_approvals (assigned_approver_id, decision) WHERE decision = 'pending';
CREATE INDEX idx_workflow_approvals_instance ON workflow_approvals (workflow_instance_id, step_order);

-- Immutable append-only audit trail for workflow state transitions.
CREATE TABLE workflow_histories (
    id                   UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id            UUID        NOT NULL REFERENCES tenants(id) ON DELETE RESTRICT,
    workflow_instance_id UUID        NOT NULL REFERENCES workflow_instances(id) ON DELETE RESTRICT,
    actor_user_id        UUID        REFERENCES users(id) ON DELETE RESTRICT,
    delegation_id        UUID        REFERENCES workflow_delegations(id) ON DELETE RESTRICT,
    action               VARCHAR(32) NOT NULL
                         CHECK (action IN ('submitted', 'approved', 'rejected', 'delegated', 'cancelled', 'escalated')),
    from_status          VARCHAR(24),
    to_status            VARCHAR(24) NOT NULL,
    comment              TEXT,
    created_at           TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX idx_workflow_histories_instance ON workflow_histories (workflow_instance_id, created_at ASC);

-- Migration 000005: Shift Management (Domain E)

CREATE TABLE shifts (
    id                       UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id                UUID         NOT NULL REFERENCES tenants(id) ON DELETE RESTRICT,
    company_id               UUID         NOT NULL REFERENCES companies(id) ON DELETE RESTRICT,
    code                     VARCHAR(32)  NOT NULL,
    name                     VARCHAR(120) NOT NULL,
    start_time               TIME         NOT NULL,
    end_time                 TIME         NOT NULL,
    is_overnight             BOOLEAN      NOT NULL DEFAULT FALSE,
    break_duration_minutes   SMALLINT     NOT NULL DEFAULT 60 CHECK (break_duration_minutes >= 0),
    grace_late_minutes       SMALLINT     NOT NULL DEFAULT 15 CHECK (grace_late_minutes >= 0),
    grace_early_out_minutes  SMALLINT     NOT NULL DEFAULT 0  CHECK (grace_early_out_minutes >= 0),
    timezone                 VARCHAR(64)  NOT NULL DEFAULT 'Asia/Jakarta',
    is_active                BOOLEAN      NOT NULL DEFAULT TRUE,
    created_at               TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    updated_at               TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    created_by               UUID         REFERENCES users(id) ON DELETE SET NULL,
    updated_by               UUID         REFERENCES users(id) ON DELETE SET NULL,
    deleted_at               TIMESTAMPTZ,
    CHECK (is_overnight = TRUE OR end_time > start_time)
);
CREATE UNIQUE INDEX uq_shifts_company_code_active ON shifts (company_id, LOWER(code)) WHERE deleted_at IS NULL;

CREATE TABLE shift_schedules (
    id             UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id      UUID         NOT NULL REFERENCES tenants(id) ON DELETE RESTRICT,
    company_id     UUID         NOT NULL REFERENCES companies(id) ON DELETE RESTRICT,
    code           VARCHAR(32)  NOT NULL,
    name           VARCHAR(120) NOT NULL,
    schedule_type  VARCHAR(24)  NOT NULL DEFAULT 'fixed' CHECK (schedule_type IN ('fixed', 'rotating')),
    cycle_days     SMALLINT     NOT NULL DEFAULT 7 CHECK (cycle_days > 0),
    is_active      BOOLEAN      NOT NULL DEFAULT TRUE,
    created_at     TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    updated_at     TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    created_by     UUID         REFERENCES users(id) ON DELETE SET NULL,
    deleted_at     TIMESTAMPTZ
);
CREATE UNIQUE INDEX uq_shift_schedules_company_code_active ON shift_schedules (company_id, LOWER(code)) WHERE deleted_at IS NULL;

CREATE TABLE shift_schedule_details (
    id                UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id         UUID     NOT NULL REFERENCES tenants(id) ON DELETE RESTRICT,
    shift_schedule_id UUID     NOT NULL REFERENCES shift_schedules(id) ON DELETE CASCADE,
    day_index         SMALLINT NOT NULL CHECK (day_index >= 1),
    shift_id          UUID     REFERENCES shifts(id) ON DELETE RESTRICT,
    is_rest_day       BOOLEAN  NOT NULL DEFAULT FALSE,
    created_at        TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (shift_schedule_id, day_index),
    CHECK (is_rest_day = TRUE OR shift_id IS NOT NULL)
);

-- Effective-dated shift assignments with overlap prevention per employee.
CREATE TABLE shift_assignments (
    id                UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id         UUID        NOT NULL REFERENCES tenants(id) ON DELETE RESTRICT,
    company_id        UUID        NOT NULL REFERENCES companies(id) ON DELETE RESTRICT,
    employee_id       UUID        NOT NULL REFERENCES employees(id) ON DELETE RESTRICT,
    shift_id          UUID        REFERENCES shifts(id) ON DELETE RESTRICT,
    shift_schedule_id UUID        REFERENCES shift_schedules(id) ON DELETE RESTRICT,
    effective_from    DATE        NOT NULL,
    effective_to      DATE,
    status            VARCHAR(24) NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'inactive')),
    created_at        TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at        TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    created_by        UUID        REFERENCES users(id) ON DELETE SET NULL,
    CHECK (shift_id IS NOT NULL OR shift_schedule_id IS NOT NULL),
    CHECK (effective_to IS NULL OR effective_to >= effective_from),
    CONSTRAINT excl_shift_assignment_no_overlap
        EXCLUDE USING gist (
            employee_id WITH =,
            daterange(effective_from, COALESCE(effective_to, 'infinity'::date), '[]') WITH &&
        ) WHERE (status = 'active')
);
CREATE INDEX idx_shift_assignments_emp ON shift_assignments (company_id, employee_id, effective_from DESC);

CREATE TABLE shift_swap_requests (
    id                     UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id              UUID        NOT NULL REFERENCES tenants(id) ON DELETE RESTRICT,
    company_id             UUID        NOT NULL REFERENCES companies(id) ON DELETE RESTRICT,
    requester_employee_id  UUID        NOT NULL REFERENCES employees(id) ON DELETE RESTRICT,
    target_employee_id     UUID        NOT NULL REFERENCES employees(id) ON DELETE RESTRICT,
    swap_date              DATE        NOT NULL,
    requester_shift_id     UUID        NOT NULL REFERENCES shifts(id) ON DELETE RESTRICT,
    target_shift_id        UUID        NOT NULL REFERENCES shifts(id) ON DELETE RESTRICT,
    reason                 TEXT,
    status                 VARCHAR(24) NOT NULL DEFAULT 'pending'
                           CHECK (status IN ('pending', 'approved', 'rejected', 'cancelled')),
    workflow_instance_id   UUID        REFERENCES workflow_instances(id) ON DELETE SET NULL,
    created_at             TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at             TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CHECK (requester_employee_id <> target_employee_id)
);
CREATE INDEX idx_shift_swap_company_date ON shift_swap_requests (company_id, swap_date, status);

-- Migration 000006: Attendance Management (Domain D)

CREATE TABLE attendance_policies (
    id                           UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id                    UUID         NOT NULL REFERENCES tenants(id) ON DELETE RESTRICT,
    company_id                   UUID         NOT NULL REFERENCES companies(id) ON DELETE RESTRICT,
    code                         VARCHAR(32)  NOT NULL,
    name                         VARCHAR(150) NOT NULL,
    min_work_minutes_full_day    SMALLINT     NOT NULL DEFAULT 480 CHECK (min_work_minutes_full_day > 0),
    min_work_minutes_half_day    SMALLINT     NOT NULL DEFAULT 240 CHECK (min_work_minutes_half_day > 0),
    allow_multiple_checkins      BOOLEAN      NOT NULL DEFAULT TRUE,
    require_geofence             BOOLEAN      NOT NULL DEFAULT FALSE,
    is_default                   BOOLEAN      NOT NULL DEFAULT FALSE,
    is_active                    BOOLEAN      NOT NULL DEFAULT TRUE,
    created_at                   TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    updated_at                   TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    created_by                   UUID         REFERENCES users(id) ON DELETE SET NULL,
    deleted_at                   TIMESTAMPTZ,
    CHECK (min_work_minutes_half_day <= min_work_minutes_full_day)
);
CREATE UNIQUE INDEX uq_attendance_policies_company_code_active ON attendance_policies (company_id, LOWER(code)) WHERE deleted_at IS NULL;

CREATE TABLE attendance_policy_rules (
    id                   UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id            UUID         NOT NULL REFERENCES tenants(id) ON DELETE RESTRICT,
    attendance_policy_id UUID         NOT NULL REFERENCES attendance_policies(id) ON DELETE CASCADE,
    rule_type            VARCHAR(40)  NOT NULL
                         CHECK (rule_type IN ('late_deduction', 'early_out', 'overtime_threshold', 'auto_absent', 'geofence')),
    threshold_minutes    INT          NOT NULL DEFAULT 0 CHECK (threshold_minutes >= 0),
    action               VARCHAR(48)  NOT NULL,
    rule_params          JSONB        NOT NULL DEFAULT '{}'::jsonb,
    created_at           TIMESTAMPTZ  NOT NULL DEFAULT NOW()
);
CREATE INDEX idx_att_policy_rules_policy ON attendance_policy_rules (attendance_policy_id);

-- Daily evaluated attendance record (anchored on work_date in shift's local timezone; supports overnight shifts).
CREATE TABLE attendance_records (
    id                     UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id              UUID        NOT NULL REFERENCES tenants(id) ON DELETE RESTRICT,
    company_id             UUID        NOT NULL REFERENCES companies(id) ON DELETE RESTRICT,
    employee_id            UUID        NOT NULL REFERENCES employees(id) ON DELETE RESTRICT,
    shift_id               UUID        REFERENCES shifts(id) ON DELETE RESTRICT,
    attendance_policy_id   UUID        REFERENCES attendance_policies(id) ON DELETE RESTRICT,
    work_date              DATE        NOT NULL,
    first_check_in_at      TIMESTAMPTZ,
    last_check_out_at      TIMESTAMPTZ,
    worked_minutes         INT         NOT NULL DEFAULT 0 CHECK (worked_minutes >= 0),
    late_minutes           INT         NOT NULL DEFAULT 0 CHECK (late_minutes >= 0),
    early_leave_minutes    INT         NOT NULL DEFAULT 0 CHECK (early_leave_minutes >= 0),
    overtime_minutes       INT         NOT NULL DEFAULT 0 CHECK (overtime_minutes >= 0),
    status                 VARCHAR(24) NOT NULL DEFAULT 'present'
                           CHECK (status IN ('present', 'absent', 'half_day', 'on_leave', 'holiday', 'rest_day', 'remote')),
    source                 VARCHAR(24) NOT NULL DEFAULT 'web'
                           CHECK (source IN ('web', 'mobile', 'device', 'manual', 'correction')),
    is_locked              BOOLEAN     NOT NULL DEFAULT FALSE,
    remarks                TEXT,
    created_at             TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at             TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    created_by             UUID        REFERENCES users(id) ON DELETE SET NULL,
    updated_by             UUID        REFERENCES users(id) ON DELETE SET NULL,
    UNIQUE (employee_id, work_date),
    CHECK (last_check_out_at IS NULL OR first_check_in_at IS NULL OR last_check_out_at >= first_check_in_at)
);
CREATE INDEX idx_att_records_company_date ON attendance_records (company_id, work_date, status);
CREATE INDEX idx_att_records_emp_date ON attendance_records (employee_id, work_date DESC);

-- Immutable raw check-in / check-out punch events (supports multiple check-ins per day & overnight shifts).
CREATE TABLE attendance_checkins (
    id                   UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id            UUID         NOT NULL REFERENCES tenants(id) ON DELETE RESTRICT,
    company_id           UUID         NOT NULL REFERENCES companies(id) ON DELETE RESTRICT,
    employee_id          UUID         NOT NULL REFERENCES employees(id) ON DELETE RESTRICT,
    attendance_record_id UUID         REFERENCES attendance_records(id) ON DELETE SET NULL,
    log_type             VARCHAR(16)  NOT NULL CHECK (log_type IN ('in', 'out')),
    punched_at           TIMESTAMPTZ  NOT NULL,
    source               VARCHAR(24)  NOT NULL DEFAULT 'web' CHECK (source IN ('web', 'mobile', 'device', 'manual')),
    device_identifier    VARCHAR(100),
    work_location_id     UUID         REFERENCES work_locations(id) ON DELETE SET NULL,
    latitude             NUMERIC(9,6),
    longitude            NUMERIC(9,6),
    raw_metadata         JSONB        NOT NULL DEFAULT '{}'::jsonb,
    created_at           TIMESTAMPTZ  NOT NULL DEFAULT NOW()
);
CREATE INDEX idx_att_checkins_emp_time ON attendance_checkins (employee_id, punched_at DESC);
CREATE INDEX idx_att_checkins_record ON attendance_checkins (attendance_record_id) WHERE attendance_record_id IS NOT NULL;

-- Preserves original timestamps alongside requested changes and approval history.
CREATE TABLE attendance_corrections (
    id                      UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id               UUID        NOT NULL REFERENCES tenants(id) ON DELETE RESTRICT,
    company_id              UUID        NOT NULL REFERENCES companies(id) ON DELETE RESTRICT,
    employee_id             UUID        NOT NULL REFERENCES employees(id) ON DELETE RESTRICT,
    attendance_record_id    UUID        REFERENCES attendance_records(id) ON DELETE RESTRICT,
    work_date               DATE        NOT NULL,
    original_check_in_at    TIMESTAMPTZ,
    original_check_out_at   TIMESTAMPTZ,
    requested_check_in_at   TIMESTAMPTZ,
    requested_check_out_at  TIMESTAMPTZ,
    reason                  TEXT        NOT NULL,
    status                  VARCHAR(24) NOT NULL DEFAULT 'pending'
                            CHECK (status IN ('pending', 'approved', 'rejected', 'cancelled')),
    workflow_instance_id    UUID        REFERENCES workflow_instances(id) ON DELETE SET NULL,
    approved_by             UUID        REFERENCES users(id) ON DELETE SET NULL,
    approved_at             TIMESTAMPTZ,
    created_at              TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at              TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    created_by              UUID        REFERENCES users(id) ON DELETE SET NULL,
    CHECK (requested_check_out_at IS NULL OR requested_check_in_at IS NULL OR requested_check_out_at >= requested_check_in_at)
);
CREATE INDEX idx_att_corrections_emp ON attendance_corrections (company_id, employee_id, status);

CREATE TABLE attendance_exceptions (
    id                   UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id            UUID        NOT NULL REFERENCES tenants(id) ON DELETE RESTRICT,
    company_id           UUID        NOT NULL REFERENCES companies(id) ON DELETE RESTRICT,
    attendance_record_id UUID        NOT NULL REFERENCES attendance_records(id) ON DELETE CASCADE,
    employee_id          UUID        NOT NULL REFERENCES employees(id) ON DELETE RESTRICT,
    exception_type       VARCHAR(32) NOT NULL
                         CHECK (exception_type IN ('missing_checkout', 'late_arrival', 'early_departure', 'outside_geofence', 'unscheduled_punch')),
    severity             VARCHAR(16) NOT NULL DEFAULT 'warning' CHECK (severity IN ('info', 'warning', 'critical')),
    resolved_at          TIMESTAMPTZ,
    resolved_by          UUID        REFERENCES users(id) ON DELETE SET NULL,
    resolution_notes     TEXT,
    created_at           TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX idx_att_exceptions_open ON attendance_exceptions (company_id, exception_type) WHERE resolved_at IS NULL;

-- Migration 000007: Leave Management (Domain F)

CREATE TABLE holiday_calendars (
    id           UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id    UUID         NOT NULL REFERENCES tenants(id) ON DELETE RESTRICT,
    company_id   UUID         NOT NULL REFERENCES companies(id) ON DELETE RESTRICT,
    branch_id    UUID         REFERENCES branches(id) ON DELETE SET NULL,
    name         VARCHAR(150) NOT NULL,
    year         SMALLINT     NOT NULL CHECK (year BETWEEN 2000 AND 2100),
    country_code CHAR(2)      NOT NULL DEFAULT 'ID',
    is_default   BOOLEAN      NOT NULL DEFAULT FALSE,
    created_at   TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    updated_at   TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    deleted_at   TIMESTAMPTZ
);
CREATE INDEX idx_holiday_calendars_company_year ON holiday_calendars (company_id, year) WHERE deleted_at IS NULL;

CREATE TABLE holidays (
    id                  UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id           UUID         NOT NULL REFERENCES tenants(id) ON DELETE RESTRICT,
    holiday_calendar_id UUID         NOT NULL REFERENCES holiday_calendars(id) ON DELETE CASCADE,
    holiday_date        DATE         NOT NULL,
    name                VARCHAR(150) NOT NULL,
    is_national         BOOLEAN      NOT NULL DEFAULT TRUE,
    is_optional         BOOLEAN      NOT NULL DEFAULT FALSE,
    created_at          TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    UNIQUE (holiday_calendar_id, holiday_date)
);

CREATE TABLE leave_types (
    id                     UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id              UUID          NOT NULL REFERENCES tenants(id) ON DELETE RESTRICT,
    company_id             UUID          NOT NULL REFERENCES companies(id) ON DELETE RESTRICT,
    code                   VARCHAR(32)   NOT NULL,
    name                   VARCHAR(120)  NOT NULL,
    is_paid                BOOLEAN       NOT NULL DEFAULT TRUE,
    allow_negative_balance BOOLEAN       NOT NULL DEFAULT FALSE,
    allow_half_day         BOOLEAN       NOT NULL DEFAULT TRUE,
    allow_carry_forward    BOOLEAN       NOT NULL DEFAULT FALSE,
    max_carry_forward_days NUMERIC(6,2)  NOT NULL DEFAULT 0 CHECK (max_carry_forward_days >= 0),
    allow_encashment       BOOLEAN       NOT NULL DEFAULT FALSE,
    requires_attachment    BOOLEAN       NOT NULL DEFAULT FALSE,
    is_active              BOOLEAN       NOT NULL DEFAULT TRUE,
    created_at             TIMESTAMPTZ   NOT NULL DEFAULT NOW(),
    updated_at             TIMESTAMPTZ   NOT NULL DEFAULT NOW(),
    created_by             UUID          REFERENCES users(id) ON DELETE SET NULL,
    deleted_at             TIMESTAMPTZ
);
CREATE UNIQUE INDEX uq_leave_types_company_code_active ON leave_types (company_id, LOWER(code)) WHERE deleted_at IS NULL;

CREATE TABLE leave_policies (
    id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id   UUID         NOT NULL REFERENCES tenants(id) ON DELETE RESTRICT,
    company_id  UUID         NOT NULL REFERENCES companies(id) ON DELETE RESTRICT,
    code        VARCHAR(32)  NOT NULL,
    name        VARCHAR(150) NOT NULL,
    description TEXT,
    is_active   BOOLEAN      NOT NULL DEFAULT TRUE,
    created_at  TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    updated_at  TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    deleted_at  TIMESTAMPTZ
);
CREATE UNIQUE INDEX uq_leave_policies_company_code_active ON leave_policies (company_id, LOWER(code)) WHERE deleted_at IS NULL;

CREATE TABLE leave_policy_rules (
    id                  UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id           UUID         NOT NULL REFERENCES tenants(id) ON DELETE RESTRICT,
    leave_policy_id     UUID         NOT NULL REFERENCES leave_policies(id) ON DELETE CASCADE,
    leave_type_id       UUID         NOT NULL REFERENCES leave_types(id) ON DELETE RESTRICT,
    annual_allocation   NUMERIC(6,2) NOT NULL CHECK (annual_allocation >= 0),
    accrual_frequency   VARCHAR(24)  NOT NULL DEFAULT 'annual'
                        CHECK (accrual_frequency IN ('annual', 'monthly', 'biweekly', 'none')),
    min_tenure_months   SMALLINT     NOT NULL DEFAULT 0 CHECK (min_tenure_months >= 0),
    carry_forward_expiry_months SMALLINT CHECK (carry_forward_expiry_months IS NULL OR carry_forward_expiry_months > 0),
    created_at          TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    UNIQUE (leave_policy_id, leave_type_id)
);

CREATE TABLE leave_allocations (
    id               UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id        UUID         NOT NULL REFERENCES tenants(id) ON DELETE RESTRICT,
    company_id       UUID         NOT NULL REFERENCES companies(id) ON DELETE RESTRICT,
    employee_id      UUID         NOT NULL REFERENCES employees(id) ON DELETE RESTRICT,
    leave_type_id    UUID         NOT NULL REFERENCES leave_types(id) ON DELETE RESTRICT,
    leave_policy_id  UUID         REFERENCES leave_policies(id) ON DELETE SET NULL,
    period_start     DATE         NOT NULL,
    period_end       DATE         NOT NULL,
    allocated_days   NUMERIC(6,2) NOT NULL CHECK (allocated_days >= 0),
    carry_forward_days NUMERIC(6,2) NOT NULL DEFAULT 0 CHECK (carry_forward_days >= 0),
    status           VARCHAR(24)  NOT NULL DEFAULT 'active' CHECK (status IN ('draft', 'active', 'expired', 'cancelled')),
    created_at       TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    created_by       UUID         REFERENCES users(id) ON DELETE SET NULL,
    CHECK (period_end >= period_start)
);
CREATE INDEX idx_leave_allocations_emp ON leave_allocations (company_id, employee_id, leave_type_id, period_start);

CREATE TABLE leave_applications (
    id                   UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id            UUID         NOT NULL REFERENCES tenants(id) ON DELETE RESTRICT,
    company_id           UUID         NOT NULL REFERENCES companies(id) ON DELETE RESTRICT,
    employee_id          UUID         NOT NULL REFERENCES employees(id) ON DELETE RESTRICT,
    leave_type_id        UUID         NOT NULL REFERENCES leave_types(id) ON DELETE RESTRICT,
    start_date           DATE         NOT NULL,
    end_date             DATE         NOT NULL,
    total_days           NUMERIC(6,2) NOT NULL CHECK (total_days > 0),
    reason               TEXT         NOT NULL,
    attachment_key       TEXT,
    status               VARCHAR(24)  NOT NULL DEFAULT 'submitted'
                         CHECK (status IN ('draft', 'submitted', 'approved', 'rejected', 'cancelled')),
    workflow_instance_id UUID         REFERENCES workflow_instances(id) ON DELETE SET NULL,
    approved_by          UUID         REFERENCES users(id) ON DELETE SET NULL,
    approved_at          TIMESTAMPTZ,
    created_at           TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    updated_at           TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    created_by           UUID         REFERENCES users(id) ON DELETE SET NULL,
    CHECK (end_date >= start_date)
);
CREATE INDEX idx_leave_apps_company_status ON leave_applications (company_id, status, created_at DESC);
CREATE INDEX idx_leave_apps_emp_dates ON leave_applications (employee_id, start_date, end_date);

-- Per-day breakdown for multi-day and half-day leave requests (prevents duplicate leave on the same date).
CREATE TABLE leave_application_days (
    id                   UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id            UUID         NOT NULL REFERENCES tenants(id) ON DELETE RESTRICT,
    leave_application_id UUID         NOT NULL REFERENCES leave_applications(id) ON DELETE CASCADE,
    employee_id          UUID         NOT NULL REFERENCES employees(id) ON DELETE RESTRICT,
    leave_date           DATE         NOT NULL,
    day_portion          NUMERIC(3,2) NOT NULL DEFAULT 1.00 CHECK (day_portion IN (0.50, 1.00)),
    half_day_period      VARCHAR(16)  CHECK (half_day_period IS NULL OR half_day_period IN ('morning', 'afternoon')),
    created_at           TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    UNIQUE (leave_application_id, leave_date)
);
CREATE INDEX idx_leave_app_days_emp_date ON leave_application_days (employee_id, leave_date);

-- IMMUTABLE append-only ledger: the auditable source of truth for all leave balance movements.
CREATE TABLE leave_ledger_entries (
    id             UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id      UUID         NOT NULL REFERENCES tenants(id) ON DELETE RESTRICT,
    company_id     UUID         NOT NULL REFERENCES companies(id) ON DELETE RESTRICT,
    employee_id    UUID         NOT NULL REFERENCES employees(id) ON DELETE RESTRICT,
    leave_type_id  UUID         NOT NULL REFERENCES leave_types(id) ON DELETE RESTRICT,
    entry_type     VARCHAR(24)  NOT NULL
                   CHECK (entry_type IN ('allocation', 'accrual', 'usage', 'carry_forward', 'encashment', 'adjustment', 'expiry', 'reversal')),
    days_delta     NUMERIC(6,2) NOT NULL CHECK (days_delta <> 0),
    effective_date DATE         NOT NULL,
    expires_on     DATE,
    reference_type VARCHAR(48),
    reference_id   UUID,
    notes          TEXT,
    created_at     TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    created_by     UUID         REFERENCES users(id) ON DELETE SET NULL
);
CREATE INDEX idx_leave_ledger_emp_type ON leave_ledger_entries (company_id, employee_id, leave_type_id, effective_date DESC);
CREATE INDEX idx_leave_ledger_ref ON leave_ledger_entries (reference_type, reference_id) WHERE reference_id IS NOT NULL;

-- Materialized projection updated strictly inside the same transaction as leave_ledger_entries.
CREATE TABLE leave_balances (
    id                  UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id           UUID         NOT NULL REFERENCES tenants(id) ON DELETE RESTRICT,
    company_id          UUID         NOT NULL REFERENCES companies(id) ON DELETE RESTRICT,
    employee_id         UUID         NOT NULL REFERENCES employees(id) ON DELETE RESTRICT,
    leave_type_id       UUID         NOT NULL REFERENCES leave_types(id) ON DELETE RESTRICT,
    period_year         SMALLINT     NOT NULL CHECK (period_year BETWEEN 2000 AND 2100),
    opening_days        NUMERIC(6,2) NOT NULL DEFAULT 0,
    allocated_days      NUMERIC(6,2) NOT NULL DEFAULT 0,
    used_days           NUMERIC(6,2) NOT NULL DEFAULT 0,
    pending_days        NUMERIC(6,2) NOT NULL DEFAULT 0,
    encashed_days       NUMERIC(6,2) NOT NULL DEFAULT 0,
    available_days      NUMERIC(6,2) NOT NULL DEFAULT 0,
    last_ledger_entry_id UUID        REFERENCES leave_ledger_entries(id) ON DELETE SET NULL,
    updated_at          TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    UNIQUE (employee_id, leave_type_id, period_year)
);
CREATE INDEX idx_leave_balances_company_emp ON leave_balances (company_id, employee_id, period_year);

-- Migration 000008: Payroll & Compensation (Domain H - Indonesia PPh 21 TER, BPJS, THR)

CREATE TABLE salary_components (
    id                    UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id             UUID         NOT NULL REFERENCES tenants(id) ON DELETE RESTRICT,
    company_id            UUID         NOT NULL REFERENCES companies(id) ON DELETE RESTRICT,
    code                  VARCHAR(32)  NOT NULL,
    name                  VARCHAR(150) NOT NULL,
    component_type        VARCHAR(24)  NOT NULL CHECK (component_type IN ('earning', 'deduction', 'employer_contribution')),
    is_taxable            BOOLEAN      NOT NULL DEFAULT TRUE,
    is_fixed_for_thr      BOOLEAN      NOT NULL DEFAULT FALSE,
    is_bpjs_base          BOOLEAN      NOT NULL DEFAULT FALSE,
    is_statutory          BOOLEAN      NOT NULL DEFAULT FALSE,
    display_order         SMALLINT     NOT NULL DEFAULT 10,
    is_active             BOOLEAN      NOT NULL DEFAULT TRUE,
    created_at            TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    updated_at            TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    deleted_at            TIMESTAMPTZ
);
CREATE UNIQUE INDEX uq_salary_components_company_code_active ON salary_components (company_id, LOWER(code)) WHERE deleted_at IS NULL;

CREATE TABLE salary_structures (
    id                UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id         UUID         NOT NULL REFERENCES tenants(id) ON DELETE RESTRICT,
    company_id        UUID         NOT NULL REFERENCES companies(id) ON DELETE RESTRICT,
    code              VARCHAR(32)  NOT NULL,
    name              VARCHAR(150) NOT NULL,
    pay_frequency     VARCHAR(24)  NOT NULL DEFAULT 'monthly' CHECK (pay_frequency IN ('monthly', 'biweekly', 'weekly')),
    currency          CHAR(3)      NOT NULL DEFAULT 'IDR',
    is_active         BOOLEAN      NOT NULL DEFAULT TRUE,
    created_at        TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    updated_at        TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    created_by        UUID         REFERENCES users(id) ON DELETE SET NULL,
    deleted_at        TIMESTAMPTZ
);
CREATE UNIQUE INDEX uq_salary_structures_company_code_active ON salary_structures (company_id, LOWER(code)) WHERE deleted_at IS NULL;

CREATE TABLE salary_structure_components (
    id                  UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id           UUID          NOT NULL REFERENCES tenants(id) ON DELETE RESTRICT,
    salary_structure_id UUID          NOT NULL REFERENCES salary_structures(id) ON DELETE CASCADE,
    salary_component_id UUID          NOT NULL REFERENCES salary_components(id) ON DELETE RESTRICT,
    calculation_type    VARCHAR(24)   NOT NULL DEFAULT 'fixed' CHECK (calculation_type IN ('fixed', 'percent_of_base', 'formula')),
    amount              NUMERIC(15,2) NOT NULL DEFAULT 0 CHECK (amount >= 0),
    percentage          NUMERIC(7,4)  CHECK (percentage IS NULL OR percentage >= 0),
    formula_expression  TEXT,
    created_at          TIMESTAMPTZ   NOT NULL DEFAULT NOW(),
    UNIQUE (salary_structure_id, salary_component_id)
);

-- Effective-dated salary assignments per employee (prevents overlapping active assignments).
CREATE TABLE salary_assignments (
    id                  UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id           UUID          NOT NULL REFERENCES tenants(id) ON DELETE RESTRICT,
    company_id          UUID          NOT NULL REFERENCES companies(id) ON DELETE RESTRICT,
    employee_id         UUID          NOT NULL REFERENCES employees(id) ON DELETE RESTRICT,
    salary_structure_id UUID          NOT NULL REFERENCES salary_structures(id) ON DELETE RESTRICT,
    base_salary         NUMERIC(15,2) NOT NULL CHECK (base_salary >= 0),
    currency            CHAR(3)       NOT NULL DEFAULT 'IDR',
    tax_method          VARCHAR(16)   NOT NULL DEFAULT 'gross' CHECK (tax_method IN ('gross', 'gross_up', 'net')),
    effective_from      DATE          NOT NULL,
    effective_to        DATE,
    created_at          TIMESTAMPTZ   NOT NULL DEFAULT NOW(),
    updated_at          TIMESTAMPTZ   NOT NULL DEFAULT NOW(),
    created_by          UUID          REFERENCES users(id) ON DELETE SET NULL,
    CHECK (effective_to IS NULL OR effective_to >= effective_from),
    CONSTRAINT excl_salary_assignment_no_overlap
        EXCLUDE USING gist (
            employee_id WITH =,
            daterange(effective_from, COALESCE(effective_to, 'infinity'::date), '[]') WITH &&
        )
);
CREATE INDEX idx_salary_assignments_emp ON salary_assignments (company_id, employee_id, effective_from DESC);

-- Effective-dated PPh 21 TER (PP 58/2023) & Pasal 17 tax brackets (zero hardcoded tax rates).
CREATE TABLE tax_configurations (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id       UUID          NOT NULL REFERENCES tenants(id) ON DELETE RESTRICT,
    company_id      UUID          REFERENCES companies(id) ON DELETE RESTRICT,
    country_code    CHAR(2)       NOT NULL DEFAULT 'ID',
    scheme          VARCHAR(24)   NOT NULL CHECK (scheme IN ('pph21_ter', 'pph21_pasal17')),
    ter_category    VARCHAR(8)    CHECK (ter_category IS NULL OR ter_category IN ('A', 'B', 'C')),
    min_income      NUMERIC(15,2) NOT NULL CHECK (min_income >= 0),
    max_income      NUMERIC(15,2) CHECK (max_income IS NULL OR max_income >= min_income),
    rate_percent    NUMERIC(7,4)  NOT NULL CHECK (rate_percent >= 0 AND rate_percent <= 100),
    effective_from  DATE          NOT NULL,
    effective_to    DATE,
    regulation_ref  VARCHAR(120),
    created_at      TIMESTAMPTZ   NOT NULL DEFAULT NOW(),
    CHECK (effective_to IS NULL OR effective_to >= effective_from)
);
CREATE INDEX idx_tax_configs_lookup ON tax_configurations (country_code, scheme, ter_category, effective_from);

-- Effective-dated BPJS Kesehatan & Ketenagakerjaan rates and wage caps (zero hardcoded rates).
CREATE TABLE bpjs_configurations (
    id                      UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id               UUID          NOT NULL REFERENCES tenants(id) ON DELETE RESTRICT,
    company_id              UUID          REFERENCES companies(id) ON DELETE RESTRICT,
    program_code            VARCHAR(32)   NOT NULL
                            CHECK (program_code IN ('bpjs_kes', 'jht', 'jp', 'jkm', 'jkk_very_low', 'jkk_low', 'jkk_medium', 'jkk_high', 'jkk_very_high')),
    employer_rate_percent   NUMERIC(7,4)  NOT NULL CHECK (employer_rate_percent >= 0 AND employer_rate_percent <= 100),
    employee_rate_percent   NUMERIC(7,4)  NOT NULL CHECK (employee_rate_percent >= 0 AND employee_rate_percent <= 100),
    wage_cap_amount         NUMERIC(15,2) CHECK (wage_cap_amount IS NULL OR wage_cap_amount > 0),
    effective_from          DATE          NOT NULL,
    effective_to            DATE,
    regulation_ref          VARCHAR(120),
    created_at              TIMESTAMPTZ   NOT NULL DEFAULT NOW(),
    CHECK (effective_to IS NULL OR effective_to >= effective_from)
);
CREATE INDEX idx_bpjs_configs_lookup ON bpjs_configurations (program_code, effective_from DESC);

CREATE TABLE payroll_periods (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id       UUID        NOT NULL REFERENCES tenants(id) ON DELETE RESTRICT,
    company_id      UUID        NOT NULL REFERENCES companies(id) ON DELETE RESTRICT,
    code            VARCHAR(32) NOT NULL,
    name            VARCHAR(100) NOT NULL,
    start_date      DATE        NOT NULL,
    end_date        DATE        NOT NULL,
    pay_date        DATE        NOT NULL,
    status          VARCHAR(24) NOT NULL DEFAULT 'open' CHECK (status IN ('open', 'locked', 'closed')),
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (company_id, code),
    CHECK (end_date >= start_date)
);
CREATE INDEX idx_payroll_periods_company ON payroll_periods (company_id, start_date DESC);

CREATE TABLE payroll_runs (
    id                   UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id            UUID          NOT NULL REFERENCES tenants(id) ON DELETE RESTRICT,
    company_id           UUID          NOT NULL REFERENCES companies(id) ON DELETE RESTRICT,
    payroll_period_id    UUID          NOT NULL REFERENCES payroll_periods(id) ON DELETE RESTRICT,
    run_code             VARCHAR(40)   NOT NULL,
    run_type             VARCHAR(24)   NOT NULL DEFAULT 'regular'
                         CHECK (run_type IN ('regular', 'thr', 'off_cycle', 'final_settlement')),
    include_thr          BOOLEAN       NOT NULL DEFAULT FALSE,
    status               VARCHAR(24)   NOT NULL DEFAULT 'draft'
                         CHECK (status IN ('draft', 'processing', 'pending_approval', 'approved', 'finalized', 'cancelled')),
    workflow_instance_id UUID          REFERENCES workflow_instances(id) ON DELETE SET NULL,
    total_gross          NUMERIC(18,2) NOT NULL DEFAULT 0,
    total_deductions     NUMERIC(18,2) NOT NULL DEFAULT 0,
    total_net            NUMERIC(18,2) NOT NULL DEFAULT 0,
    finalized_at         TIMESTAMPTZ,
    finalized_by         UUID          REFERENCES users(id) ON DELETE SET NULL,
    created_at           TIMESTAMPTZ   NOT NULL DEFAULT NOW(),
    updated_at           TIMESTAMPTZ   NOT NULL DEFAULT NOW(),
    created_by           UUID          REFERENCES users(id) ON DELETE SET NULL,
    UNIQUE (company_id, run_code)
);
CREATE INDEX idx_payroll_runs_company_period ON payroll_runs (company_id, payroll_period_id, status);

CREATE TABLE payroll_run_employees (
    id                   UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id            UUID        NOT NULL REFERENCES tenants(id) ON DELETE RESTRICT,
    payroll_run_id       UUID        NOT NULL REFERENCES payroll_runs(id) ON DELETE CASCADE,
    employee_id          UUID        NOT NULL REFERENCES employees(id) ON DELETE RESTRICT,
    salary_assignment_id UUID        NOT NULL REFERENCES salary_assignments(id) ON DELETE RESTRICT,
    status               VARCHAR(24) NOT NULL DEFAULT 'queued' CHECK (status IN ('queued', 'calculated', 'failed', 'excluded')),
    error_message        TEXT,
    created_at           TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (payroll_run_id, employee_id)
);

-- Immutable finalized salary slips (no deleted_at; stores calculation & statutory snapshots for full reproducibility).
CREATE TABLE salary_slips (
    id                    UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id             UUID          NOT NULL REFERENCES tenants(id) ON DELETE RESTRICT,
    company_id            UUID          NOT NULL REFERENCES companies(id) ON DELETE RESTRICT,
    payroll_run_id        UUID          NOT NULL REFERENCES payroll_runs(id) ON DELETE RESTRICT,
    payroll_period_id     UUID          NOT NULL REFERENCES payroll_periods(id) ON DELETE RESTRICT,
    employee_id           UUID          NOT NULL REFERENCES employees(id) ON DELETE RESTRICT,
    salary_structure_id   UUID          NOT NULL REFERENCES salary_structures(id) ON DELETE RESTRICT,
    slip_number           VARCHAR(48)   NOT NULL,
    currency              CHAR(3)       NOT NULL DEFAULT 'IDR',
    ptkp_status_snapshot  VARCHAR(12)   NOT NULL,
    tax_method_snapshot   VARCHAR(16)   NOT NULL,
    working_days          NUMERIC(5,2)  NOT NULL DEFAULT 0,
    paid_days             NUMERIC(5,2)  NOT NULL DEFAULT 0,
    base_salary           NUMERIC(15,2) NOT NULL DEFAULT 0,
    thr_amount            NUMERIC(15,2) NOT NULL DEFAULT 0,
    gross_pay             NUMERIC(15,2) NOT NULL DEFAULT 0,
    total_deductions      NUMERIC(15,2) NOT NULL DEFAULT 0,
    pph21_tax             NUMERIC(15,2) NOT NULL DEFAULT 0,
    bpjs_employee_total   NUMERIC(15,2) NOT NULL DEFAULT 0,
    bpjs_employer_total   NUMERIC(15,2) NOT NULL DEFAULT 0,
    net_pay               NUMERIC(15,2) NOT NULL DEFAULT 0,
    status                VARCHAR(24)   NOT NULL DEFAULT 'draft' CHECK (status IN ('draft', 'finalized', 'voided')),
    calculation_snapshot  JSONB         NOT NULL DEFAULT '{}'::jsonb,
    finalized_at          TIMESTAMPTZ,
    created_at            TIMESTAMPTZ   NOT NULL DEFAULT NOW(),
    UNIQUE (company_id, slip_number),
    UNIQUE (payroll_run_id, employee_id)
);
CREATE INDEX idx_salary_slips_emp_period ON salary_slips (company_id, employee_id, payroll_period_id);
CREATE INDEX idx_salary_slips_run ON salary_slips (payroll_run_id, status);

CREATE TABLE salary_slip_components (
    id                  UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id           UUID          NOT NULL REFERENCES tenants(id) ON DELETE RESTRICT,
    salary_slip_id      UUID          NOT NULL REFERENCES salary_slips(id) ON DELETE RESTRICT,
    salary_component_id UUID          REFERENCES salary_components(id) ON DELETE RESTRICT,
    component_code      VARCHAR(32)   NOT NULL,
    component_name      VARCHAR(150)  NOT NULL,
    component_type      VARCHAR(24)   NOT NULL CHECK (component_type IN ('earning', 'deduction', 'employer_contribution')),
    amount              NUMERIC(15,2) NOT NULL,
    created_at          TIMESTAMPTZ   NOT NULL DEFAULT NOW()
);
CREATE INDEX idx_salary_slip_components_slip ON salary_slip_components (salary_slip_id);

CREATE TABLE payroll_adjustments (
    id                   UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id            UUID          NOT NULL REFERENCES tenants(id) ON DELETE RESTRICT,
    company_id           UUID          NOT NULL REFERENCES companies(id) ON DELETE RESTRICT,
    employee_id          UUID          NOT NULL REFERENCES employees(id) ON DELETE RESTRICT,
    payroll_period_id    UUID          NOT NULL REFERENCES payroll_periods(id) ON DELETE RESTRICT,
    salary_component_id  UUID          NOT NULL REFERENCES salary_components(id) ON DELETE RESTRICT,
    reference_slip_id    UUID          REFERENCES salary_slips(id) ON DELETE RESTRICT,
    adjustment_type      VARCHAR(24)   NOT NULL CHECK (adjustment_type IN ('bonus', 'retro_pay', 'reimbursement', 'deduction', 'correction')),
    amount               NUMERIC(15,2) NOT NULL CHECK (amount <> 0),
    reason               TEXT          NOT NULL,
    status               VARCHAR(24)   NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'applied', 'cancelled')),
    applied_in_run_id    UUID          REFERENCES payroll_runs(id) ON DELETE SET NULL,
    created_at           TIMESTAMPTZ   NOT NULL DEFAULT NOW(),
    created_by           UUID          REFERENCES users(id) ON DELETE SET NULL
);
CREATE INDEX idx_payroll_adjustments_period ON payroll_adjustments (company_id, payroll_period_id, status);

-- Migration 000009: Recruitment (Domain I)

CREATE TABLE job_requisitions (
    id                   UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id            UUID          NOT NULL REFERENCES tenants(id) ON DELETE RESTRICT,
    company_id           UUID          NOT NULL REFERENCES companies(id) ON DELETE RESTRICT,
    department_id        UUID          NOT NULL REFERENCES departments(id) ON DELETE RESTRICT,
    designation_id       UUID          NOT NULL REFERENCES designations(id) ON DELETE RESTRICT,
    job_position_id      UUID          REFERENCES job_positions(id) ON DELETE SET NULL,
    requested_by         UUID          NOT NULL REFERENCES employees(id) ON DELETE RESTRICT,
    requisition_code     VARCHAR(40)   NOT NULL,
    title                VARCHAR(180)  NOT NULL,
    headcount            INT           NOT NULL DEFAULT 1 CHECK (headcount > 0),
    budget_min           NUMERIC(15,2) CHECK (budget_min IS NULL OR budget_min >= 0),
    budget_max           NUMERIC(15,2) CHECK (budget_max IS NULL OR budget_max >= 0),
    target_hire_date     DATE,
    justification        TEXT,
    status               VARCHAR(24)   NOT NULL DEFAULT 'draft'
                         CHECK (status IN ('draft', 'pending_approval', 'approved', 'rejected', 'closed', 'cancelled')),
    workflow_instance_id UUID          REFERENCES workflow_instances(id) ON DELETE SET NULL,
    created_at           TIMESTAMPTZ   NOT NULL DEFAULT NOW(),
    updated_at           TIMESTAMPTZ   NOT NULL DEFAULT NOW(),
    created_by           UUID          REFERENCES users(id) ON DELETE SET NULL,
    deleted_at           TIMESTAMPTZ,
    CHECK (budget_min IS NULL OR budget_max IS NULL OR budget_max >= budget_min)
);
CREATE UNIQUE INDEX uq_job_requisitions_company_code_active ON job_requisitions (company_id, LOWER(requisition_code)) WHERE deleted_at IS NULL;

CREATE TABLE job_openings (
    id                 UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id          UUID         NOT NULL REFERENCES tenants(id) ON DELETE RESTRICT,
    company_id         UUID         NOT NULL REFERENCES companies(id) ON DELETE RESTRICT,
    job_requisition_id UUID         REFERENCES job_requisitions(id) ON DELETE SET NULL,
    department_id      UUID         NOT NULL REFERENCES departments(id) ON DELETE RESTRICT,
    designation_id     UUID         NOT NULL REFERENCES designations(id) ON DELETE RESTRICT,
    branch_id          UUID         REFERENCES branches(id) ON DELETE SET NULL,
    title              VARCHAR(180) NOT NULL,
    description        TEXT,
    headcount          INT          NOT NULL DEFAULT 1 CHECK (headcount > 0),
    hired_count        INT          NOT NULL DEFAULT 0 CHECK (hired_count >= 0),
    status             VARCHAR(24)  NOT NULL DEFAULT 'open' CHECK (status IN ('draft', 'open', 'paused', 'closed', 'filled')),
    published_at       TIMESTAMPTZ,
    closes_at          DATE,
    created_at         TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    updated_at         TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    created_by         UUID         REFERENCES users(id) ON DELETE SET NULL,
    deleted_at         TIMESTAMPTZ
);
CREATE INDEX idx_job_openings_company_status ON job_openings (company_id, status) WHERE deleted_at IS NULL;

CREATE TABLE candidate_profiles (
    id                UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id         UUID         NOT NULL REFERENCES tenants(id) ON DELETE RESTRICT,
    full_name         VARCHAR(150) NOT NULL,
    email             VARCHAR(255) NOT NULL,
    phone             VARCHAR(40),
    current_company   VARCHAR(150),
    current_title     VARCHAR(150),
    years_experience  NUMERIC(4,1) CHECK (years_experience IS NULL OR years_experience >= 0),
    resume_storage_key TEXT,
    linkedin_url      TEXT,
    source            VARCHAR(48),
    created_at        TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    updated_at        TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    deleted_at        TIMESTAMPTZ
);
CREATE UNIQUE INDEX uq_candidate_profiles_tenant_email_active ON candidate_profiles (tenant_id, LOWER(email)) WHERE deleted_at IS NULL;

CREATE TABLE job_applicants (
    id                   UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id            UUID        NOT NULL REFERENCES tenants(id) ON DELETE RESTRICT,
    company_id           UUID        NOT NULL REFERENCES companies(id) ON DELETE RESTRICT,
    job_opening_id       UUID        NOT NULL REFERENCES job_openings(id) ON DELETE RESTRICT,
    candidate_profile_id UUID        NOT NULL REFERENCES candidate_profiles(id) ON DELETE RESTRICT,
    stage                VARCHAR(32) NOT NULL DEFAULT 'applied'
                         CHECK (stage IN ('applied', 'screening', 'interview', 'technical', 'offer', 'hired', 'rejected', 'withdrawn')),
    overall_rating       NUMERIC(3,2) CHECK (overall_rating IS NULL OR overall_rating BETWEEN 0 AND 5),
    applied_at           TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at           TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (job_opening_id, candidate_profile_id)
);
CREATE INDEX idx_job_applicants_opening_stage ON job_applicants (company_id, job_opening_id, stage);

CREATE TABLE interviews (
    id                 UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id          UUID        NOT NULL REFERENCES tenants(id) ON DELETE RESTRICT,
    company_id         UUID        NOT NULL REFERENCES companies(id) ON DELETE RESTRICT,
    job_applicant_id   UUID        NOT NULL REFERENCES job_applicants(id) ON DELETE CASCADE,
    round_number       SMALLINT    NOT NULL DEFAULT 1 CHECK (round_number > 0),
    interview_type     VARCHAR(32) NOT NULL CHECK (interview_type IN ('hr_screen', 'technical', 'panel', 'cultural', 'final')),
    scheduled_start_at TIMESTAMPTZ NOT NULL,
    scheduled_end_at   TIMESTAMPTZ NOT NULL,
    location_or_link   TEXT,
    status             VARCHAR(24) NOT NULL DEFAULT 'scheduled'
                       CHECK (status IN ('scheduled', 'completed', 'cancelled', 'no_show')),
    created_at         TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at         TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    created_by         UUID        REFERENCES users(id) ON DELETE SET NULL,
    CHECK (scheduled_end_at > scheduled_start_at)
);
CREATE INDEX idx_interviews_applicant ON interviews (job_applicant_id, round_number);

CREATE TABLE interview_feedback (
    id                UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id         UUID        NOT NULL REFERENCES tenants(id) ON DELETE RESTRICT,
    interview_id      UUID        NOT NULL REFERENCES interviews(id) ON DELETE CASCADE,
    interviewer_id    UUID        NOT NULL REFERENCES employees(id) ON DELETE RESTRICT,
    score             NUMERIC(3,2) NOT NULL CHECK (score BETWEEN 0 AND 5),
    recommendation    VARCHAR(24) NOT NULL CHECK (recommendation IN ('strong_hire', 'hire', 'neutral', 'no_hire', 'strong_no_hire')),
    strengths         TEXT,
    concerns          TEXT,
    submitted_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (interview_id, interviewer_id)
);

CREATE TABLE job_offers (
    id                    UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id             UUID          NOT NULL REFERENCES tenants(id) ON DELETE RESTRICT,
    company_id            UUID          NOT NULL REFERENCES companies(id) ON DELETE RESTRICT,
    job_applicant_id      UUID          NOT NULL REFERENCES job_applicants(id) ON DELETE RESTRICT,
    offer_number          VARCHAR(48)   NOT NULL,
    offered_designation_id UUID         NOT NULL REFERENCES designations(id) ON DELETE RESTRICT,
    offered_department_id UUID          NOT NULL REFERENCES departments(id) ON DELETE RESTRICT,
    offered_base_salary   NUMERIC(15,2) NOT NULL CHECK (offered_base_salary >= 0),
    currency              CHAR(3)       NOT NULL DEFAULT 'IDR',
    proposed_join_date    DATE          NOT NULL,
    expires_at            TIMESTAMPTZ,
    status                VARCHAR(24)   NOT NULL DEFAULT 'draft'
                          CHECK (status IN ('draft', 'sent', 'accepted', 'declined', 'expired', 'withdrawn')),
    accepted_at           TIMESTAMPTZ,
    converted_employee_id UUID          REFERENCES employees(id) ON DELETE SET NULL,
    created_at            TIMESTAMPTZ   NOT NULL DEFAULT NOW(),
    updated_at            TIMESTAMPTZ   NOT NULL DEFAULT NOW(),
    created_by            UUID          REFERENCES users(id) ON DELETE SET NULL,
    UNIQUE (company_id, offer_number)
);
CREATE INDEX idx_job_offers_applicant ON job_offers (job_applicant_id, status);

-- Migration 000010: Performance Management (Domain J)

CREATE TABLE performance_cycles (
    id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id   UUID         NOT NULL REFERENCES tenants(id) ON DELETE RESTRICT,
    company_id  UUID         NOT NULL REFERENCES companies(id) ON DELETE RESTRICT,
    code        VARCHAR(32)  NOT NULL,
    name        VARCHAR(150) NOT NULL,
    start_date  DATE         NOT NULL,
    end_date    DATE         NOT NULL,
    status      VARCHAR(24)  NOT NULL DEFAULT 'draft' CHECK (status IN ('draft', 'active', 'review', 'closed')),
    created_at  TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    updated_at  TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    created_by  UUID         REFERENCES users(id) ON DELETE SET NULL,
    UNIQUE (company_id, code),
    CHECK (end_date >= start_date)
);

CREATE TABLE performance_ratings (
    id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id   UUID         NOT NULL REFERENCES tenants(id) ON DELETE RESTRICT,
    company_id  UUID         NOT NULL REFERENCES companies(id) ON DELETE RESTRICT,
    code        VARCHAR(32)  NOT NULL,
    label       VARCHAR(100) NOT NULL,
    min_score   NUMERIC(4,2) NOT NULL,
    max_score   NUMERIC(4,2) NOT NULL,
    created_at  TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    UNIQUE (company_id, code),
    CHECK (max_score >= min_score)
);

CREATE TABLE performance_goals (
    id                   UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id            UUID         NOT NULL REFERENCES tenants(id) ON DELETE RESTRICT,
    company_id           UUID         NOT NULL REFERENCES companies(id) ON DELETE RESTRICT,
    performance_cycle_id UUID         NOT NULL REFERENCES performance_cycles(id) ON DELETE RESTRICT,
    employee_id          UUID         NOT NULL REFERENCES employees(id) ON DELETE RESTRICT,
    title                VARCHAR(200) NOT NULL,
    description          TEXT,
    weight_percent       NUMERIC(5,2) NOT NULL CHECK (weight_percent > 0 AND weight_percent <= 100),
    target_value         VARCHAR(100),
    achieved_value       VARCHAR(100),
    progress_percent     NUMERIC(5,2) NOT NULL DEFAULT 0 CHECK (progress_percent BETWEEN 0 AND 100),
    status               VARCHAR(24)  NOT NULL DEFAULT 'active' CHECK (status IN ('draft', 'active', 'completed', 'cancelled')),
    created_at           TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    updated_at           TIMESTAMPTZ  NOT NULL DEFAULT NOW()
);
CREATE INDEX idx_perf_goals_cycle_emp ON performance_goals (performance_cycle_id, employee_id);

CREATE TABLE performance_reviews (
    id                    UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id             UUID         NOT NULL REFERENCES tenants(id) ON DELETE RESTRICT,
    company_id            UUID         NOT NULL REFERENCES companies(id) ON DELETE RESTRICT,
    performance_cycle_id  UUID         NOT NULL REFERENCES performance_cycles(id) ON DELETE RESTRICT,
    employee_id           UUID         NOT NULL REFERENCES employees(id) ON DELETE RESTRICT,
    reviewer_employee_id  UUID         NOT NULL REFERENCES employees(id) ON DELETE RESTRICT,
    final_score           NUMERIC(4,2) CHECK (final_score IS NULL OR final_score BETWEEN 0 AND 5),
    performance_rating_id UUID         REFERENCES performance_ratings(id) ON DELETE RESTRICT,
    summary               TEXT,
    status                VARCHAR(24)  NOT NULL DEFAULT 'draft'
                          CHECK (status IN ('draft', 'self_review', 'manager_review', 'calibrated', 'completed')),
    completed_at          TIMESTAMPTZ,
    created_at            TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    updated_at            TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    UNIQUE (performance_cycle_id, employee_id)
);
CREATE INDEX idx_perf_reviews_company_cycle ON performance_reviews (company_id, performance_cycle_id, status);

CREATE TABLE performance_review_details (
    id                    UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id             UUID         NOT NULL REFERENCES tenants(id) ON DELETE RESTRICT,
    performance_review_id UUID         NOT NULL REFERENCES performance_reviews(id) ON DELETE CASCADE,
    performance_goal_id   UUID         REFERENCES performance_goals(id) ON DELETE SET NULL,
    criterion_name        VARCHAR(150) NOT NULL,
    weight_percent        NUMERIC(5,2) NOT NULL CHECK (weight_percent > 0 AND weight_percent <= 100),
    self_score            NUMERIC(4,2) CHECK (self_score IS NULL OR self_score BETWEEN 0 AND 5),
    manager_score         NUMERIC(4,2) CHECK (manager_score IS NULL OR manager_score BETWEEN 0 AND 5),
    comments              TEXT,
    created_at            TIMESTAMPTZ  NOT NULL DEFAULT NOW()
);
CREATE INDEX idx_perf_review_details_review ON performance_review_details (performance_review_id);

CREATE TABLE performance_feedback (
    id                    UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id             UUID        NOT NULL REFERENCES tenants(id) ON DELETE RESTRICT,
    performance_review_id UUID        NOT NULL REFERENCES performance_reviews(id) ON DELETE CASCADE,
    author_employee_id    UUID        NOT NULL REFERENCES employees(id) ON DELETE RESTRICT,
    feedback_type         VARCHAR(24) NOT NULL CHECK (feedback_type IN ('self', 'manager', 'peer', 'subordinate')),
    content               TEXT        NOT NULL,
    is_anonymous          BOOLEAN     NOT NULL DEFAULT FALSE,
    created_at            TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX idx_perf_feedback_review ON performance_feedback (performance_review_id);

-- Migration 000011: Expense Management (Domain K)

CREATE TABLE expense_categories (
    id                UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id         UUID          NOT NULL REFERENCES tenants(id) ON DELETE RESTRICT,
    company_id        UUID          NOT NULL REFERENCES companies(id) ON DELETE RESTRICT,
    code              VARCHAR(32)   NOT NULL,
    name              VARCHAR(120)  NOT NULL,
    max_amount_limit  NUMERIC(15,2) CHECK (max_amount_limit IS NULL OR max_amount_limit > 0),
    requires_receipt  BOOLEAN       NOT NULL DEFAULT TRUE,
    is_active         BOOLEAN       NOT NULL DEFAULT TRUE,
    created_at        TIMESTAMPTZ   NOT NULL DEFAULT NOW(),
    updated_at        TIMESTAMPTZ   NOT NULL DEFAULT NOW(),
    deleted_at        TIMESTAMPTZ
);
CREATE UNIQUE INDEX uq_expense_categories_company_code_active ON expense_categories (company_id, LOWER(code)) WHERE deleted_at IS NULL;

CREATE TABLE expense_claims (
    id                   UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id            UUID          NOT NULL REFERENCES tenants(id) ON DELETE RESTRICT,
    company_id           UUID          NOT NULL REFERENCES companies(id) ON DELETE RESTRICT,
    employee_id          UUID          NOT NULL REFERENCES employees(id) ON DELETE RESTRICT,
    claim_number         VARCHAR(48)   NOT NULL,
    title                VARCHAR(180)  NOT NULL,
    currency             CHAR(3)       NOT NULL DEFAULT 'IDR',
    total_claimed_amount NUMERIC(15,2) NOT NULL DEFAULT 0 CHECK (total_claimed_amount >= 0),
    total_approved_amount NUMERIC(15,2) NOT NULL DEFAULT 0 CHECK (total_approved_amount >= 0),
    status               VARCHAR(24)   NOT NULL DEFAULT 'draft'
                         CHECK (status IN ('draft', 'submitted', 'approved', 'rejected', 'reimbursed', 'cancelled')),
    workflow_instance_id UUID          REFERENCES workflow_instances(id) ON DELETE SET NULL,
    submitted_at         TIMESTAMPTZ,
    approved_at          TIMESTAMPTZ,
    created_at           TIMESTAMPTZ   NOT NULL DEFAULT NOW(),
    updated_at           TIMESTAMPTZ   NOT NULL DEFAULT NOW(),
    created_by           UUID          REFERENCES users(id) ON DELETE SET NULL,
    UNIQUE (company_id, claim_number)
);
CREATE INDEX idx_expense_claims_company_status ON expense_claims (company_id, status, created_at DESC);
CREATE INDEX idx_expense_claims_emp ON expense_claims (employee_id, created_at DESC);

CREATE TABLE expense_claim_items (
    id                  UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id           UUID          NOT NULL REFERENCES tenants(id) ON DELETE RESTRICT,
    expense_claim_id    UUID          NOT NULL REFERENCES expense_claims(id) ON DELETE CASCADE,
    expense_category_id UUID          NOT NULL REFERENCES expense_categories(id) ON DELETE RESTRICT,
    expense_date        DATE          NOT NULL,
    merchant_name       VARCHAR(150),
    description         TEXT          NOT NULL,
    claimed_amount      NUMERIC(15,2) NOT NULL CHECK (claimed_amount > 0),
    approved_amount     NUMERIC(15,2) CHECK (approved_amount IS NULL OR approved_amount >= 0),
    created_at          TIMESTAMPTZ   NOT NULL DEFAULT NOW()
);
CREATE INDEX idx_expense_claim_items_claim ON expense_claim_items (expense_claim_id);

CREATE TABLE expense_attachments (
    id                    UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id             UUID         NOT NULL REFERENCES tenants(id) ON DELETE RESTRICT,
    expense_claim_id      UUID         NOT NULL REFERENCES expense_claims(id) ON DELETE CASCADE,
    expense_claim_item_id UUID         REFERENCES expense_claim_items(id) ON DELETE SET NULL,
    file_name             VARCHAR(255) NOT NULL,
    storage_key           TEXT         NOT NULL,
    mime_type             VARCHAR(100),
    file_size_bytes       BIGINT       CHECK (file_size_bytes IS NULL OR file_size_bytes >= 0),
    uploaded_by           UUID         REFERENCES users(id) ON DELETE SET NULL,
    created_at            TIMESTAMPTZ  NOT NULL DEFAULT NOW()
);
CREATE INDEX idx_expense_attachments_claim ON expense_attachments (expense_claim_id);

CREATE TABLE expense_reimbursements (
    id                   UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id            UUID          NOT NULL REFERENCES tenants(id) ON DELETE RESTRICT,
    company_id           UUID          NOT NULL REFERENCES companies(id) ON DELETE RESTRICT,
    expense_claim_id     UUID          NOT NULL REFERENCES expense_claims(id) ON DELETE RESTRICT,
    payroll_run_id       UUID          REFERENCES payroll_runs(id) ON DELETE SET NULL,
    payment_method       VARCHAR(32)   NOT NULL CHECK (payment_method IN ('bank_transfer', 'payroll', 'cash')),
    paid_amount          NUMERIC(15,2) NOT NULL CHECK (paid_amount > 0),
    payment_reference    VARCHAR(100),
    paid_at              TIMESTAMPTZ   NOT NULL DEFAULT NOW(),
    paid_by              UUID          REFERENCES users(id) ON DELETE SET NULL,
    created_at           TIMESTAMPTZ   NOT NULL DEFAULT NOW(),
    UNIQUE (expense_claim_id)
);

-- Migration 000012: Notification & Audit (Domain L)

CREATE TABLE notification_templates (
    id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id   UUID         NOT NULL REFERENCES tenants(id) ON DELETE RESTRICT,
    code        VARCHAR(64)  NOT NULL,
    channel     VARCHAR(24)  NOT NULL CHECK (channel IN ('in_app', 'email', 'push', 'whatsapp')),
    subject     VARCHAR(200),
    body_template TEXT       NOT NULL,
    is_active   BOOLEAN      NOT NULL DEFAULT TRUE,
    created_at  TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    updated_at  TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    UNIQUE (tenant_id, code, channel)
);

CREATE TABLE notifications (
    id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id   UUID         NOT NULL REFERENCES tenants(id) ON DELETE RESTRICT,
    company_id  UUID         REFERENCES companies(id) ON DELETE SET NULL,
    user_id     UUID         NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    channel     VARCHAR(24)  NOT NULL DEFAULT 'in_app' CHECK (channel IN ('in_app', 'email', 'push', 'whatsapp')),
    title       VARCHAR(200) NOT NULL,
    body        TEXT         NOT NULL,
    entity_type VARCHAR(48),
    entity_id   UUID,
    status      VARCHAR(24)  NOT NULL DEFAULT 'unread' CHECK (status IN ('unread', 'read', 'sent', 'failed')),
    read_at     TIMESTAMPTZ,
    created_at  TIMESTAMPTZ  NOT NULL DEFAULT NOW()
);
CREATE INDEX idx_notifications_user_unread ON notifications (user_id, created_at DESC) WHERE read_at IS NULL;

CREATE TABLE notification_preferences (
    id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id   UUID        NOT NULL REFERENCES tenants(id) ON DELETE RESTRICT,
    user_id     UUID        NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    event_code  VARCHAR(64) NOT NULL,
    channel     VARCHAR(24) NOT NULL CHECK (channel IN ('in_app', 'email', 'push', 'whatsapp')),
    is_enabled  BOOLEAN     NOT NULL DEFAULT TRUE,
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (user_id, event_code, channel)
);

-- Immutable append-only audit log (no deleted_at; stores redacted field diffs, never raw passwords/tokens/NIK).
CREATE TABLE audit_logs (
    id            UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id     UUID        NOT NULL REFERENCES tenants(id) ON DELETE RESTRICT,
    company_id    UUID        REFERENCES companies(id) ON DELETE RESTRICT,
    actor_user_id UUID        REFERENCES users(id) ON DELETE SET NULL,
    action        VARCHAR(64) NOT NULL,
    entity_type   VARCHAR(64) NOT NULL,
    entity_id     UUID,
    changed_fields JSONB      NOT NULL DEFAULT '{}'::jsonb,
    request_id    VARCHAR(64),
    ip_address    INET,
    user_agent    TEXT,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX idx_audit_logs_company_time ON audit_logs (company_id, created_at DESC);
CREATE INDEX idx_audit_logs_entity ON audit_logs (entity_type, entity_id, created_at DESC);
CREATE INDEX idx_audit_logs_actor ON audit_logs (actor_user_id, created_at DESC);

CREATE TABLE system_settings (
    id            UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id     UUID        NOT NULL REFERENCES tenants(id) ON DELETE RESTRICT,
    company_id    UUID        REFERENCES companies(id) ON DELETE CASCADE,
    setting_key   VARCHAR(100) NOT NULL,
    setting_value JSONB       NOT NULL,
    description   TEXT,
    updated_by    UUID        REFERENCES users(id) ON DELETE SET NULL,
    updated_at    TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE UNIQUE INDEX uq_system_settings_scope ON system_settings (tenant_id, COALESCE(company_id, '00000000-0000-0000-0000-000000000000'::uuid), LOWER(setting_key));

