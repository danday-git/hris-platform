-- Migration 000013: Training & Development + Document Categories & Version History (Phase 10)

CREATE TABLE document_categories (
    id                 UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id          UUID         NOT NULL REFERENCES tenants(id) ON DELETE RESTRICT,
    company_id         UUID         NOT NULL REFERENCES companies(id) ON DELETE RESTRICT,
    code               VARCHAR(32)  NOT NULL,
    name               VARCHAR(120) NOT NULL,
    access_policy      VARCHAR(24)  NOT NULL DEFAULT 'hr_only'
                       CHECK (access_policy IN ('employee_self', 'manager_and_hr', 'hr_only')),
    reminder_days_before INT        NOT NULL DEFAULT 30 CHECK (reminder_days_before >= 0),
    created_at         TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    updated_at         TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    UNIQUE (company_id, code)
);

CREATE TABLE employee_document_versions (
    id                   UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id            UUID         NOT NULL REFERENCES tenants(id) ON DELETE RESTRICT,
    employee_document_id UUID         NOT NULL REFERENCES employee_documents(id) ON DELETE CASCADE,
    version_number       INT          NOT NULL CHECK (version_number > 0),
    storage_key          TEXT         NOT NULL,
    mime_type            VARCHAR(100),
    file_size_bytes      BIGINT       CHECK (file_size_bytes IS NULL OR file_size_bytes >= 0),
    change_note          TEXT,
    uploaded_by          UUID         REFERENCES users(id) ON DELETE SET NULL,
    created_at           TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    UNIQUE (employee_document_id, version_number)
);
CREATE INDEX idx_emp_doc_versions_doc ON employee_document_versions (employee_document_id, version_number DESC);

CREATE TABLE training_programs (
    id            UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id     UUID          NOT NULL REFERENCES tenants(id) ON DELETE RESTRICT,
    company_id    UUID          NOT NULL REFERENCES companies(id) ON DELETE RESTRICT,
    code          VARCHAR(32)   NOT NULL,
    title         VARCHAR(180)  NOT NULL,
    category      VARCHAR(64)   NOT NULL DEFAULT 'technical',
    provider      VARCHAR(150),
    duration_hours NUMERIC(6,2) NOT NULL DEFAULT 0 CHECK (duration_hours >= 0),
    is_mandatory  BOOLEAN       NOT NULL DEFAULT FALSE,
    is_active     BOOLEAN       NOT NULL DEFAULT TRUE,
    created_at    TIMESTAMPTZ   NOT NULL DEFAULT NOW(),
    updated_at    TIMESTAMPTZ   NOT NULL DEFAULT NOW(),
    UNIQUE (company_id, code)
);

CREATE TABLE training_sessions (
    id                  UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id           UUID         NOT NULL REFERENCES tenants(id) ON DELETE RESTRICT,
    company_id          UUID         NOT NULL REFERENCES companies(id) ON DELETE RESTRICT,
    training_program_id UUID         NOT NULL REFERENCES training_programs(id) ON DELETE RESTRICT,
    session_code        VARCHAR(40)  NOT NULL,
    instructor          VARCHAR(150),
    location            VARCHAR(200),
    start_at            TIMESTAMPTZ  NOT NULL,
    end_at              TIMESTAMPTZ  NOT NULL,
    capacity            INT          NOT NULL DEFAULT 30 CHECK (capacity > 0),
    status              VARCHAR(24)  NOT NULL DEFAULT 'scheduled'
                        CHECK (status IN ('scheduled', 'in_progress', 'completed', 'cancelled')),
    created_at          TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    updated_at          TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    UNIQUE (company_id, session_code),
    CHECK (end_at > start_at)
);
CREATE INDEX idx_training_sessions_program ON training_sessions (training_program_id, start_at DESC);

CREATE TABLE training_enrollments (
    id                  UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id           UUID         NOT NULL REFERENCES tenants(id) ON DELETE RESTRICT,
    company_id          UUID         NOT NULL REFERENCES companies(id) ON DELETE RESTRICT,
    training_session_id UUID         NOT NULL REFERENCES training_sessions(id) ON DELETE CASCADE,
    employee_id         UUID         NOT NULL REFERENCES employees(id) ON DELETE RESTRICT,
    status              VARCHAR(24)  NOT NULL DEFAULT 'enrolled'
                        CHECK (status IN ('enrolled', 'attended', 'completed', 'dropped', 'no_show')),
    score               NUMERIC(5,2) CHECK (score IS NULL OR score BETWEEN 0 AND 100),
    completed_at        TIMESTAMPTZ,
    created_at          TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    updated_at          TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    UNIQUE (training_session_id, employee_id)
);
CREATE INDEX idx_training_enrollments_emp ON training_enrollments (employee_id, status);

CREATE TABLE employee_certifications (
    id                 UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id          UUID         NOT NULL REFERENCES tenants(id) ON DELETE RESTRICT,
    company_id         UUID         NOT NULL REFERENCES companies(id) ON DELETE RESTRICT,
    employee_id        UUID         NOT NULL REFERENCES employees(id) ON DELETE CASCADE,
    training_program_id UUID        REFERENCES training_programs(id) ON DELETE SET NULL,
    name               VARCHAR(180) NOT NULL,
    issuing_authority  VARCHAR(150) NOT NULL,
    credential_number  VARCHAR(100),
    issued_at          DATE         NOT NULL,
    expires_at         DATE,
    storage_key        TEXT,
    created_at         TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    updated_at         TIMESTAMPTZ  NOT NULL DEFAULT NOW()
);
CREATE INDEX idx_emp_certs_expiry ON employee_certifications (company_id, expires_at) WHERE expires_at IS NOT NULL;
