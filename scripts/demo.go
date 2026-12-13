// Run once against the local rukuno-demo workspace. Never used by the API or release script.
package main

import (
	"context"
	"fmt"
	"os"
	"time"

	"github.com/danday-git/hris-platform/internal/config"
	dbgen "github.com/danday-git/hris-platform/internal/db/gen"
	"github.com/danday-git/hris-platform/internal/infrastructure/database"
	"github.com/danday-git/hris-platform/internal/modules/employee"
	"github.com/danday-git/hris-platform/internal/modules/iam/security"
	"github.com/danday-git/hris-platform/internal/modules/leave"
	"github.com/google/uuid"
	"github.com/rs/zerolog"
)

func main() {
	ctx := context.Background()
	if os.Getenv("APP_ENV") != "development" {
		panic("development only")
	}
	pg, err := database.NewPostgres(ctx, config.DatabaseConfig{URL: "postgres://localhost/rukuno_demo?sslmode=disable", MaxConns: 4, HealthCheckPeriod: time.Minute, MaxConnLifetime: time.Hour, MaxConnIdleTime: time.Minute, ConnectTimeout: 5 * time.Second})
	if err != nil {
		panic(err)
	}
	defer pg.Close()
	var tid, cid, dept, annual, admin uuid.UUID
	err = pg.Pool.QueryRow(ctx, `SELECT t.id,c.id,d.id,l.id,u.id FROM tenants t JOIN companies c ON c.tenant_id=t.id
 JOIN departments d ON d.company_id=c.id JOIN leave_types l ON l.company_id=c.id JOIN users u ON u.tenant_id=t.id
 WHERE t.slug='rukuno-demo' AND c.code='RTN' AND d.code='ENG' AND l.code='ANNUAL' AND u.email='admin@rukuno.id'`).Scan(&tid, &cid, &dept, &annual, &admin)
	if err != nil {
		panic(err)
	}
	ctx = database.WithCompany(ctx, tid, cid)
	err = pg.Tx.WithinTransaction(ctx, func(ctx context.Context, q *dbgen.Queries) error {
		tx, _ := database.TxFromContext(ctx)
		audit := security.NewAuditLogger(q, zerolog.Nop())
		hr := employee.NewService(pg, nil, audit, nil)
		lv := leave.NewService(pg, audit)
		for _, a := range []struct {
			code, name, scope, env string
			permissions            []string
		}{
			{"demo_employee", "Danday", "self", "DEMO_EMPLOYEE_PASSWORD", []string{"employees:read", "attendance:read", "attendance:write", "leave:read", "leave:write", "payroll:read", "expense:read", "expense:write", "shifts:read"}},
			{"demo_manager", "Manager", "department", "DEMO_MANAGER_PASSWORD", []string{"leave:read", "leave:approve", "approval:act", "attendance:read"}},
		} {
			pw := os.Getenv(a.env)
			if len(pw) < 16 {
				return fmt.Errorf("set %s to at least 16 characters", a.env)
			}
			hash, err := security.HashPassword(pw, security.DefaultArgon2Params())
			if err != nil {
				return err
			}
			var uid, rid uuid.UUID
			email := a.code + "@example.org"
			if err = tx.QueryRow(ctx, `INSERT INTO users(tenant_id,email,password_hash,full_name) VALUES($1,$2,$3,$4) RETURNING id`, tid, email, hash, a.name).Scan(&uid); err != nil {
				return err
			}
			if err = tx.QueryRow(ctx, `INSERT INTO roles(tenant_id,code,name,data_scope) VALUES($1,$2,$3,$4) RETURNING id`, tid, a.code, a.name, a.scope).Scan(&rid); err != nil {
				return err
			}
			tag, err := tx.Exec(ctx, `INSERT INTO role_permissions(role_id,permission_id) SELECT $1,id FROM permissions WHERE code=ANY($2::text[])`, rid, a.permissions)
			if err != nil {
				return err
			}
			if tag.RowsAffected() != int64(len(a.permissions)) {
				return fmt.Errorf("missing permissions for %s", a.code)
			}
			if _, err = tx.Exec(ctx, `INSERT INTO user_roles(tenant_id,user_id,role_id,company_id) VALUES($1,$2,$3,$4)`, tid, uid, rid, cid); err != nil {
				return err
			}
			year := time.Now().Year()
			emp, err := hr.CreateEmployee(ctx, tid, cid, admin, employee.CreateEmployeeInput{EmployeeNumber: a.code, FirstName: a.name, LastName: "Demo", WorkEmail: email, UserID: &uid, DepartmentID: &dept, HireDate: fmt.Sprintf("%d-01-01", year), InitialStatus: "active"}, "", "demo")
			if err != nil {
				return err
			}
			if _, err = lv.AllocateLeave(ctx, tid, cid, admin, leave.CreateAllocationInput{EmployeeID: emp.ID, LeaveTypeID: annual, PeriodStart: fmt.Sprintf("%d-01-01", year), PeriodEnd: fmt.Sprintf("%d-12-31", year), AllocatedDays: 12}, "", "demo"); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		panic(err)
	}
}
