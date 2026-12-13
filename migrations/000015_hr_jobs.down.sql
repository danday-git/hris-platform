DROP INDEX IF EXISTS idx_pending_notifications;
DROP INDEX uq_hr_reminder;
ALTER TABLE leave_allocations DROP COLUMN auto_accrue_monthly;
UPDATE notifications SET status='failed' WHERE status='queued';
ALTER TABLE notifications DROP CONSTRAINT notifications_status_check;
ALTER TABLE notifications ADD CONSTRAINT notifications_status_check CHECK (status IN ('unread','read','sent','failed'));
