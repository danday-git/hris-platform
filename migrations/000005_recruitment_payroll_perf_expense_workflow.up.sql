-- 000005_recruitment_payroll_perf_expense_workflow.up.sql
-- Recruitment, Payroll (Indonesia PPh 21/BPJS/THR), Performance, Expense, Workflow & Approval Engine, Calendar Events

-- RECRUITMENT
CREATE TABLE job_openings (
    id             UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id      UUID         NOT NULL REFERENCES tenants(id) ON DELETE RESTRICT,
    company_id     UUID         NOT NULL REFERENCES companies(id) ON DELETE RESTRICT,
    department_id  UUID         REFERENCES departments(id) ON DELETE SET NULL,
    designation_id UUID         REFERENCES designations(id) ON DELETE SET NULL,
    title          VARCHAR(180) NOT NULL,
    headcount      INTEGER      NOT NULL DEFAULT 1 CHECK (headcount > 0),
    hired_count    INTEGER      NOT NULL DEFAULT 0,
    status         VARCHAR(30)  NOT NULL DEFAULT 'open' CHECK (status IN ('draft', 'open', 'on_hold', 'closed')),
    published_at   TIMESTAMPTZ,
    closes_at      DATE,
    created_at     TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    updated_at     TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    deleted_at     TIMESTAMPTZ
);

CREATE TABLE job_applicants (
    id             UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id      UUID         NOT NULL REFERENCES tenants(id) ON DELETE RESTRICT,
    company_id     UUID         NOT NULL REFERENCES companies(id) ON DELETE RESTRICT,
    job_opening_id UUID         NOT NULL REFERENCES job_openings(id) ON DELETE CASCADE,
    full_name      VARCHAR(150) NOT NULL,
    email          VARCHAR(255) NOT NULL,
    phone          VARCHAR(30),
    stage          VARCHAR(30)  NOT NULL DEFAULT 'applied'
                   CHECK (stage IN ('applied', 'screening', 'interview', 'offer', 'hired', 'rejected', 'withdrawn')),
    rating         SMALLINT     CHECK (rating BETWEEN 1 AND 5),
    resume_key     TEXT,
    offered_salary NUMERIC(15,2),
    hired_employee_id UUID      REFERENCES employees(id) ON DELETE SET NULL,
    created_at     TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    updated_at     TIMESTAMPTZ  NOT NULL DEFAULT NOW()
);

CREATE INDEX ix_applicants_opening_stage ON job_applicants(job_opening_id, stage);

-- PAYROLL (with Indonesia PPh 21 TER, BPJS, THR support)
CREATE TABLE salary_components (
    id               UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id        UUID         NOT NULL REFERENCES tenants(id) ON DELETE RESTRICT,
    company_id       UUID         NOT NULL REFERENCES companies(id) ON DELETE RESTRICT,
    code             VARCHAR(40)  NOT NULL, -- BASE, TRANSPORT, MEAL, BPJS_KES_EMP, BPJS_JHT_EMP, PPH21, THR
    name             VARCHAR(120) NOT NULL,
    component_type   VARCHAR(20)  NOT NULL CHECK (component_type IN ('earning', 'deduction', 'employer_contribution')),
    is_taxable       BOOLEAN      NOT NULL DEFAULT TRUE,
    formula_expr     TEXT,        -- configurable rule expression or percentage
    default_amount   NUMERIC(15,2) NOT NULL DEFAULT 0,
    created_at       TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    updated_at       TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    UNIQUE (company_id, code)
);

CREATE TABLE payroll_entries (
    id             UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id      UUID         NOT NULL REFERENCES tenants(id) ON DELETE RESTRICT,
    company_id     UUID         NOT NULL REFERENCES companies(id) ON DELETE RESTRICT,
    period_year    INTEGER      NOT NULL,
    period_month   INTEGER      NOT NULL CHECK (period_month BETWEEN 1 AND 12),
    payroll_type   VARCHAR(20)  NOT NULL DEFAULT 'monthly' CHECK (payroll_type IN ('monthly', 'thr', 'bonus')),
    status         VARCHAR(20)  NOT NULL DEFAULT 'draft' CHECK (status IN ('draft', 'processing', 'submitted', 'paid', 'cancelled')),
    total_gross    NUMERIC(18,2) NOT NULL DEFAULT 0,
    total_deductions NUMERIC(18,2) NOT NULL DEFAULT 0,
    total_net      NUMERIC(18,2) NOT NULL DEFAULT 0,
    submitted_at   TIMESTAMPTZ,
    created_at     TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    updated_at     TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    created_by     UUID,
    UNIQUE (company_id, period_year, period_month, payroll_type)
);

CREATE TABLE salary_slips (
    id                  UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id           UUID         NOT NULL REFERENCES tenants(id) ON DELETE RESTRICT,
    company_id          UUID         NOT NULL REFERENCES companies(id) ON DELETE RESTRICT,
    payroll_entry_id    UUID         NOT NULL REFERENCES payroll_entries(id) ON DELETE CASCADE,
    employee_id         UUID         NOT NULL REFERENCES employees(id) ON DELETE RESTRICT,
    period_year         INTEGER      NOT NULL,
    period_month        INTEGER      NOT NULL,
    base_salary         NUMERIC(15,2) NOT NULL,
    overtime_pay        NUMERIC(15,2) NOT NULL DEFAULT 0,
    thr_amount          NUMERIC(15,2) NOT NULL DEFAULT 0,
    gross_pay           NUMERIC(15,2) NOT NULL,
    bpjs_kes_employee   NUMERIC(15,2) NOT NULL DEFAULT 0,
    bpjs_tk_employee    NUMERIC(15,2) NOT NULL DEFAULT 0,
    pph21_tax           NUMERIC(15,2) NOT NULL DEFAULT 0,
    other_deductions    NUMERIC(15,2) NOT NULL DEFAULT 0,
    net_pay             NUMERIC(15,2) NOT NULL,
    breakdown_json      JSONB        NOT NULL DEFAULT '{}'::jsonb, -- full auditable line-item snapshot
    status              VARCHAR(20)  NOT NULL DEFAULT 'draft' CHECK (status IN ('draft', 'submitted', 'paid')),
    created_at          TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    UNIQUE (payroll_entry_id, employee_id)
);

CREATE INDEX ix_salary_slips_employee_period ON salary_slips(employee_id, period_year DESC, period_month DESC);

-- PERFORMANCE MANAGEMENT
CREATE TABLE performance_reviews (
    id             UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id      UUID         NOT NULL REFERENCES tenants(id) ON DELETE RESTRICT,
    company_id     UUID         NOT NULL REFERENCES companies(id) ON DELETE RESTRICT,
    employee_id    UUID         NOT NULL REFERENCES employees(id) ON DELETE CASCADE,
    reviewer_id    UUID         REFERENCES employees(id) ON DELETE SET NULL,
    cycle_name     VARCHAR(80)  NOT NULL, -- e.g. 2026-Q4
    overall_score  NUMERIC(4,2) CHECK (overall_score BETWEEN 0 AND 5),
    goals_json     JSONB        NOT NULL DEFAULT '[]'::jsonb,
    feedback       TEXT,
    status         VARCHAR(30)  NOT NULL DEFAULT 'draft' CHECK (status IN ('draft', 'self_review', 'manager_review', 'completed')),
    created_at     TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    updated_at     TIMESTAMPTZ  NOT NULL DEFAULT NOW()
);

-- EXPENSE MANAGEMENT
CREATE TABLE expense_claims (
    id           UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id    UUID         NOT NULL REFERENCES tenants(id) ON DELETE RESTRICT,
    company_id   UUID         NOT NULL REFERENCES companies(id) ON DELETE RESTRICT,
    employee_id  UUID         NOT NULL REFERENCES employees(id) ON DELETE CASCADE,
    category     VARCHAR(60)  NOT NULL, -- travel, meal, equipment, medical
    title        VARCHAR(180) NOT NULL,
    amount       NUMERIC(15,2) NOT NULL CHECK (amount > 0),
    currency     CHAR(3)      NOT NULL DEFAULT 'IDR',
    expense_date DATE         NOT NULL,
    receipt_key  TEXT,
    status       VARCHAR(30)  NOT NULL DEFAULT 'submitted' CHECK (status IN ('draft', 'submitted', 'approved', 'rejected', 'reimbursed')),
    decided_by   UUID         REFERENCES users(id),
    decided_at   TIMESTAMPTZ,
    created_at   TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    updated_at   TIMESTAMPTZ  NOT NULL DEFAULT NOW()
);

-- WORKFLOW & APPROVAL ENGINE
CREATE TABLE workflow_definitions (
    id            UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id     UUID         NOT NULL REFERENCES tenants(id) ON DELETE RESTRICT,
    company_id    UUID         NOT NULL REFERENCES companies(id) ON DELETE RESTRICT,
    entity_type   VARCHAR(60)  NOT NULL, -- leave_application, expense_claim, attendance_correction, payroll_entry
    name          VARCHAR(120) NOT NULL,
    steps_json    JSONB        NOT NULL, -- ordered levels, approver roles/dynamic rules, conditions
    is_active     BOOLEAN      NOT NULL DEFAULT TRUE,
    created_at    TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    updated_at    TIMESTAMPTZ  NOT NULL DEFAULT NOW()
);

CREATE TABLE approval_requests (
    id                     UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id              UUID         NOT NULL REFERENCES tenants(id) ON DELETE RESTRICT,
    company_id             UUID         NOT NULL REFERENCES companies(id) ON DELETE RESTRICT,
    workflow_definition_id UUID         REFERENCES workflow_definitions(id) ON DELETE SET NULL,
    entity_type            VARCHAR(60)  NOT NULL,
    entity_id              UUID         NOT NULL,
    requester_id           UUID         NOT NULL REFERENCES users(id),
    current_step           INTEGER      NOT NULL DEFAULT 1,
    status                 VARCHAR(30)  NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'approved', 'rejected', 'cancelled')),
    created_at             TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    updated_at             TIMESTAMPTZ  NOT NULL DEFAULT NOW()
);

CREATE TABLE approval_history (
    id                  UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    approval_request_id UUID        NOT NULL REFERENCES approval_requests(id) ON DELETE CASCADE,
    step_number         INTEGER     NOT NULL,
    actor_id            UUID        NOT NULL REFERENCES users(id),
    delegated_from_id   UUID        REFERENCES users(id),
    action              VARCHAR(20) NOT NULL CHECK (action IN ('submitted', 'approved', 'rejected', 'delegated', 'cancelled')),
    comment             TEXT,
    created_at          TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- CALENDAR EVENTS (Peoplexio Weekly Calendar widget)
CREATE TABLE calendar_events (
    id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id   UUID         NOT NULL REFERENCES tenants(id) ON DELETE RESTRICT,
    company_id  UUID         NOT NULL REFERENCES companies(id) ON DELETE RESTRICT,
    title       VARCHAR(180) NOT NULL,
    subtitle    VARCHAR(255),
    event_type  VARCHAR(30)  NOT NULL DEFAULT 'meeting' CHECK (event_type IN ('meeting', 'onboarding', 'interview', 'review', 'holiday')),
    start_at    TIMESTAMPTZ  NOT NULL,
    end_at      TIMESTAMPTZ  NOT NULL,
    accent_tone VARCHAR(20)  NOT NULL DEFAULT 'lavender' CHECK (accent_tone IN ('lavender', 'cream', 'indigo')),
    attendee_ids JSONB       NOT NULL DEFAULT '[]'::jsonb,
    created_at  TIMESTAMPTZ  NOT NULL DEFAULT NOW()
);

CREATE INDEX ix_calendar_events_company_time ON calendar_events(company_id, start_at, end_at);
