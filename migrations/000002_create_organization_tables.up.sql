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
