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
