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
