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
