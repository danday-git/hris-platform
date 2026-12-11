-- 000002_organization.up.sql
-- Organization Management: companies, branches, work_locations, departments, designations, grades, employment_types

CREATE TABLE companies (
    id                UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id         UUID         NOT NULL REFERENCES tenants(id) ON DELETE RESTRICT,
    code              VARCHAR(40)  NOT NULL,
    name              VARCHAR(180) NOT NULL,
    legal_name        VARCHAR(200),
    tax_id            VARCHAR(60),  -- NPWP
    currency          CHAR(3)      NOT NULL DEFAULT 'IDR',
    default_timezone  VARCHAR(64)  NOT NULL DEFAULT 'Asia/Jakarta',
    country_code      CHAR(2)      NOT NULL DEFAULT 'ID',
    is_active         BOOLEAN      NOT NULL DEFAULT TRUE,
    created_at        TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    updated_at        TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    created_by        UUID,
    updated_by        UUID,
    deleted_at        TIMESTAMPTZ
);

CREATE UNIQUE INDEX ux_companies_tenant_code ON companies(tenant_id, code) WHERE deleted_at IS NULL;

CREATE TABLE branches (
    id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id   UUID         NOT NULL REFERENCES tenants(id) ON DELETE RESTRICT,
    company_id  UUID         NOT NULL REFERENCES companies(id) ON DELETE RESTRICT,
    code        VARCHAR(40)  NOT NULL,
    name        VARCHAR(150) NOT NULL,
    address     TEXT,
    city        VARCHAR(100),
    timezone    VARCHAR(64)  NOT NULL DEFAULT 'Asia/Jakarta',
    latitude    NUMERIC(9,6),
    longitude   NUMERIC(9,6),
    geofence_m  INTEGER      DEFAULT 200,
    is_active   BOOLEAN      NOT NULL DEFAULT TRUE,
    created_at  TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    updated_at  TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    created_by  UUID,
    updated_by  UUID,
    deleted_at  TIMESTAMPTZ
);

CREATE UNIQUE INDEX ux_branches_company_code ON branches(company_id, code) WHERE deleted_at IS NULL;

CREATE TABLE departments (
    id                   UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id            UUID         NOT NULL REFERENCES tenants(id) ON DELETE RESTRICT,
    company_id           UUID         NOT NULL REFERENCES companies(id) ON DELETE RESTRICT,
    parent_department_id UUID         REFERENCES departments(id) ON DELETE SET NULL,
    code                 VARCHAR(40)  NOT NULL,
    name                 VARCHAR(150) NOT NULL,
    cost_center          VARCHAR(60),
    is_active            BOOLEAN      NOT NULL DEFAULT TRUE,
    created_at           TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    updated_at           TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    created_by           UUID,
    updated_by           UUID,
    deleted_at           TIMESTAMPTZ
);

CREATE UNIQUE INDEX ux_departments_company_code ON departments(company_id, code) WHERE deleted_at IS NULL;
CREATE INDEX ix_departments_parent ON departments(parent_department_id);

CREATE TABLE designations (
    id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id   UUID         NOT NULL REFERENCES tenants(id) ON DELETE RESTRICT,
    company_id  UUID         NOT NULL REFERENCES companies(id) ON DELETE RESTRICT,
    code        VARCHAR(40)  NOT NULL,
    name        VARCHAR(150) NOT NULL,
    description TEXT,
    created_at  TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    updated_at  TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    created_by  UUID,
    updated_by  UUID,
    deleted_at  TIMESTAMPTZ
);

CREATE UNIQUE INDEX ux_designations_company_code ON designations(company_id, code) WHERE deleted_at IS NULL;

CREATE TABLE employee_grades (
    id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id   UUID         NOT NULL REFERENCES tenants(id) ON DELETE RESTRICT,
    company_id  UUID         NOT NULL REFERENCES companies(id) ON DELETE RESTRICT,
    code        VARCHAR(40)  NOT NULL,
    name        VARCHAR(100) NOT NULL,
    level_rank  INTEGER      NOT NULL DEFAULT 1,
    min_salary  NUMERIC(15,2),
    max_salary  NUMERIC(15,2),
    created_at  TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    updated_at  TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    created_by  UUID,
    updated_by  UUID,
    deleted_at  TIMESTAMPTZ
);

CREATE UNIQUE INDEX ux_employee_grades_company_code ON employee_grades(company_id, code) WHERE deleted_at IS NULL;

CREATE TABLE employment_types (
    id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id   UUID         NOT NULL REFERENCES tenants(id) ON DELETE RESTRICT,
    company_id  UUID         NOT NULL REFERENCES companies(id) ON DELETE RESTRICT,
    code        VARCHAR(40)  NOT NULL, -- e.g. PKWTT, PKWT, INTERN, CONTRACT
    name        VARCHAR(100) NOT NULL,
    created_at  TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    updated_at  TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    deleted_at  TIMESTAMPTZ
);

CREATE UNIQUE INDEX ux_employment_types_company_code ON employment_types(company_id, code) WHERE deleted_at IS NULL;
