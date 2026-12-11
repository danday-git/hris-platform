-- Migration 000011: Expense Management (Domain K)

CREATE TABLE expense_categories (
    id                UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id         UUID          NOT NULL REFERENCES tenants(id) ON DELETE RESTRICT,
    company_id        UUID          NOT NULL REFERENCES companies(id) ON DELETE RESTRICT,
    code              VARCHAR(32)   NOT NULL,
    name              VARCHAR(120)  NOT NULL,
    max_amount_limit  NUMERIC(15,2) CHECK (max_amount_limit IS NULL OR max_amount_limit > 0),
    requires_receipt  BOOLEAN       NOT NULL DEFAULT TRUE,
    is_active         BOOLEAN       NOT NULL DEFAULT TRUE,
    created_at        TIMESTAMPTZ   NOT NULL DEFAULT NOW(),
    updated_at        TIMESTAMPTZ   NOT NULL DEFAULT NOW(),
    deleted_at        TIMESTAMPTZ
);
CREATE UNIQUE INDEX uq_expense_categories_company_code_active ON expense_categories (company_id, LOWER(code)) WHERE deleted_at IS NULL;

CREATE TABLE expense_claims (
    id                   UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id            UUID          NOT NULL REFERENCES tenants(id) ON DELETE RESTRICT,
    company_id           UUID          NOT NULL REFERENCES companies(id) ON DELETE RESTRICT,
    employee_id          UUID          NOT NULL REFERENCES employees(id) ON DELETE RESTRICT,
    claim_number         VARCHAR(48)   NOT NULL,
    title                VARCHAR(180)  NOT NULL,
    currency             CHAR(3)       NOT NULL DEFAULT 'IDR',
    total_claimed_amount NUMERIC(15,2) NOT NULL DEFAULT 0 CHECK (total_claimed_amount >= 0),
    total_approved_amount NUMERIC(15,2) NOT NULL DEFAULT 0 CHECK (total_approved_amount >= 0),
    status               VARCHAR(24)   NOT NULL DEFAULT 'draft'
                         CHECK (status IN ('draft', 'submitted', 'approved', 'rejected', 'reimbursed', 'cancelled')),
    workflow_instance_id UUID          REFERENCES workflow_instances(id) ON DELETE SET NULL,
    submitted_at         TIMESTAMPTZ,
    approved_at          TIMESTAMPTZ,
    created_at           TIMESTAMPTZ   NOT NULL DEFAULT NOW(),
    updated_at           TIMESTAMPTZ   NOT NULL DEFAULT NOW(),
    created_by           UUID          REFERENCES users(id) ON DELETE SET NULL,
    UNIQUE (company_id, claim_number)
);
CREATE INDEX idx_expense_claims_company_status ON expense_claims (company_id, status, created_at DESC);
CREATE INDEX idx_expense_claims_emp ON expense_claims (employee_id, created_at DESC);

CREATE TABLE expense_claim_items (
    id                  UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id           UUID          NOT NULL REFERENCES tenants(id) ON DELETE RESTRICT,
    expense_claim_id    UUID          NOT NULL REFERENCES expense_claims(id) ON DELETE CASCADE,
    expense_category_id UUID          NOT NULL REFERENCES expense_categories(id) ON DELETE RESTRICT,
    expense_date        DATE          NOT NULL,
    merchant_name       VARCHAR(150),
    description         TEXT          NOT NULL,
    claimed_amount      NUMERIC(15,2) NOT NULL CHECK (claimed_amount > 0),
    approved_amount     NUMERIC(15,2) CHECK (approved_amount IS NULL OR approved_amount >= 0),
    created_at          TIMESTAMPTZ   NOT NULL DEFAULT NOW()
);
CREATE INDEX idx_expense_claim_items_claim ON expense_claim_items (expense_claim_id);

CREATE TABLE expense_attachments (
    id                    UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id             UUID         NOT NULL REFERENCES tenants(id) ON DELETE RESTRICT,
    expense_claim_id      UUID         NOT NULL REFERENCES expense_claims(id) ON DELETE CASCADE,
    expense_claim_item_id UUID         REFERENCES expense_claim_items(id) ON DELETE SET NULL,
    file_name             VARCHAR(255) NOT NULL,
    storage_key           TEXT         NOT NULL,
    mime_type             VARCHAR(100),
    file_size_bytes       BIGINT       CHECK (file_size_bytes IS NULL OR file_size_bytes >= 0),
    uploaded_by           UUID         REFERENCES users(id) ON DELETE SET NULL,
    created_at            TIMESTAMPTZ  NOT NULL DEFAULT NOW()
);
CREATE INDEX idx_expense_attachments_claim ON expense_attachments (expense_claim_id);

CREATE TABLE expense_reimbursements (
    id                   UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id            UUID          NOT NULL REFERENCES tenants(id) ON DELETE RESTRICT,
    company_id           UUID          NOT NULL REFERENCES companies(id) ON DELETE RESTRICT,
    expense_claim_id     UUID          NOT NULL REFERENCES expense_claims(id) ON DELETE RESTRICT,
    payroll_run_id       UUID          REFERENCES payroll_runs(id) ON DELETE SET NULL,
    payment_method       VARCHAR(32)   NOT NULL CHECK (payment_method IN ('bank_transfer', 'payroll', 'cash')),
    paid_amount          NUMERIC(15,2) NOT NULL CHECK (paid_amount > 0),
    payment_reference    VARCHAR(100),
    paid_at              TIMESTAMPTZ   NOT NULL DEFAULT NOW(),
    paid_by              UUID          REFERENCES users(id) ON DELETE SET NULL,
    created_at           TIMESTAMPTZ   NOT NULL DEFAULT NOW(),
    UNIQUE (expense_claim_id)
);
