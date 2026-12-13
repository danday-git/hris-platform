package app

import (
	"context"
	"errors"
	"time"

	dbgen "github.com/danday-git/hris-platform/internal/db/gen"
	"github.com/danday-git/hris-platform/internal/infrastructure/database"
	"github.com/danday-git/hris-platform/internal/modules/leave"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

type companyDay struct {
	Tenant, Company uuid.UUID
	Today           time.Time
}

func maintenance(ctx context.Context, pg *database.Postgres, lv *leave.Service) error {
	rows, err := pg.Pool.Query(ctx, `SELECT tenant_id,id,(now() AT TIME ZONE default_timezone)::date FROM companies WHERE is_active AND deleted_at IS NULL`)
	if err != nil {
		return err
	}
	companies, err := pgx.CollectRows(rows, pgx.RowToStructByPos[companyDay])
	if err != nil {
		return err
	}
	var failures error
	for _, c := range companies {
		err = pg.Tx.WithinTransaction(database.WithCompany(ctx, c.Tenant, c.Company), func(ctx context.Context, _ *dbgen.Queries) error {
			tx, _ := database.TxFromContext(ctx)
			if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, c.Company.String()); err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, reminders, c.Tenant, c.Company, c.Today); err != nil {
				return err
			}
			return lv.AccrueMonthly(ctx, c.Tenant, c.Company, c.Today)
		})
		failures = errors.Join(failures, err)
	}
	return failures
}

// Escalation alerts the assigned approver and workflow administrators, never auto-approves.
const reminders = `WITH due AS (
 SELECT a.id,a.assigned_approver_id FROM workflow_approvals a
 JOIN workflow_steps s ON s.id=a.workflow_step_id AND s.tenant_id=a.tenant_id
 JOIN workflow_instances i ON i.id=a.workflow_instance_id AND i.tenant_id=a.tenant_id
 WHERE a.tenant_id=$1 AND i.company_id=$2 AND i.status='pending' AND a.decision='pending'
 AND a.created_at+s.sla_hours*interval '1 hour'<=now()
), targets AS (
 SELECT id,assigned_approver_id AS uid,'approval_overdue' AS kind,'Approval overdue' AS title FROM due
 UNION
 SELECT d.id,ur.user_id,'approval_overdue','Approval overdue' FROM due d CROSS JOIN user_roles ur
 JOIN roles r ON r.id=ur.role_id AND r.tenant_id=$1 AND r.deleted_at IS NULL AND r.data_scope IN ('company','tenant')
 JOIN role_permissions rp ON rp.role_id=r.id JOIN permissions p ON p.id=rp.permission_id
 WHERE ur.tenant_id=$1 AND (ur.company_id IS NULL OR ur.company_id=$2) AND p.code='workflow:write'
 UNION
 SELECT d.id,e.user_id,'document_expiry','Document expiring' FROM employee_documents d
 JOIN employees e ON e.id=d.employee_id AND e.company_id=$2 AND e.tenant_id=$1 AND e.deleted_at IS NULL
 JOIN document_categories c ON c.company_id=$2 AND c.tenant_id=$1 AND lower(c.code)=d.document_type
 WHERE d.tenant_id=$1 AND d.company_id=$2 AND d.deleted_at IS NULL AND c.access_policy='employee_self'
 AND d.expires_at BETWEEN $3::date AND $3::date+c.reminder_days_before
)
INSERT INTO notifications(tenant_id,company_id,user_id,channel,title,body,entity_type,entity_id,status)
SELECT $1,$2,t.uid,'in_app',t.title,t.title,t.kind,t.id,'unread' FROM targets t
JOIN users u ON u.id=t.uid AND u.tenant_id=$1 AND u.is_active AND u.deleted_at IS NULL
WHERE NOT EXISTS (SELECT 1 FROM notification_preferences np WHERE np.tenant_id=$1 AND np.user_id=t.uid
 AND np.event_code=upper(t.kind) AND np.channel='in_app' AND NOT np.is_enabled)
ON CONFLICT DO NOTHING`
