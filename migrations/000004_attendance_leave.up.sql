-- 000004_attendance_leave.up.sql
-- Attendance Management (shifts, assignments, records, corrections) & Leave Management (types, policies, ledger, applications, holidays)

CREATE TABLE shifts (
    id                        UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id                 UUID         NOT NULL REFERENCES tenants(id) ON DELETE RESTRICT,
    company_id                UUID         NOT NULL REFERENCES companies(id) ON DELETE RESTRICT,
    name                      VARCHAR(100) NOT NULL,
    start_time                TIME         NOT NULL,
    end_time                  TIME         NOT NULL,
    late_grace_minutes        INTEGER      NOT NULL DEFAULT 15,
    early_leave_grace_minutes INTEGER      NOT NULL DEFAULT 15,
    work_hours_target         NUMERIC(4,2) NOT NULL DEFAULT 8.00,
    is_overnight              BOOLEAN      NOT NULL DEFAULT FALSE,
    created_at                TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    updated_at                TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    deleted_at                TIMESTAMPTZ
);

CREATE TABLE shift_assignments (
    id           UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id    UUID NOT NULL REFERENCES tenants(id) ON DELETE RESTRICT,
    company_id   UUID NOT NULL REFERENCES companies(id) ON DELETE RESTRICT,
    employee_id  UUID NOT NULL REFERENCES employees(id) ON DELETE CASCADE,
    shift_id     UUID NOT NULL REFERENCES shifts(id) ON DELETE RESTRICT,
    start_date   DATE NOT NULL,
    end_date     DATE,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CHECK (end_date IS NULL OR end_date >= start_date)
);

CREATE INDEX ix_shift_assignments_emp_dates ON shift_assignments(employee_id, start_date, end_date);

CREATE TABLE attendance_records (
    id                 UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id          UUID         NOT NULL REFERENCES tenants(id) ON DELETE RESTRICT,
    company_id         UUID         NOT NULL REFERENCES companies(id) ON DELETE RESTRICT,
    employee_id        UUID         NOT NULL REFERENCES employees(id) ON DELETE CASCADE,
    shift_id           UUID         REFERENCES shifts(id) ON DELETE SET NULL,
    attendance_date    DATE         NOT NULL,
    check_in_at        TIMESTAMPTZ,
    check_out_at       TIMESTAMPTZ,
    check_in_lat       NUMERIC(9,6),
    check_in_lng       NUMERIC(9,6),
    check_out_lat      NUMERIC(9,6),
    check_out_lng      NUMERIC(9,6),
    worked_minutes     INTEGER      NOT NULL DEFAULT 0,
    late_minutes       INTEGER      NOT NULL DEFAULT 0,
    early_leave_minutes INTEGER     NOT NULL DEFAULT 0,
    overtime_minutes   INTEGER      NOT NULL DEFAULT 0,
    status             VARCHAR(30)  NOT NULL DEFAULT 'present'
                       CHECK (status IN ('working', 'present', 'late', 'half_day', 'absent', 'on_leave', 'holiday')),
    source             VARCHAR(30)  NOT NULL DEFAULT 'app' CHECK (source IN ('app', 'web', 'biometric', 'manual_correction')),
    notes              TEXT,
    created_at         TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    updated_at         TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    UNIQUE (employee_id, attendance_date)
);

CREATE INDEX ix_attendance_company_date ON attendance_records(company_id, attendance_date DESC);

CREATE TABLE attendance_corrections (
    id                    UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id             UUID         NOT NULL REFERENCES tenants(id) ON DELETE RESTRICT,
    company_id            UUID         NOT NULL REFERENCES companies(id) ON DELETE RESTRICT,
    employee_id           UUID         NOT NULL REFERENCES employees(id) ON DELETE CASCADE,
    attendance_date       DATE         NOT NULL,
    requested_check_in    TIMESTAMPTZ,
    requested_check_out   TIMESTAMPTZ,
    reason                TEXT         NOT NULL,
    status                VARCHAR(30)  NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'approved', 'rejected', 'cancelled')),
    reviewed_by           UUID         REFERENCES users(id),
    reviewed_at           TIMESTAMPTZ,
    created_at            TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    updated_at            TIMESTAMPTZ  NOT NULL DEFAULT NOW()
);

-- Leave Management
CREATE TABLE holiday_calendars (
    id           UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id    UUID         NOT NULL REFERENCES tenants(id) ON DELETE RESTRICT,
    company_id   UUID         NOT NULL REFERENCES companies(id) ON DELETE RESTRICT,
    holiday_date DATE         NOT NULL,
    name         VARCHAR(150) NOT NULL,
    is_national  BOOLEAN      NOT NULL DEFAULT TRUE,
    created_at   TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    UNIQUE (company_id, holiday_date)
);

CREATE TABLE leave_types (
    id                     UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id              UUID         NOT NULL REFERENCES tenants(id) ON DELETE RESTRICT,
    company_id             UUID         NOT NULL REFERENCES companies(id) ON DELETE RESTRICT,
    code                   VARCHAR(40)  NOT NULL, -- ANNUAL, SICK, UNPAID, MATERNITY
    name                   VARCHAR(120) NOT NULL,
    is_paid                BOOLEAN      NOT NULL DEFAULT TRUE,
    default_annual_days    NUMERIC(5,2) NOT NULL DEFAULT 12.00,
    max_carry_forward_days NUMERIC(5,2) NOT NULL DEFAULT 0.00,
    allow_negative_balance BOOLEAN      NOT NULL DEFAULT FALSE,
    allow_encashment       BOOLEAN      NOT NULL DEFAULT FALSE,
    requires_attachment    BOOLEAN      NOT NULL DEFAULT FALSE,
    created_at             TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    updated_at             TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    deleted_at             TIMESTAMPTZ
);

CREATE UNIQUE INDEX ux_leave_types_company_code ON leave_types(company_id, code) WHERE deleted_at IS NULL;

CREATE TABLE leave_applications (
    id             UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id      UUID         NOT NULL REFERENCES tenants(id) ON DELETE RESTRICT,
    company_id     UUID         NOT NULL REFERENCES companies(id) ON DELETE RESTRICT,
    employee_id    UUID         NOT NULL REFERENCES employees(id) ON DELETE CASCADE,
    leave_type_id  UUID         NOT NULL REFERENCES leave_types(id) ON DELETE RESTRICT,
    start_date     DATE         NOT NULL,
    end_date       DATE         NOT NULL,
    total_days     NUMERIC(5,2) NOT NULL CHECK (total_days > 0),
    reason         TEXT         NOT NULL,
    attachment_key TEXT,
    status         VARCHAR(30)  NOT NULL DEFAULT 'draft'
                   CHECK (status IN ('draft', 'submitted', 'approved', 'rejected', 'cancelled')),
    submitted_at   TIMESTAMPTZ,
    decided_by     UUID         REFERENCES users(id),
    decided_at     TIMESTAMPTZ,
    decision_notes TEXT,
    created_at     TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    updated_at     TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    CHECK (end_date >= start_date)
);

CREATE INDEX ix_leave_apps_emp_status ON leave_applications(employee_id, status, start_date DESC);

-- Immutable Leave Ledger (credit/debit entries for auditable balance calculation)
CREATE TABLE leave_ledger (
    id                   UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id            UUID         NOT NULL REFERENCES tenants(id) ON DELETE RESTRICT,
    company_id           UUID         NOT NULL REFERENCES companies(id) ON DELETE RESTRICT,
    employee_id          UUID         NOT NULL REFERENCES employees(id) ON DELETE CASCADE,
    leave_type_id        UUID         NOT NULL REFERENCES leave_types(id) ON DELETE RESTRICT,
    leave_application_id UUID         REFERENCES leave_applications(id) ON DELETE SET NULL,
    entry_type           VARCHAR(30)  NOT NULL CHECK (entry_type IN ('allocation', 'accrual', 'carry_forward', 'usage', 'reversal', 'encashment', 'expiry')),
    days_delta           NUMERIC(6,2) NOT NULL, -- positive for credit, negative for debit
    period_year          INTEGER      NOT NULL,
    effective_date       DATE         NOT NULL,
    expires_at           DATE,
    notes                TEXT,
    created_at           TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    created_by           UUID
);

CREATE INDEX ix_leave_ledger_balance ON leave_ledger(employee_id, leave_type_id, period_year);
