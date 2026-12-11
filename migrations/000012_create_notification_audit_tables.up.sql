-- Migration 000012: Notification & Audit (Domain L)

CREATE TABLE notification_templates (
    id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id   UUID         NOT NULL REFERENCES tenants(id) ON DELETE RESTRICT,
    code        VARCHAR(64)  NOT NULL,
    channel     VARCHAR(24)  NOT NULL CHECK (channel IN ('in_app', 'email', 'push', 'whatsapp')),
    subject     VARCHAR(200),
    body_template TEXT       NOT NULL,
    is_active   BOOLEAN      NOT NULL DEFAULT TRUE,
    created_at  TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    updated_at  TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    UNIQUE (tenant_id, code, channel)
);

CREATE TABLE notifications (
    id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id   UUID         NOT NULL REFERENCES tenants(id) ON DELETE RESTRICT,
    company_id  UUID         REFERENCES companies(id) ON DELETE SET NULL,
    user_id     UUID         NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    channel     VARCHAR(24)  NOT NULL DEFAULT 'in_app' CHECK (channel IN ('in_app', 'email', 'push', 'whatsapp')),
    title       VARCHAR(200) NOT NULL,
    body        TEXT         NOT NULL,
    entity_type VARCHAR(48),
    entity_id   UUID,
    status      VARCHAR(24)  NOT NULL DEFAULT 'unread' CHECK (status IN ('unread', 'read', 'sent', 'failed')),
    read_at     TIMESTAMPTZ,
    created_at  TIMESTAMPTZ  NOT NULL DEFAULT NOW()
);
CREATE INDEX idx_notifications_user_unread ON notifications (user_id, created_at DESC) WHERE read_at IS NULL;

CREATE TABLE notification_preferences (
    id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id   UUID        NOT NULL REFERENCES tenants(id) ON DELETE RESTRICT,
    user_id     UUID        NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    event_code  VARCHAR(64) NOT NULL,
    channel     VARCHAR(24) NOT NULL CHECK (channel IN ('in_app', 'email', 'push', 'whatsapp')),
    is_enabled  BOOLEAN     NOT NULL DEFAULT TRUE,
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (user_id, event_code, channel)
);

-- Immutable append-only audit log (no deleted_at; stores redacted field diffs, never raw passwords/tokens/NIK).
CREATE TABLE audit_logs (
    id            UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id     UUID        NOT NULL REFERENCES tenants(id) ON DELETE RESTRICT,
    company_id    UUID        REFERENCES companies(id) ON DELETE RESTRICT,
    actor_user_id UUID        REFERENCES users(id) ON DELETE SET NULL,
    action        VARCHAR(64) NOT NULL,
    entity_type   VARCHAR(64) NOT NULL,
    entity_id     UUID,
    changed_fields JSONB      NOT NULL DEFAULT '{}'::jsonb,
    request_id    VARCHAR(64),
    ip_address    INET,
    user_agent    TEXT,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX idx_audit_logs_company_time ON audit_logs (company_id, created_at DESC);
CREATE INDEX idx_audit_logs_entity ON audit_logs (entity_type, entity_id, created_at DESC);
CREATE INDEX idx_audit_logs_actor ON audit_logs (actor_user_id, created_at DESC);

CREATE TABLE system_settings (
    id            UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id     UUID        NOT NULL REFERENCES tenants(id) ON DELETE RESTRICT,
    company_id    UUID        REFERENCES companies(id) ON DELETE CASCADE,
    setting_key   VARCHAR(100) NOT NULL,
    setting_value JSONB       NOT NULL,
    description   TEXT,
    updated_by    UUID        REFERENCES users(id) ON DELETE SET NULL,
    updated_at    TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE UNIQUE INDEX uq_system_settings_scope ON system_settings (tenant_id, COALESCE(company_id, '00000000-0000-0000-0000-000000000000'::uuid), LOWER(setting_key));
