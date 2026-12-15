-- Phase 8: Reusable Workflow Engine & Notification Service SQLC Queries

-- Workflows & Immutable Versions
-- name: ListWorkflowsByCompany :many
SELECT * FROM workflows
WHERE tenant_id = $1 AND company_id = $2 AND deleted_at IS NULL
ORDER BY created_at DESC;

-- name: GetWorkflowByID :one
SELECT * FROM workflows
WHERE id = $1 AND tenant_id = $2 AND company_id = $3 AND deleted_at IS NULL;

-- name: CreateWorkflow :one
INSERT INTO workflows (tenant_id, company_id, code, name, entity_type, is_active, created_by, updated_by)
VALUES ($1, $2, UPPER($3), $4, $5, $6, $7, $7)
RETURNING *;

-- name: NextWorkflowVersionNumber :one
SELECT (COALESCE(MAX(version_number), 0) + 1)::int
FROM workflow_versions
WHERE tenant_id = $1 AND workflow_id = $2;

-- name: CreateWorkflowVersion :one
INSERT INTO workflow_versions (tenant_id, workflow_id, version_number, is_published, created_by)
VALUES ($1, $2, $3, FALSE, $4)
RETURNING *;

-- name: UnpublishWorkflowVersions :exec
UPDATE workflow_versions
SET is_published = FALSE
WHERE tenant_id = $1 AND workflow_id = $2 AND is_published = TRUE;

-- name: PublishWorkflowVersion :one
UPDATE workflow_versions
SET is_published = TRUE, published_at = NOW()
WHERE id = $1 AND tenant_id = $2
RETURNING *;

-- name: GetLatestPublishedWorkflowVersion :one
SELECT wv.*
FROM workflow_versions wv
JOIN workflows w ON w.id = wv.workflow_id
WHERE w.tenant_id = $1
  AND w.company_id = $2
  AND w.entity_type = $3
  AND w.is_active = TRUE
  AND w.deleted_at IS NULL
  AND wv.is_published = TRUE
ORDER BY wv.version_number DESC
LIMIT 1;

-- name: GetLatestWorkflowVersion :one
SELECT * FROM workflow_versions
WHERE tenant_id = $1 AND workflow_id = $2
ORDER BY version_number DESC
LIMIT 1;

-- Workflow Steps & Conditions
-- name: CreateWorkflowStep :one
INSERT INTO workflow_steps (
    tenant_id, workflow_version_id, step_order, name, approver_type,
    approver_role_id, approver_user_id, approval_mode, sla_hours
) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
RETURNING *;

-- name: ListWorkflowStepsByVersion :many
SELECT * FROM workflow_steps
WHERE tenant_id = $1 AND workflow_version_id = $2
ORDER BY step_order ASC;

-- name: CreateWorkflowCondition :one
INSERT INTO workflow_conditions (tenant_id, workflow_version_id, workflow_step_id, field_name, operator, comparison_value)
VALUES ($1, $2, $3, $4, $5, $6)
RETURNING *;

-- name: ListWorkflowConditionsByVersion :many
SELECT * FROM workflow_conditions
WHERE tenant_id = $1 AND workflow_version_id = $2
ORDER BY created_at ASC;

-- Delegations
-- name: CreateWorkflowDelegation :one
INSERT INTO workflow_delegations (
    tenant_id, company_id, delegator_user_id, delegate_user_id,
    entity_type, effective_from, effective_to, is_active, reason, created_by
) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)
RETURNING *;

-- name: FindActiveDelegation :one
SELECT * FROM workflow_delegations
WHERE tenant_id = $1
  AND company_id = $2
  AND delegator_user_id = $3
  AND is_active = TRUE
  AND effective_from <= $4
  AND effective_to >= $4
  AND (entity_type IS NULL OR entity_type = $5)
ORDER BY effective_from DESC
LIMIT 1;

-- Dynamic Approver Resolution Helpers
-- name: FindDirectManagerUserID :one
SELECT u.id
FROM employees req_emp
JOIN reporting_relationships rr ON rr.employee_id = req_emp.id
  AND rr.tenant_id = req_emp.tenant_id AND rr.company_id = req_emp.company_id
  AND rr.relationship_type = 'direct'
  AND rr.effective_from <= CURRENT_DATE
  AND (rr.effective_to IS NULL OR rr.effective_to >= CURRENT_DATE)
JOIN employees mgr ON mgr.id = rr.manager_id AND mgr.tenant_id = rr.tenant_id
  AND mgr.company_id = rr.company_id AND mgr.deleted_at IS NULL
JOIN users u ON u.id = mgr.user_id AND u.tenant_id = mgr.tenant_id AND u.is_active AND u.deleted_at IS NULL
WHERE req_emp.tenant_id = $1
  AND req_emp.company_id = $2
  AND req_emp.deleted_at IS NULL AND req_emp.user_id = sqlc.arg(requester_id)::uuid
ORDER BY rr.effective_from DESC
LIMIT 1;

-- name: ListActiveRoleUserIDs :many
SELECT DISTINCT ur.user_id
FROM user_roles ur
JOIN users u ON u.id = ur.user_id
WHERE ur.tenant_id = $1
  AND ur.role_id = $2
  AND (ur.company_id IS NULL OR ur.company_id = $3)
  AND u.is_active = TRUE
  AND u.deleted_at IS NULL
ORDER BY ur.user_id ASC;

-- Workflow Instances, Approvals & Histories
-- name: CreateWorkflowInstance :one
INSERT INTO workflow_instances (tenant_id, company_id, workflow_version_id, entity_type, entity_id, requester_user_id, current_step_order, status)
VALUES ($1, $2, $3, $4, $5, $6, $7, 'pending')
RETURNING *;

-- name: GetWorkflowInstanceForUpdate :one
SELECT * FROM workflow_instances
WHERE id = $1 AND tenant_id = $2 AND company_id = $3
FOR UPDATE;

-- name: UpdateWorkflowInstanceState :one
UPDATE workflow_instances
SET current_step_order = $4,
    status = sqlc.arg('status')::varchar(24),
    completed_at = CASE WHEN sqlc.arg('status')::varchar(24) IN ('approved', 'rejected', 'cancelled') THEN NOW() ELSE completed_at END,
    updated_at = NOW()
WHERE id = $1 AND tenant_id = $2 AND company_id = $3
RETURNING *;

-- name: CreateWorkflowApproval :one
INSERT INTO workflow_approvals (
    tenant_id, workflow_instance_id, workflow_step_id, step_order,
    assigned_approver_id, delegation_id, decision
) VALUES ($1, $2, $3, $4, $5, $6, 'pending')
RETURNING *;

-- name: GetWorkflowApprovalForUpdate :one
SELECT * FROM workflow_approvals
WHERE id = $1 AND tenant_id = $2
FOR UPDATE;

-- name: ListDelegates :many
SELECT DISTINCT u.id,u.full_name
FROM users u JOIN user_roles ur ON ur.tenant_id=u.tenant_id AND ur.user_id=u.id
JOIN roles r ON r.id=ur.role_id AND r.tenant_id=u.tenant_id AND r.deleted_at IS NULL
JOIN role_permissions rp ON rp.role_id=r.id
JOIN permissions p ON p.id=rp.permission_id AND p.code='approval:act'
WHERE u.tenant_id=$1 AND (ur.company_id IS NULL OR ur.company_id=sqlc.arg(company_id)::uuid)
  AND u.is_active AND u.deleted_at IS NULL AND u.id<>sqlc.arg(actor_id)::uuid
ORDER BY u.full_name,u.id;

-- name: ListApprovalInbox :many
SELECT wa.*, wi.company_id, wi.entity_type, wi.entity_id, wi.requester_user_id, wi.status AS instance_status, ws.name AS step_name, ws.approval_mode,
  u.full_name AS requester_name,
  COALESCE(l.reason,c.reason,x.title,'')::text AS request_reason,
  COALESCE(l.start_date::text,c.work_date::text,x.created_at::date::text,'')::text AS request_start,
  COALESCE(l.end_date::text,'')::text AS request_end,
  COALESCE(x.total_claimed_amount::text,'')::text AS claim_amount,
  c.requested_check_in_at, c.requested_check_out_at,
  coalesce(c.shift_timezone,'UTC')::text AS shift_timezone,
  coalesce(to_char(c.requested_check_in_at AT TIME ZONE coalesce(c.shift_timezone,'UTC'),'YYYY-MM-DD HH24:MI'),'')::text AS check_in_local,
  coalesce(to_char(c.requested_check_out_at AT TIME ZONE coalesce(c.shift_timezone,'UTC'),'YYYY-MM-DD HH24:MI'),'')::text AS check_out_local
FROM workflow_approvals wa
JOIN workflow_instances wi ON wi.id = wa.workflow_instance_id
JOIN workflow_steps ws ON ws.id = wa.workflow_step_id
JOIN users u ON u.id=wi.requester_user_id AND u.tenant_id=wi.tenant_id
LEFT JOIN leave_applications l ON wi.entity_type='leave_application' AND l.id=wi.entity_id AND l.workflow_instance_id=wi.id AND l.tenant_id=wi.tenant_id AND l.company_id=wi.company_id
LEFT JOIN attendance_corrections c ON wi.entity_type='attendance_correction' AND c.id=wi.entity_id AND c.workflow_instance_id=wi.id AND c.tenant_id=wi.tenant_id AND c.company_id=wi.company_id
LEFT JOIN expense_claims x ON wi.entity_type='expense_claim' AND x.id=wi.entity_id AND x.workflow_instance_id=wi.id AND x.tenant_id=wi.tenant_id AND x.company_id=wi.company_id
WHERE wa.tenant_id = $1
  AND wi.company_id = $2
  AND wa.assigned_approver_id = $3
  AND (sqlc.narg('approval_id')::uuid IS NULL OR wa.id=sqlc.narg('approval_id'))
  AND (sqlc.narg('visible_ids')::uuid[] IS NULL OR
    COALESCE(l.employee_id,c.employee_id,x.employee_id) = ANY(sqlc.narg('visible_ids')::uuid[]))
  AND wa.decision = 'pending'
  AND wi.status = 'pending'
ORDER BY wa.created_at ASC;

-- name: ListStepApprovals :many
SELECT * FROM workflow_approvals
WHERE tenant_id = $1 AND workflow_instance_id = $2 AND step_order = $3
ORDER BY created_at ASC;

-- name: DecideWorkflowApproval :one
UPDATE workflow_approvals
SET decision = $3,
    acted_by_user_id = $4,
    comment = $5,
    acted_at = NOW()
WHERE id = $1 AND tenant_id = $2 AND decision = 'pending'
RETURNING *;

-- name: SkipRemainingStepApprovals :exec
UPDATE workflow_approvals
SET decision = 'skipped', acted_at = NOW()
WHERE tenant_id = $1 AND workflow_instance_id = $2 AND step_order = $3 AND decision = 'pending' AND id <> $4;

-- name: ReassignWorkflowApproval :one
UPDATE workflow_approvals
SET assigned_approver_id = $3, delegation_id = $4
WHERE id = $1 AND tenant_id = $2 AND decision = 'pending'
RETURNING *;

-- name: InsertWorkflowHistory :one
INSERT INTO workflow_histories (
    tenant_id, workflow_instance_id, actor_user_id, delegation_id,
    action, from_status, to_status, comment
) VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
RETURNING *;

-- name: ListWorkflowHistories :many
SELECT * FROM workflow_histories
WHERE tenant_id = $1 AND workflow_instance_id = $2
ORDER BY created_at ASC;

-- Notification Templates, Preferences & Notifications
-- name: UpsertNotificationTemplate :one
INSERT INTO notification_templates (tenant_id, code, channel, subject, body_template, is_active)
VALUES ($1, UPPER($2), $3, $4, $5, TRUE)
ON CONFLICT (tenant_id, code, channel) DO UPDATE SET
    subject = EXCLUDED.subject,
    body_template = EXCLUDED.body_template,
    is_active = TRUE,
    updated_at = NOW()
RETURNING *;

-- name: GetNotificationTemplate :one
SELECT * FROM notification_templates
WHERE tenant_id = $1 AND code = UPPER($2) AND channel = $3 AND is_active = TRUE;

-- name: UpsertNotificationPreference :one
INSERT INTO notification_preferences (tenant_id, user_id, event_code, channel, is_enabled)
VALUES ($1, $2, UPPER($3), $4, $5)
ON CONFLICT (user_id, event_code, channel) DO UPDATE SET
    is_enabled = EXCLUDED.is_enabled,
    updated_at = NOW()
RETURNING *;

-- name: GetNotificationPreference :one
SELECT * FROM notification_preferences
WHERE tenant_id = $1 AND user_id = $2 AND event_code = UPPER($3) AND channel = $4;

-- name: InsertNotification :one
INSERT INTO notifications (tenant_id, company_id, user_id, channel, title, body, entity_type, entity_id, status)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
RETURNING *;

-- name: UpdateNotificationStatus :one
UPDATE notifications
SET status = $3
WHERE id = $1 AND tenant_id = $2
RETURNING *;

-- name: ListUserNotifications :many
SELECT * FROM notifications
WHERE tenant_id = $1 AND user_id = $2 AND channel='in_app'
  AND (company_id IS NULL OR company_id=sqlc.narg('company_id')::uuid)
ORDER BY created_at DESC, id
LIMIT $3 OFFSET $4;

-- name: MarkNotificationRead :one
UPDATE notifications
SET status = 'read', read_at = NOW()
WHERE id = $1 AND tenant_id = $2 AND user_id = $3 AND channel='in_app'
  AND (company_id IS NULL OR company_id=sqlc.narg('company_id')::uuid)
RETURNING *;

-- name: GetUserEmailByID :one
SELECT email, full_name FROM users
WHERE id = $1 AND tenant_id = $2 AND deleted_at IS NULL;
