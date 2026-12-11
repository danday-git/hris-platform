package database

import (
	"context"
	"fmt"
	"time"

	"github.com/danday-git/hris-platform/internal/platform/auth"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// SeedDemo populates realistic Peoplexio HRIS demo data when the database is empty.
func SeedDemo(ctx context.Context, db *pgxpool.Pool) error {
	var count int
	if err := db.QueryRow(ctx, `SELECT COUNT(*) FROM tenants`).Scan(&count); err != nil {
		return fmt.Errorf("check tenants: %w", err)
	}
	if count > 0 {
		return nil
	}

	tenantID := uuid.New()
	companyID := uuid.New()
	branchID := uuid.New()
	deptHR := uuid.New()
	deptEng := uuid.New()
	deptProd := uuid.New()
	desigHR := uuid.New()
	desigEng := uuid.New()
	desigPM := uuid.New()
	gradeSenior := uuid.New()
	empTypeFull := uuid.New()
	roleAdmin := uuid.New()
	roleEmp := uuid.New()
	adminUserID := uuid.New()
	empUserID := uuid.New()
	ananyaID := uuid.New()
	budiID := uuid.New()
	sitiID := uuid.New()
	shiftRegID := uuid.New()
	leaveAnnualID := uuid.New()
	leaveSickID := uuid.New()
	openingEngID := uuid.New()
	openingDesignID := uuid.New()

	adminHash, err := auth.HashPassword("admin123")
	if err != nil {
		return err
	}
	empHash, err := auth.HashPassword("employee123")
	if err != nil {
		return err
	}

	now := time.Now()
	baseDay := time.Date(now.Year(), now.Month(), now.Day(), 9, 30, 0, 0, now.Location())

	return WithTx(ctx, db, func(tx pgx.Tx) error {
		stmts := []struct {
			sql  string
			args []any
		}{
			{`INSERT INTO tenants (id, name, slug) VALUES ($1, 'Peoplexio Group', 'peoplexio')`, []any{tenantID}},
			{`INSERT INTO companies (id, tenant_id, code, name, legal_name, currency, default_timezone, country_code) VALUES ($1, $2, 'PX-ID', 'Peoplexio Indonesia', 'PT Peoplexio Teknologi Nusantara', 'IDR', 'Asia/Jakarta', 'ID')`, []any{companyID, tenantID}},
			{`INSERT INTO branches (id, tenant_id, company_id, code, name, city, timezone) VALUES ($1, $2, $3, 'JKT-HQ', 'Jakarta Headquarters', 'Jakarta', 'Asia/Jakarta')`, []any{branchID, tenantID, companyID}},
			{`INSERT INTO departments (id, tenant_id, company_id, code, name) VALUES ($1,$4,$5,'HR','People & Culture'),($2,$4,$5,'ENG','Engineering'),($3,$4,$5,'PRD','Product & Design')`, []any{deptHR, deptEng, deptProd, tenantID, companyID}},
			{`INSERT INTO designations (id, tenant_id, company_id, code, name) VALUES ($1,$4,$5,'SR-HRM','Senior HR Manager'),($2,$4,$5,'SR-SWE','Senior Software Engineer'),($3,$4,$5,'PM','Product Manager')`, []any{desigHR, desigEng, desigPM, tenantID, companyID}},
			{`INSERT INTO employee_grades (id, tenant_id, company_id, code, name, level_rank, min_salary, max_salary) VALUES ($1,$2,$3,'L5','Senior',5,18000000,35000000)`, []any{gradeSenior, tenantID, companyID}},
			{`INSERT INTO employment_types (id, tenant_id, company_id, code, name) VALUES ($1,$2,$3,'PKWTT','Full-Time Permanent')`, []any{empTypeFull, tenantID, companyID}},
			{`INSERT INTO roles (id, tenant_id, code, name, data_scope, is_system) VALUES ($1,$3,'hr_admin','HR Administrator','company',TRUE),($2,$3,'employee','Employee','self',TRUE)`, []any{roleAdmin, roleEmp, tenantID}},
			{`INSERT INTO users (id, tenant_id, email, password_hash, full_name) VALUES ($1,$3,'admin@peoplexio.io',$4,'Ananya Sharma'),($2,$3,'budi@peoplexio.io',$5,'Budi Santoso')`, []any{adminUserID, empUserID, tenantID, adminHash, empHash}},
			{`INSERT INTO user_roles (user_id, role_id, company_id) VALUES ($1,$2,$5),($3,$4,$5)`, []any{adminUserID, roleAdmin, empUserID, roleEmp, companyID}},
			{`INSERT INTO employees (id, tenant_id, company_id, user_id, employee_number, first_name, last_name, work_email, phone, ptkp_status, branch_id, department_id, designation_id, grade_id, employment_type_id, hire_date, status, monthly_base_salary)
			  VALUES
				($1,$4,$5,$6,'PX-0001','Ananya','Sharma','admin@peoplexio.io','+62-812-1000-0001','TK/0',$8,$9,$12,$15,$16,'2023-03-01','active',28500000),
				($2,$4,$5,$7,'PX-0002','Budi','Santoso','budi@peoplexio.io','+62-812-1000-0002','K/1',$8,$10,$13,$15,$16,'2024-01-15','active',24000000),
				($3,$4,$5,NULL,'PX-0003','Siti','Rahma','siti@peoplexio.io','+62-812-1000-0003','K/0',$8,$11,$14,$15,$16,'2025-08-01','onboarding',21000000)`,
				[]any{ananyaID, budiID, sitiID, tenantID, companyID, adminUserID, empUserID, branchID, deptHR, deptEng, deptProd, desigHR, desigEng, desigPM, gradeSenior, empTypeFull}},
			{`INSERT INTO employee_devices (tenant_id, company_id, employee_id, device_name, model_version, serial_number, category, status, assigned_at)
			  VALUES ($1,$2,$3,'MacBook Air','Version M1','C02PX001M1','laptop','assigned','2023-03-05'),($1,$2,$4,'MacBook Pro 14"','Version M3','C02PX002M3','laptop','assigned','2024-01-18')`,
				[]any{tenantID, companyID, ananyaID, budiID}},
			{`INSERT INTO onboarding_tasks (tenant_id, company_id, employee_id, title, category, due_at, is_completed, completed_at, sort_order)
			  VALUES
				($1,$2,$3,'Welcome Kit','setup',$4,TRUE,NOW(),1),
				($1,$2,$3,'Team Meeting','orientation',$5,TRUE,NOW(),2),
				($1,$2,$3,'Project Update','delivery',$6,FALSE,NULL,3),
				($1,$2,$3,'Discuss OKR Goals','performance',$7,FALSE,NULL,4),
				($1,$2,$3,'HR Policy Review','compliance',$8,FALSE,NULL,5)`,
				[]any{tenantID, companyID, ananyaID, now.Add(-48 * time.Hour), now.Add(-24 * time.Hour), now.Add(24 * time.Hour), now.Add(48 * time.Hour), now.Add(72 * time.Hour)}},
			{`INSERT INTO shifts (id, tenant_id, company_id, name, start_time, end_time, late_grace_minutes, work_hours_target) VALUES ($1,$2,$3,'Regular Office (WIB)','09:00','18:00',15,8.00)`, []any{shiftRegID, tenantID, companyID}},
			{`INSERT INTO shift_assignments (tenant_id, company_id, employee_id, shift_id, start_date) VALUES ($1,$2,$3,$5,'2024-01-01'),($1,$2,$4,$5,'2024-01-01')`, []any{tenantID, companyID, ananyaID, budiID, shiftRegID}},
			{`INSERT INTO leave_types (id, tenant_id, company_id, code, name, is_paid, default_annual_days, max_carry_forward_days) VALUES ($1,$3,$4,'ANNUAL','Annual Leave',TRUE,12,3),($2,$3,$4,'SICK','Sick Leave',TRUE,14,0)`, []any{leaveAnnualID, leaveSickID, tenantID, companyID}},
			{`INSERT INTO leave_ledger (tenant_id, company_id, employee_id, leave_type_id, entry_type, days_delta, period_year, effective_date, notes)
			  VALUES
				($1,$2,$3,$5,'allocation',12,EXTRACT(YEAR FROM NOW())::INT,DATE_TRUNC('year',NOW())::DATE,'Annual allocation'),
				($1,$2,$4,$5,'allocation',12,EXTRACT(YEAR FROM NOW())::INT,DATE_TRUNC('year',NOW())::DATE,'Annual allocation'),
				($1,$2,$3,$6,'allocation',14,EXTRACT(YEAR FROM NOW())::INT,DATE_TRUNC('year',NOW())::DATE,'Sick leave allocation')`,
				[]any{tenantID, companyID, ananyaID, budiID, leaveAnnualID, leaveSickID}},
			{`INSERT INTO job_openings (id, tenant_id, company_id, department_id, designation_id, title, headcount, hired_count, status, published_at)
			  VALUES ($1,$3,$4,$5,$7,'Senior Golang Engineer',3,1,'open',NOW()),($2,$3,$4,$6,$8,'Product Designer (Multi-Platform)',2,0,'open',NOW())`,
				[]any{openingEngID, openingDesignID, tenantID, companyID, deptEng, deptProd, desigEng, desigPM}},
			{`INSERT INTO job_applicants (tenant_id, company_id, job_opening_id, full_name, email, stage, rating)
			  VALUES ($1,$2,$3,'Dimas Pratama','dimas@example.com','interview',5),($1,$2,$3,'Rina Kusuma','rina@example.com','offer',5),($1,$2,$4,'Fajar Nugroho','fajar@example.com','screening',4)`,
				[]any{tenantID, companyID, openingEngID, openingDesignID}},
			{`INSERT INTO calendar_events (tenant_id, company_id, title, subtitle, event_type, start_at, end_at, accent_tone)
			  VALUES
				($1,$2,'Weekly Team Sync','Discuss progress on projects','meeting',$3,$4,'lavender'),
				($1,$2,'Onboarding Session','Introduction for new hires','onboarding',$5,$6,'cream'),
				($1,$2,'Senior Go Interview','Technical system design round','interview',$7,$8,'lavender')`,
				[]any{tenantID, companyID, baseDay, baseDay.Add(90 * time.Minute), baseDay.Add(2*time.Hour + 30*time.Minute), baseDay.Add(4 * time.Hour), baseDay.Add(25 * time.Hour), baseDay.Add(26 * time.Hour)}},
		}

		for _, s := range stmts {
			if _, err := tx.Exec(ctx, s.sql, s.args...); err != nil {
				return fmt.Errorf("seed statement failed: %w", err)
			}
		}
		return nil
	})
}
