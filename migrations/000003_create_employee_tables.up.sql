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
