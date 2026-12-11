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
