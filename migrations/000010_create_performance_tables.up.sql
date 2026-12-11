-- Migration 000010: Performance Management (Domain J)

CREATE TABLE performance_cycles (
    id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id   UUID         NOT NULL REFERENCES tenants(id) ON DELETE RESTRICT,
    company_id  UUID         NOT NULL REFERENCES companies(id) ON DELETE RESTRICT,
    code        VARCHAR(32)  NOT NULL,
    name        VARCHAR(150) NOT NULL,
    start_date  DATE         NOT NULL,
    end_date    DATE         NOT NULL,
    status      VARCHAR(24)  NOT NULL DEFAULT 'draft' CHECK (status IN ('draft', 'active', 'review', 'closed')),
    created_at  TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    updated_at  TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    created_by  UUID         REFERENCES users(id) ON DELETE SET NULL,
    UNIQUE (company_id, code),
    CHECK (end_date >= start_date)
);

CREATE TABLE performance_ratings (
    id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id   UUID         NOT NULL REFERENCES tenants(id) ON DELETE RESTRICT,
    company_id  UUID         NOT NULL REFERENCES companies(id) ON DELETE RESTRICT,
    code        VARCHAR(32)  NOT NULL,
    label       VARCHAR(100) NOT NULL,
    min_score   NUMERIC(4,2) NOT NULL,
    max_score   NUMERIC(4,2) NOT NULL,
    created_at  TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    UNIQUE (company_id, code),
    CHECK (max_score >= min_score)
);

CREATE TABLE performance_goals (
    id                   UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id            UUID         NOT NULL REFERENCES tenants(id) ON DELETE RESTRICT,
    company_id           UUID         NOT NULL REFERENCES companies(id) ON DELETE RESTRICT,
    performance_cycle_id UUID         NOT NULL REFERENCES performance_cycles(id) ON DELETE RESTRICT,
    employee_id          UUID         NOT NULL REFERENCES employees(id) ON DELETE RESTRICT,
    title                VARCHAR(200) NOT NULL,
    description          TEXT,
    weight_percent       NUMERIC(5,2) NOT NULL CHECK (weight_percent > 0 AND weight_percent <= 100),
    target_value         VARCHAR(100),
    achieved_value       VARCHAR(100),
    progress_percent     NUMERIC(5,2) NOT NULL DEFAULT 0 CHECK (progress_percent BETWEEN 0 AND 100),
    status               VARCHAR(24)  NOT NULL DEFAULT 'active' CHECK (status IN ('draft', 'active', 'completed', 'cancelled')),
    created_at           TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    updated_at           TIMESTAMPTZ  NOT NULL DEFAULT NOW()
);
CREATE INDEX idx_perf_goals_cycle_emp ON performance_goals (performance_cycle_id, employee_id);

CREATE TABLE performance_reviews (
    id                    UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id             UUID         NOT NULL REFERENCES tenants(id) ON DELETE RESTRICT,
    company_id            UUID         NOT NULL REFERENCES companies(id) ON DELETE RESTRICT,
    performance_cycle_id  UUID         NOT NULL REFERENCES performance_cycles(id) ON DELETE RESTRICT,
    employee_id           UUID         NOT NULL REFERENCES employees(id) ON DELETE RESTRICT,
    reviewer_employee_id  UUID         NOT NULL REFERENCES employees(id) ON DELETE RESTRICT,
    final_score           NUMERIC(4,2) CHECK (final_score IS NULL OR final_score BETWEEN 0 AND 5),
    performance_rating_id UUID         REFERENCES performance_ratings(id) ON DELETE RESTRICT,
    summary               TEXT,
    status                VARCHAR(24)  NOT NULL DEFAULT 'draft'
                          CHECK (status IN ('draft', 'self_review', 'manager_review', 'calibrated', 'completed')),
    completed_at          TIMESTAMPTZ,
    created_at            TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    updated_at            TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    UNIQUE (performance_cycle_id, employee_id)
);
CREATE INDEX idx_perf_reviews_company_cycle ON performance_reviews (company_id, performance_cycle_id, status);

CREATE TABLE performance_review_details (
    id                    UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id             UUID         NOT NULL REFERENCES tenants(id) ON DELETE RESTRICT,
    performance_review_id UUID         NOT NULL REFERENCES performance_reviews(id) ON DELETE CASCADE,
    performance_goal_id   UUID         REFERENCES performance_goals(id) ON DELETE SET NULL,
    criterion_name        VARCHAR(150) NOT NULL,
    weight_percent        NUMERIC(5,2) NOT NULL CHECK (weight_percent > 0 AND weight_percent <= 100),
    self_score            NUMERIC(4,2) CHECK (self_score IS NULL OR self_score BETWEEN 0 AND 5),
    manager_score         NUMERIC(4,2) CHECK (manager_score IS NULL OR manager_score BETWEEN 0 AND 5),
    comments              TEXT,
    created_at            TIMESTAMPTZ  NOT NULL DEFAULT NOW()
);
CREATE INDEX idx_perf_review_details_review ON performance_review_details (performance_review_id);

CREATE TABLE performance_feedback (
    id                    UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id             UUID        NOT NULL REFERENCES tenants(id) ON DELETE RESTRICT,
    performance_review_id UUID        NOT NULL REFERENCES performance_reviews(id) ON DELETE CASCADE,
    author_employee_id    UUID        NOT NULL REFERENCES employees(id) ON DELETE RESTRICT,
    feedback_type         VARCHAR(24) NOT NULL CHECK (feedback_type IN ('self', 'manager', 'peer', 'subordinate')),
    content               TEXT        NOT NULL,
    is_anonymous          BOOLEAN     NOT NULL DEFAULT FALSE,
    created_at            TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX idx_perf_feedback_review ON performance_feedback (performance_review_id);
