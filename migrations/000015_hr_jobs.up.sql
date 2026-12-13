CREATE INDEX idx_pending_notifications ON notifications(created_at) WHERE status='queued';
ALTER TABLE notifications DROP CONSTRAINT notifications_status_check;
ALTER TABLE notifications ADD CONSTRAINT notifications_status_check CHECK (status IN ('unread','read','sent','failed','queued'));
ALTER TABLE leave_allocations ADD COLUMN auto_accrue_monthly boolean NOT NULL DEFAULT false
  CHECK (NOT auto_accrue_monthly OR (allocated_days=0 AND leave_policy_id IS NOT NULL AND created_by IS NOT NULL));
CREATE UNIQUE INDEX uq_hr_reminder ON notifications(tenant_id,company_id,user_id,entity_type,entity_id)
  WHERE entity_type IN ('approval_overdue','document_expiry') AND channel='in_app';
