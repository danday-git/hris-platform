-- 000003_employee_onboarding_devices.up.sql
-- Employee Management, Lifecycle History, Documents, Dependents, Onboarding Tasks, Devices

CREATE TABLE employees (
    id                  UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id           UUID         NOT NULL REFERENCES tenants(id) ON DELETE RESTRICT,
    company_id          UUID         NOT NULL REFERENCES companies(id) ON DELETE RESTRICT,
    user_id             UUID         UNIQUE REFERENCES users(id) ON DELETE SET NULL,
    employee_number     VARCHAR(40)  NOT NULL,
    first_name          VARCHAR(100) NOT NULL,
    last_name           VARCHAR(100) NOT NULL,
    work_email          VARCHAR(255) NOT NULL,
    personal_email      VARCHAR(255),
    phone               VARCHAR(30),
    date_of_birth       DATE,
    gender              VARCHAR(20)  CHECK (gender IN ('male', 'female', 'other', 'prefer_not_to_say')),
    marital_status      VARCHAR(20)  CHECK (marital_status IN ('single', 'married', 'divorced', 'widowed')),
    ptkp_status         VARCHAR(10)  NOT NULL DEFAULT 'TK/0', -- Indonesia PPh 21 tax status
    national_id_enc     TEXT,        -- NIK (encrypted at application layer)
    tax_id_enc          TEXT,        -- NPWP (encrypted)
    bpjs_kes_number     VARCHAR(40),
    bpjs_tk_number      VARCHAR(40),
    bank_name           VARCHAR(80),
    bank_account_enc    TEXT,
    avatar_url          TEXT,
    branch_id           UUID         REFERENCES branches(id) ON DELETE SET NULL,
    department_id       UUID         REFERENCES departments(id) ON DELETE SET NULL,
    designation_id      UUID         REFERENCES designations(id) ON DELETE SET NULL,
    grade_id            UUID         REFERENCES employee_grades(id) ON DELETE SET NULL,
    employment_type_id  UUID         REFERENCES employment_types(id) ON DELETE SET NULL,
    manager_id          UUID         REFERENCES employees(id) ON DELETE SET NULL,
    hire_date           DATE         NOT NULL,
    probation_end_date  DATE,
    termination_date    DATE,
    status              VARCHAR(30)  NOT NULL DEFAULT 'active'
                        CHECK (status IN ('onboarding', 'active', 'probation', 'on_leave', 'resigned', 'terminated')),
    monthly_base_salary NUMERIC(15,2) NOT NULL DEFAULT 0,
    created_at          TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    updated_at          TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    created_by          UUID,
    updated_by          UUID,
    deleted_at          TIMESTAMPTZ
);

CREATE UNIQUE INDEX ux_employees_company_number ON employees(company_id, employee_number) WHERE deleted_at IS NULL;
CREATE UNIQUE INDEX ux_employees_company_email  ON employees(company_id, LOWER(work_email)) WHERE deleted_at IS NULL;
CREATE INDEX ix_employees_dept_status ON employees(company_id, department_id, status) WHERE deleted_at IS NULL;
CREATE INDEX ix_employees_manager ON employees(manager_id) WHERE deleted_at IS NULL;

-- Immutable lifecycle & employment history (transfers, promotions, resignations, terminations)
CREATE TABLE employee_status_history (
    id                  UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id           UUID         NOT NULL REFERENCES tenants(id) ON DELETE RESTRICT,
    company_id          UUID         NOT NULL REFERENCES companies(id) ON DELETE RESTRICT,
    employee_id         UUID         NOT NULL REFERENCES employees(id) ON DELETE CASCADE,
    event_type          VARCHAR(40)  NOT NULL CHECK (event_type IN ('hired', 'confirmed', 'transfer', 'promotion', 'salary_revision', 'resignation', 'termination', 'rehire')),
    effective_date      DATE         NOT NULL,
    from_department_id  UUID         REFERENCES departments(id),
    to_department_id    UUID         REFERENCES departments(id),
    from_designation_id UUID         REFERENCES designations(id),
    to_designation_id   UUID         REFERENCES designations(id),
    from_branch_id      UUID         REFERENCES branches(id),
    to_branch_id        UUID         REFERENCES branches(id),
    from_status         VARCHAR(30),
    to_status           VARCHAR(30),
    notes               TEXT,
    created_at          TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    created_by          UUID
);

CREATE INDEX ix_emp_history_employee_date ON employee_status_history(employee_id, effective_date DESC);

CREATE TABLE employee_dependents (
    id           UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    employee_id  UUID         NOT NULL REFERENCES employees(id) ON DELETE CASCADE,
    full_name    VARCHAR(150) NOT NULL,
    relationship VARCHAR(40)  NOT NULL,
    date_of_birth DATE,
    is_emergency_contact BOOLEAN NOT NULL DEFAULT FALSE,
    phone        VARCHAR(30),
    created_at   TIMESTAMPTZ  NOT NULL DEFAULT NOW()
);

CREATE TABLE employee_documents (
    id            UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id     UUID         NOT NULL REFERENCES tenants(id) ON DELETE RESTRICT,
    employee_id   UUID         NOT NULL REFERENCES employees(id) ON DELETE CASCADE,
    document_type VARCHAR(60)  NOT NULL, -- KTP, NPWP, CONTRACT, OFFER_LETTER, BPJS
    title         VARCHAR(180) NOT NULL,
    storage_key   TEXT         NOT NULL,
    mime_type     VARCHAR(100),
    file_size_b   BIGINT,
    expires_at    DATE,
    created_at    TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    created_by    UUID,
    deleted_at    TIMESTAMPTZ
);

-- Peoplexio UI: Devices accordion & asset assignment
CREATE TABLE employee_devices (
    id            UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id     UUID         NOT NULL REFERENCES tenants(id) ON DELETE RESTRICT,
    company_id    UUID         NOT NULL REFERENCES companies(id) ON DELETE RESTRICT,
    employee_id   UUID         REFERENCES employees(id) ON DELETE SET NULL,
    device_name   VARCHAR(150) NOT NULL, -- e.g. MacBook Air
    model_version VARCHAR(100),          -- e.g. Version M1
    serial_number VARCHAR(100),
    category      VARCHAR(40)  NOT NULL DEFAULT 'laptop' CHECK (category IN ('laptop', 'phone', 'monitor', 'accessory', 'other')),
    status        VARCHAR(30)  NOT NULL DEFAULT 'assigned' CHECK (status IN ('available', 'assigned', 'maintenance', 'retired')),
    assigned_at   DATE,
    returned_at   DATE,
    created_at    TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    updated_at    TIMESTAMPTZ  NOT NULL DEFAULT NOW()
);

CREATE INDEX ix_employee_devices_employee ON employee_devices(employee_id) WHERE status = 'assigned';

-- Peoplexio UI: Onboarding Progress & Onboarding Task dark card
CREATE TABLE onboarding_tasks (
    id            UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id     UUID         NOT NULL REFERENCES tenants(id) ON DELETE RESTRICT,
    company_id    UUID         NOT NULL REFERENCES companies(id) ON DELETE RESTRICT,
    employee_id   UUID         NOT NULL REFERENCES employees(id) ON DELETE CASCADE,
    title         VARCHAR(180) NOT NULL,
    category      VARCHAR(60)  NOT NULL DEFAULT 'general',
    due_at        TIMESTAMPTZ,
    is_completed  BOOLEAN      NOT NULL DEFAULT FALSE,
    completed_at  TIMESTAMPTZ,
    sort_order    INTEGER      NOT NULL DEFAULT 0,
    created_at    TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    updated_at    TIMESTAMPTZ  NOT NULL DEFAULT NOW()
);

CREATE INDEX ix_onboarding_tasks_employee ON onboarding_tasks(employee_id, sort_order);
