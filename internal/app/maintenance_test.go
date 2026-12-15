package app

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"testing"
	"time"

	"github.com/danday-git/hris-platform/internal/config"
	dbgen "github.com/danday-git/hris-platform/internal/db/gen"
	"github.com/danday-git/hris-platform/internal/infrastructure/database"
	"github.com/danday-git/hris-platform/internal/infrastructure/email"
	"github.com/danday-git/hris-platform/internal/infrastructure/jobs"
	"github.com/danday-git/hris-platform/internal/modules/advancedhr"
	"github.com/danday-git/hris-platform/internal/modules/attendance"
	"github.com/danday-git/hris-platform/internal/modules/iam/security"
	"github.com/danday-git/hris-platform/internal/modules/leave"
	"github.com/danday-git/hris-platform/internal/modules/notification"
	"github.com/danday-git/hris-platform/internal/modules/workflow"
	"github.com/google/uuid"
	"github.com/rs/zerolog"
)

type deliveryStub struct {
	jobs.Queue
	jobs.Worker
	handler jobs.HandlerFunc
	payload []byte
	sends   int
	offline bool
}

func (d *deliveryStub) Register(_ string, h jobs.HandlerFunc) { d.handler = h }
func (d *deliveryStub) Enqueue(_ context.Context, _ string, p any, _ ...jobs.EnqueueOptions) (string, error) {
	if d.offline {
		return "", errors.New("offline")
	}
	var err error
	d.payload, err = json.Marshal(p)
	return "test", err
}
func (d *deliveryStub) Send(context.Context, email.Message) error {
	d.sends++
	if d.sends == 1 {
		return errors.New("retry")
	}
	return nil
}

func TestHRMaintenance(t *testing.T) {
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("requires TEST_DATABASE_URL")
	}
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	mg, err := database.NewMigrator(url, "../../migrations")
	check(err)
	check(mg.Up())
	check(mg.Close())
	ctx := context.Background()
	pg, err := database.NewPostgres(ctx, config.DatabaseConfig{URL: url, MaxConns: 4, ConnectTimeout: 5 * time.Second, MaxConnLifetime: time.Hour, MaxConnIdleTime: time.Minute, HealthCheckPeriod: time.Minute})
	check(err)
	defer pg.Close()
	tid, cid, uid, mgr, emp, lt, policy := uuid.New(), uuid.New(), uuid.New(), uuid.New(), uuid.New(), uuid.New(), uuid.New()
	ctx = database.WithCompany(ctx, tid, cid)
	exec := func(sql string, args ...any) { t.Helper(); _, err := pg.Pool.Exec(ctx, sql, args...); check(err) }
	exec(`INSERT INTO tenants(id,slug,name) VALUES($1,$2,'Maintenance')`, tid, "m-"+tid.String())
	exec(`INSERT INTO companies(id,tenant_id,code,name) VALUES($1,$2,'OPS','Ops')`, cid, tid)
	exec(`INSERT INTO users(id,tenant_id,email,password_hash,full_name) VALUES ($1,$2,'staff@example.org','disabled','Staff'), ($3,$2,'manager@example.org','disabled','Manager')`, uid, tid, mgr)
	exec(`INSERT INTO employees(id,tenant_id,company_id,user_id,employee_number,first_name,last_name,work_email,hire_date,status) VALUES ($1,$2,$3,$4,'ESS','Demo','Employee','staff@example.org',current_date-365,'active')`, emp, tid, cid, uid)
	exec(`INSERT INTO leave_types(id,tenant_id,company_id,code,name) VALUES($1,$2,$3,'ANN','Annual')`, lt, tid, cid)
	exec(`INSERT INTO leave_policies(id,tenant_id,company_id,code,name) VALUES($1,$2,$3,'M','Monthly')`, policy, tid, cid)
	exec(`INSERT INTO leave_policy_rules(tenant_id,leave_policy_id,leave_type_id,annual_allocation,accrual_frequency) VALUES($1,$2,$3,12,'monthly')`, tid, policy, lt)
	exec(`INSERT INTO leave_allocations(tenant_id,company_id,employee_id,leave_type_id,leave_policy_id,period_start,period_end,allocated_days,auto_accrue_monthly,created_by) VALUES ($1,$2,$3,$4,$5,current_date-31,current_date+31,0,true,$6)`, tid, cid, emp, lt, policy, mgr)
	exec(`INSERT INTO employee_documents(tenant_id,company_id,employee_id,document_type,title,storage_key,expires_at) VALUES ($1,$2,$3,'contract','Contract','test',current_date+3)`, tid, cid, emp)
	exec(`INSERT INTO document_categories(tenant_id,company_id,code,name,access_policy) VALUES ($1,$2,'CONTRACT','Contract','employee_self')`, tid, cid)
	audit := security.NewAuditLogger(pg.Queries, zerolog.Nop())
	lv := leave.NewService(pg, audit)
	wf := workflow.NewService(pg, audit, notification.NewService(pg, nil, nil))
	lv.Workflow = wf
	wf.OnDecision = lv.WorkflowDecision
	sla := int32(1)
	def, err := wf.CreateWorkflow(ctx, tid, cid, mgr, workflow.CreateWorkflowInput{EntityType: "leave_application", Code: "LV", Name: "Leave", Steps: []workflow.StepInput{{StepOrder: 1, Name: "Manager", ApproverType: "specific_user", ApproverUserID: &mgr, SLAHours: &sla}}})
	check(err)
	_, err = wf.PublishWorkflow(ctx, tid, cid, def.Workflow.ID, mgr)
	check(err)
	check(maintenance(ctx, pg, lv))
	day := "2026-08-03"
	_, err = lv.AllocateLeave(ctx, tid, cid, mgr, leave.CreateAllocationInput{EmployeeID: emp, LeaveTypeID: lt, AllocatedDays: 3, PeriodStart: day, PeriodEnd: "2026-08-10"}, "", "")
	check(err)
	request, err := lv.CreateApplication(ctx, tid, cid, uid, leave.CreateApplicationInput{EmployeeID: emp, LeaveTypeID: lt, StartDate: day, EndDate: day, Reason: "Trip"}, "", "")
	check(err)
	if !request.WorkflowInstanceID.Valid {
		t.Fatal("missing workflow")
	}
	if _, err = lv.ApproveApplication(ctx, tid, cid, request.ID, mgr, "", ""); err == nil {
		t.Fatal("direct approval accepted")
	}
	exec(`UPDATE workflow_approvals SET created_at=now()-interval '2 hours' WHERE tenant_id=$1`, tid)
	check(maintenance(ctx, pg, lv))
	check(maintenance(ctx, pg, lv))
	inbox, err := wf.ListInbox(ctx, tid, cid, mgr)
	check(err)
	if len(inbox) != 1 || inbox[0].RequestReason != "Trip" || inbox[0].RequestStart != day {
		t.Fatalf("inbox: %d", len(inbox))
	}
	scoped := dbgen.ListApprovalInboxParams{TenantID: tid, CompanyID: cid, AssignedApproverID: mgr, ApprovalID: uuid.NullUUID{UUID: inbox[0].ID, Valid: true}, VisibleIds: []uuid.UUID{uuid.New()}}
	items, err := pg.Queries.ListApprovalInbox(ctx, scoped)
	check(err)
	if len(items) != 0 {
		t.Fatal("out-of-scope assignment")
	}
	scoped.VisibleIds = []uuid.UUID{emp}
	items, err = pg.Queries.ListApprovalInbox(ctx, scoped)
	check(err)
	if len(items) != 1 {
		t.Fatal("missing team assignment")
	}
	_, err = wf.DecideApproval(ctx, tid, cid, inbox[0].ID, mgr, "approved", "", nil)
	check(err)
	_, err = lv.CreateApplication(ctx, tid, cid, uid, leave.CreateApplicationInput{EmployeeID: emp, LeaveTypeID: lt, StartDate: "2026-08-04", EndDate: "2026-08-04", Reason: "Trip"}, "", "")
	check(err)
	decide := func(decision string) {
		t.Helper()
		items, err := wf.ListInbox(ctx, tid, cid, mgr)
		check(err)
		if len(items) != 1 {
			t.Fatal("expected one assignment")
		}
		if _, err = wf.DecideApproval(ctx, tid, cid, items[0].ID, uid, decision, "", nil); !errors.Is(err, workflow.ErrUnauthorized) {
			t.Fatal("requester must not approve")
		}
		_, err = wf.DecideApproval(ctx, tid, cid, items[0].ID, mgr, decision, "", nil)
		check(err)
	}
	decide("rejected")
	att := attendance.NewService(pg, nil, audit)
	att.Workflow = wf
	wf.OnDecision = att.WorkflowDecision
	def, err = wf.CreateWorkflow(ctx, tid, cid, mgr, workflow.CreateWorkflowInput{EntityType: "attendance_correction", Code: "AT", Name: "Attendance", Steps: []workflow.StepInput{{StepOrder: 1, Name: "Manager", ApproverType: "specific_user", ApproverUserID: &mgr}}})
	check(err)
	_, err = wf.PublishWorkflow(ctx, tid, cid, def.Workflow.ID, mgr)
	check(err)
	punch := time.Date(2026, 8, 5, 2, 0, 0, 0, time.UTC)
	cor, err := att.SubmitCorrection(ctx, tid, cid, uid, attendance.CreateCorrectionInput{EmployeeID: emp, WorkDate: "2026-08-05", RequestedCheckInAt: &punch, Reason: "Missing punch"}, "", "")
	check(err)
	if !cor.WorkflowInstanceID.Valid {
		t.Fatal("missing attendance workflow")
	}
	inbox, err = wf.ListInbox(ctx, tid, cid, mgr)
	check(err)
	if len(inbox) != 1 || inbox[0].ShiftTimezone != "Asia/Jakarta" || inbox[0].CheckInLocal != "2026-08-05 09:00" || inbox[0].CheckOutLocal != "" {
		t.Fatal("manager should review the requested time in the employee's shift zone")
	}
	decide("approved")
	exp := advancedhr.NewService(pg, audit)
	exp.Workflow = wf
	wf.OnDecision = exp.WorkflowDecision
	for _, bad := range []workflow.CreateWorkflowInput{
		{EntityType: "payroll_run", Code: "PAY", Name: "Payroll", Steps: []workflow.StepInput{{StepOrder: 1, Name: "Manager", ApproverType: "direct_manager"}}},
		{EntityType: "expense_claim", Code: "HEAD", Name: "Expenses", Steps: []workflow.StepInput{{StepOrder: 1, Name: "Head", ApproverType: "department_head"}}},
	} {
		if _, err = wf.CreateWorkflow(ctx, tid, cid, mgr, bad); !errors.Is(err, workflow.ErrInvalidInput) {
			t.Fatalf("unsupported routing: %v", err)
		}
	}
	def, err = wf.CreateWorkflow(ctx, tid, cid, mgr, workflow.CreateWorkflowInput{EntityType: "expense_claim", Code: "EX", Name: "Expenses", Steps: []workflow.StepInput{{StepOrder: 1, Name: "Manager", ApproverType: "specific_user", ApproverUserID: &mgr}}})
	check(err)
	_, err = wf.PublishWorkflow(ctx, tid, cid, def.Workflow.ID, mgr)
	check(err)
	for _, decision := range []string{"approved", "rejected"} {
		id := uuid.New()
		exec(`INSERT INTO expense_claims(id,tenant_id,company_id,employee_id,claim_number,title,total_claimed_amount) VALUES($1,$2,$3,$4,$5,'Taxi',50000)`, id, tid, cid, emp, decision)
		claim, err := exp.TransitionExpenseClaim(ctx, tid, cid, id, uid, "submitted", nil)
		check(err)
		if !claim.WorkflowInstanceID.Valid {
			t.Fatal("missing expense workflow")
		}
		if _, err = exp.TransitionExpenseClaim(ctx, tid, cid, id, mgr, "approved", nil); !errors.Is(err, advancedhr.ErrInvalidTransition) {
			t.Fatalf("direct approval: %v", err)
		}
		decide(decision)
		var status string
		check(pg.Pool.QueryRow(ctx, `SELECT status FROM expense_claims WHERE id=$1`, id).Scan(&status))
		if status != decision {
			t.Fatalf("claim: %s", status)
		}
	}
	stub := &deliveryStub{offline: true}
	notify := notification.NewService(pg, stub, nil)
	notify.Register(stub, stub)
	input := notification.DispatchInput{TenantID: tid, CompanyID: &cid, UserID: uid, EventCode: "TEST", Channels: []string{"email"}, Title: "Reminder", Body: "Check inbox"}
	res := notify.Dispatch(ctx, input)
	check(res[0].Err)
	if res[0].Notification.Status != "queued" || notify.FlushQueued(ctx) == nil {
		t.Fatal("queue failure not surfaced")
	}
	stub.offline = false
	check(notify.FlushQueued(ctx))
	if stub.handler(ctx, stub.payload) == nil {
		t.Fatal("expected transient error")
	}
	check(stub.handler(ctx, stub.payload))
	check(stub.handler(ctx, stub.payload))
	if stub.sends != 2 {
		t.Fatal("duplicate delivery")
	}
	_, err = notify.SetPreference(ctx, tid, uid, "TEST", "email", false)
	check(err)
	if !notify.Dispatch(ctx, input)[0].Skipped {
		t.Fatal("opt-out ignored")
	}
	for _, sql := range []string{
		`SELECT count(*) FROM leave_applications WHERE tenant_id=$1 AND status='rejected'`,
		`SELECT count(*) FROM attendance_corrections WHERE tenant_id=$1 AND status='approved'`,
		`SELECT count(*) FROM attendance_records WHERE tenant_id=$1 AND source='correction'`,
		`SELECT count(*) FROM notifications WHERE tenant_id=$1 AND channel='email' AND status='sent'`,
		`SELECT count(*) FROM leave_ledger_entries WHERE tenant_id=$1 AND entry_type='accrual'`,
		`SELECT count(*) FROM notifications WHERE tenant_id=$1 AND entity_type='document_expiry'`,
		`SELECT count(*) FROM notifications WHERE tenant_id=$1 AND entity_type='approval_overdue'`,
		`SELECT count(*) FROM leave_applications WHERE tenant_id=$1 AND status='approved'`,
		`SELECT count(*) FROM leave_ledger_entries WHERE tenant_id=$1 AND entry_type='usage'`,
	} {
		var count int
		check(pg.Pool.QueryRow(ctx, sql, tid).Scan(&count))
		if count != 1 {
			t.Fatalf("got %d for %s", count, sql)
		}
	}
}
