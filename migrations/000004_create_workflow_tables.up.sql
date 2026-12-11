-- Migration 000004: Workflow & Approval Engine (Domain G)
-- Ordered before Shift/Attendance/Leave/Payroll/Expense so transactional records can reference workflow_instances(id).

CREATE TABLE workflows (
    id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id   UUID         NOT NULL REFERENCES tenants(id) ON DELETE RESTRICT,
    company_id  UUID         NOT NULL REFERENCES companies(id) ON DELETE RESTRICT,
    code        VARCHAR(64)  NOT NULL,
    name        VARCHAR(150) NOT NULL,
    entity_type VARCHAR(48)  NOT NULL
                CHECK (entity_type IN ('leave_application', 'attendance_correction', 'shift_swap', 'expense_claim', 'payroll_run', 'employee_transfer', 'job_requisition')),
    is_active   BOOLEAN      NOT NULL DEFAULT TRUE,
    created_at  TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    updated_at  TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    created_by  UUID         REFERENCES users(id) ON DELETE SET NULL,
    updated_by  UUID         REFERENCES users(id) ON DELETE SET NULL,
    deleted_at  TIMESTAMPTZ
);
CREATE UNIQUE INDEX uq_workflows_company_code_active ON workflows (company_id, LOWER(code)) WHERE deleted_at IS NULL;

-- Immutable versioned snapshots allow workflows to evolve without altering historical approvals.
CREATE TABLE workflow_versions (
    id             UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id      UUID        NOT NULL REFERENCES tenants(id) ON DELETE RESTRICT,
    workflow_id    UUID        NOT NULL REFERENCES workflows(id) ON DELETE RESTRICT,
    version_number INT         NOT NULL CHECK (version_number > 0),
    is_published   BOOLEAN     NOT NULL DEFAULT FALSE,
    published_at   TIMESTAMPTZ,
    created_at     TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    created_by     UUID        REFERENCES users(id) ON DELETE SET NULL,
    UNIQUE (workflow_id, version_number)
);

CREATE TABLE workflow_steps (
    id                  UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id           UUID         NOT NULL REFERENCES tenants(id) ON DELETE RESTRICT,
    workflow_version_id UUID         NOT NULL REFERENCES workflow_versions(id) ON DELETE CASCADE,
    step_order          SMALLINT     NOT NULL CHECK (step_order > 0),
    name                VARCHAR(120) NOT NULL,
    approver_type       VARCHAR(32)  NOT NULL
                        CHECK (approver_type IN ('direct_manager', 'department_head', 'role', 'specific_user')),
    approver_role_id    UUID         REFERENCES roles(id) ON DELETE RESTRICT,
    approver_user_id    UUID         REFERENCES users(id) ON DELETE RESTRICT,
    approval_mode       VARCHAR(16)  NOT NULL DEFAULT 'any' CHECK (approval_mode IN ('any', 'all')),
    sla_hours           INT          CHECK (sla_hours IS NULL OR sla_hours > 0),
    created_at          TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    UNIQUE (workflow_version_id, step_order)
);

CREATE TABLE workflow_conditions (
    id                  UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id           UUID        NOT NULL REFERENCES tenants(id) ON DELETE RESTRICT,
    workflow_version_id UUID        NOT NULL REFERENCES workflow_versions(id) ON DELETE CASCADE,
    workflow_step_id    UUID        REFERENCES workflow_steps(id) ON DELETE CASCADE,
    field_name          VARCHAR(80) NOT NULL,
    operator            VARCHAR(16) NOT NULL CHECK (operator IN ('eq', 'neq', 'gt', 'gte', 'lt', 'lte', 'in')),
    comparison_value    TEXT        NOT NULL,
    created_at          TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX idx_workflow_conditions_version ON workflow_conditions (workflow_version_id);

CREATE TABLE workflow_delegations (
    id                UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id         UUID        NOT NULL REFERENCES tenants(id) ON DELETE RESTRICT,
    company_id        UUID        NOT NULL REFERENCES companies(id) ON DELETE RESTRICT,
    delegator_user_id UUID        NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
    delegate_user_id  UUID        NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
    entity_type       VARCHAR(48),
    effective_from    TIMESTAMPTZ NOT NULL,
    effective_to      TIMESTAMPTZ NOT NULL,
    is_active         BOOLEAN     NOT NULL DEFAULT TRUE,
    reason            TEXT,
    created_at        TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    created_by        UUID        REFERENCES users(id) ON DELETE SET NULL,
    CHECK (delegator_user_id <> delegate_user_id),
    CHECK (effective_to > effective_from)
);
CREATE INDEX idx_workflow_delegations_lookup ON workflow_delegations (company_id, delegator_user_id, is_active, effective_from, effective_to);

CREATE TABLE workflow_instances (
    id                  UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id           UUID        NOT NULL REFERENCES tenants(id) ON DELETE RESTRICT,
    company_id          UUID        NOT NULL REFERENCES companies(id) ON DELETE RESTRICT,
    workflow_version_id UUID        NOT NULL REFERENCES workflow_versions(id) ON DELETE RESTRICT,
    entity_type         VARCHAR(48) NOT NULL,
    entity_id           UUID        NOT NULL,
    requester_user_id   UUID        NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
    current_step_order  SMALLINT    NOT NULL DEFAULT 1,
    status              VARCHAR(24) NOT NULL DEFAULT 'pending'
                        CHECK (status IN ('pending', 'approved', 'rejected', 'cancelled')),
    completed_at        TIMESTAMPTZ,
    created_at          TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at          TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (entity_type, entity_id)
);
CREATE INDEX idx_workflow_instances_company_status ON workflow_instances (company_id, status, created_at DESC);

CREATE TABLE workflow_approvals (
    id                   UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id            UUID        NOT NULL REFERENCES tenants(id) ON DELETE RESTRICT,
    workflow_instance_id UUID        NOT NULL REFERENCES workflow_instances(id) ON DELETE RESTRICT,
    workflow_step_id     UUID        NOT NULL REFERENCES workflow_steps(id) ON DELETE RESTRICT,
    step_order           SMALLINT    NOT NULL,
    assigned_approver_id UUID        NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
    acted_by_user_id     UUID        REFERENCES users(id) ON DELETE RESTRICT,
    delegation_id        UUID        REFERENCES workflow_delegations(id) ON DELETE RESTRICT,
    decision             VARCHAR(24) NOT NULL DEFAULT 'pending'
                         CHECK (decision IN ('pending', 'approved', 'rejected', 'skipped')),
    comment              TEXT,
    acted_at             TIMESTAMPTZ,
    created_at           TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX idx_workflow_approvals_inbox ON workflow_approvals (assigned_approver_id, decision) WHERE decision = 'pending';
CREATE INDEX idx_workflow_approvals_instance ON workflow_approvals (workflow_instance_id, step_order);

-- Immutable append-only audit trail for workflow state transitions.
CREATE TABLE workflow_histories (
    id                   UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id            UUID        NOT NULL REFERENCES tenants(id) ON DELETE RESTRICT,
    workflow_instance_id UUID        NOT NULL REFERENCES workflow_instances(id) ON DELETE RESTRICT,
    actor_user_id        UUID        REFERENCES users(id) ON DELETE RESTRICT,
    delegation_id        UUID        REFERENCES workflow_delegations(id) ON DELETE RESTRICT,
    action               VARCHAR(32) NOT NULL
                         CHECK (action IN ('submitted', 'approved', 'rejected', 'delegated', 'cancelled', 'escalated')),
    from_status          VARCHAR(24),
    to_status            VARCHAR(24) NOT NULL,
    comment              TEXT,
    created_at           TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX idx_workflow_histories_instance ON workflow_histories (workflow_instance_id, created_at ASC);
