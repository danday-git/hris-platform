-- Migration 000009: Recruitment (Domain I)

CREATE TABLE job_requisitions (
    id                   UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id            UUID          NOT NULL REFERENCES tenants(id) ON DELETE RESTRICT,
    company_id           UUID          NOT NULL REFERENCES companies(id) ON DELETE RESTRICT,
    department_id        UUID          NOT NULL REFERENCES departments(id) ON DELETE RESTRICT,
    designation_id       UUID          NOT NULL REFERENCES designations(id) ON DELETE RESTRICT,
    job_position_id      UUID          REFERENCES job_positions(id) ON DELETE SET NULL,
    requested_by         UUID          NOT NULL REFERENCES employees(id) ON DELETE RESTRICT,
    requisition_code     VARCHAR(40)   NOT NULL,
    title                VARCHAR(180)  NOT NULL,
    headcount            INT           NOT NULL DEFAULT 1 CHECK (headcount > 0),
    budget_min           NUMERIC(15,2) CHECK (budget_min IS NULL OR budget_min >= 0),
    budget_max           NUMERIC(15,2) CHECK (budget_max IS NULL OR budget_max >= 0),
    target_hire_date     DATE,
    justification        TEXT,
    status               VARCHAR(24)   NOT NULL DEFAULT 'draft'
                         CHECK (status IN ('draft', 'pending_approval', 'approved', 'rejected', 'closed', 'cancelled')),
    workflow_instance_id UUID          REFERENCES workflow_instances(id) ON DELETE SET NULL,
    created_at           TIMESTAMPTZ   NOT NULL DEFAULT NOW(),
    updated_at           TIMESTAMPTZ   NOT NULL DEFAULT NOW(),
    created_by           UUID          REFERENCES users(id) ON DELETE SET NULL,
    deleted_at           TIMESTAMPTZ,
    CHECK (budget_min IS NULL OR budget_max IS NULL OR budget_max >= budget_min)
);
CREATE UNIQUE INDEX uq_job_requisitions_company_code_active ON job_requisitions (company_id, LOWER(requisition_code)) WHERE deleted_at IS NULL;

CREATE TABLE job_openings (
    id                 UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id          UUID         NOT NULL REFERENCES tenants(id) ON DELETE RESTRICT,
    company_id         UUID         NOT NULL REFERENCES companies(id) ON DELETE RESTRICT,
    job_requisition_id UUID         REFERENCES job_requisitions(id) ON DELETE SET NULL,
    department_id      UUID         NOT NULL REFERENCES departments(id) ON DELETE RESTRICT,
    designation_id     UUID         NOT NULL REFERENCES designations(id) ON DELETE RESTRICT,
    branch_id          UUID         REFERENCES branches(id) ON DELETE SET NULL,
    title              VARCHAR(180) NOT NULL,
    description        TEXT,
    headcount          INT          NOT NULL DEFAULT 1 CHECK (headcount > 0),
    hired_count        INT          NOT NULL DEFAULT 0 CHECK (hired_count >= 0),
    status             VARCHAR(24)  NOT NULL DEFAULT 'open' CHECK (status IN ('draft', 'open', 'paused', 'closed', 'filled')),
    published_at       TIMESTAMPTZ,
    closes_at          DATE,
    created_at         TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    updated_at         TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    created_by         UUID         REFERENCES users(id) ON DELETE SET NULL,
    deleted_at         TIMESTAMPTZ
);
CREATE INDEX idx_job_openings_company_status ON job_openings (company_id, status) WHERE deleted_at IS NULL;

CREATE TABLE candidate_profiles (
    id                UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id         UUID         NOT NULL REFERENCES tenants(id) ON DELETE RESTRICT,
    full_name         VARCHAR(150) NOT NULL,
    email             VARCHAR(255) NOT NULL,
    phone             VARCHAR(40),
    current_company   VARCHAR(150),
    current_title     VARCHAR(150),
    years_experience  NUMERIC(4,1) CHECK (years_experience IS NULL OR years_experience >= 0),
    resume_storage_key TEXT,
    linkedin_url      TEXT,
    source            VARCHAR(48),
    created_at        TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    updated_at        TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    deleted_at        TIMESTAMPTZ
);
CREATE UNIQUE INDEX uq_candidate_profiles_tenant_email_active ON candidate_profiles (tenant_id, LOWER(email)) WHERE deleted_at IS NULL;

CREATE TABLE job_applicants (
    id                   UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id            UUID        NOT NULL REFERENCES tenants(id) ON DELETE RESTRICT,
    company_id           UUID        NOT NULL REFERENCES companies(id) ON DELETE RESTRICT,
    job_opening_id       UUID        NOT NULL REFERENCES job_openings(id) ON DELETE RESTRICT,
    candidate_profile_id UUID        NOT NULL REFERENCES candidate_profiles(id) ON DELETE RESTRICT,
    stage                VARCHAR(32) NOT NULL DEFAULT 'applied'
                         CHECK (stage IN ('applied', 'screening', 'interview', 'technical', 'offer', 'hired', 'rejected', 'withdrawn')),
    overall_rating       NUMERIC(3,2) CHECK (overall_rating IS NULL OR overall_rating BETWEEN 0 AND 5),
    applied_at           TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at           TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (job_opening_id, candidate_profile_id)
);
CREATE INDEX idx_job_applicants_opening_stage ON job_applicants (company_id, job_opening_id, stage);

CREATE TABLE interviews (
    id                 UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id          UUID        NOT NULL REFERENCES tenants(id) ON DELETE RESTRICT,
    company_id         UUID        NOT NULL REFERENCES companies(id) ON DELETE RESTRICT,
    job_applicant_id   UUID        NOT NULL REFERENCES job_applicants(id) ON DELETE CASCADE,
    round_number       SMALLINT    NOT NULL DEFAULT 1 CHECK (round_number > 0),
    interview_type     VARCHAR(32) NOT NULL CHECK (interview_type IN ('hr_screen', 'technical', 'panel', 'cultural', 'final')),
    scheduled_start_at TIMESTAMPTZ NOT NULL,
    scheduled_end_at   TIMESTAMPTZ NOT NULL,
    location_or_link   TEXT,
    status             VARCHAR(24) NOT NULL DEFAULT 'scheduled'
                       CHECK (status IN ('scheduled', 'completed', 'cancelled', 'no_show')),
    created_at         TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at         TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    created_by         UUID        REFERENCES users(id) ON DELETE SET NULL,
    CHECK (scheduled_end_at > scheduled_start_at)
);
CREATE INDEX idx_interviews_applicant ON interviews (job_applicant_id, round_number);

CREATE TABLE interview_feedback (
    id                UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id         UUID        NOT NULL REFERENCES tenants(id) ON DELETE RESTRICT,
    interview_id      UUID        NOT NULL REFERENCES interviews(id) ON DELETE CASCADE,
    interviewer_id    UUID        NOT NULL REFERENCES employees(id) ON DELETE RESTRICT,
    score             NUMERIC(3,2) NOT NULL CHECK (score BETWEEN 0 AND 5),
    recommendation    VARCHAR(24) NOT NULL CHECK (recommendation IN ('strong_hire', 'hire', 'neutral', 'no_hire', 'strong_no_hire')),
    strengths         TEXT,
    concerns          TEXT,
    submitted_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (interview_id, interviewer_id)
);

CREATE TABLE job_offers (
    id                    UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id             UUID          NOT NULL REFERENCES tenants(id) ON DELETE RESTRICT,
    company_id            UUID          NOT NULL REFERENCES companies(id) ON DELETE RESTRICT,
    job_applicant_id      UUID          NOT NULL REFERENCES job_applicants(id) ON DELETE RESTRICT,
    offer_number          VARCHAR(48)   NOT NULL,
    offered_designation_id UUID         NOT NULL REFERENCES designations(id) ON DELETE RESTRICT,
    offered_department_id UUID          NOT NULL REFERENCES departments(id) ON DELETE RESTRICT,
    offered_base_salary   NUMERIC(15,2) NOT NULL CHECK (offered_base_salary >= 0),
    currency              CHAR(3)       NOT NULL DEFAULT 'IDR',
    proposed_join_date    DATE          NOT NULL,
    expires_at            TIMESTAMPTZ,
    status                VARCHAR(24)   NOT NULL DEFAULT 'draft'
                          CHECK (status IN ('draft', 'sent', 'accepted', 'declined', 'expired', 'withdrawn')),
    accepted_at           TIMESTAMPTZ,
    converted_employee_id UUID          REFERENCES employees(id) ON DELETE SET NULL,
    created_at            TIMESTAMPTZ   NOT NULL DEFAULT NOW(),
    updated_at            TIMESTAMPTZ   NOT NULL DEFAULT NOW(),
    created_by            UUID          REFERENCES users(id) ON DELETE SET NULL,
    UNIQUE (company_id, offer_number)
);
CREATE INDEX idx_job_offers_applicant ON job_offers (job_applicant_id, status);
