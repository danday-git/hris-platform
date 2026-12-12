package employee

import (
	"bytes"
	"context"
	"encoding/csv"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/danday-git/hris-platform/internal/modules/iam"
	"github.com/danday-git/hris-platform/internal/modules/iam/security"
	"github.com/google/uuid"
	"github.com/xuri/excelize/v2"
)

type BulkImportRowError struct {
	Row     int    `json:"row"`
	Message string `json:"message"`
}

type BulkImportResult struct {
	TotalRows    int                  `json:"total_rows"`
	ImportedRows int                  `json:"imported_rows"`
	FailedRows   int                  `json:"failed_rows"`
	Errors       []BulkImportRowError `json:"errors"`
}

// BulkImportCSV validates and imports employee records from CSV into a single authorized company.
// Expected columns: employee_number,first_name,last_name,work_email,hire_date,ptkp_status,initial_status
func (s *Service) BulkImportCSV(ctx context.Context, tenantID, companyID, actorID uuid.UUID, r io.Reader, ip, ua string) (BulkImportResult, error) {
	cr := csv.NewReader(r)
	cr.TrimLeadingSpace = true
	records, err := cr.ReadAll()
	if err != nil {
		return BulkImportResult{}, fmt.Errorf("%w: invalid CSV format: %v", ErrInvalidInput, err)
	}
	if len(records) < 2 {
		return BulkImportResult{}, fmt.Errorf("%w: CSV must contain header and at least one data row", ErrInvalidInput)
	}

	headerIdx := make(map[string]int, len(records[0]))
	for i, h := range records[0] {
		headerIdx[strings.ToLower(strings.TrimSpace(h))] = i
	}
	for _, req := range []string{"employee_number", "first_name", "work_email", "hire_date"} {
		if _, ok := headerIdx[req]; !ok {
			return BulkImportResult{}, fmt.Errorf("%w: missing required CSV column %q", ErrInvalidInput, req)
		}
	}

	res := BulkImportResult{TotalRows: len(records) - 1, Errors: []BulkImportRowError{}}
	cell := func(row []string, col string) string {
		idx, ok := headerIdx[col]
		if !ok || idx >= len(row) {
			return ""
		}
		return strings.TrimSpace(row[idx])
	}

	for i, row := range records[1:] {
		rowNum := i + 2
		empNo := cell(row, "employee_number")
		firstName := cell(row, "first_name")
		workEmail := cell(row, "work_email")
		hireDate := cell(row, "hire_date")
		if empNo == "" || firstName == "" || !strings.Contains(workEmail, "@") {
			res.FailedRows++
			res.Errors = append(res.Errors, BulkImportRowError{Row: rowNum, Message: "employee_number, first_name, and valid work_email are required"})
			continue
		}
		if _, err := time.Parse("2006-01-02", hireDate); err != nil {
			res.FailedRows++
			res.Errors = append(res.Errors, BulkImportRowError{Row: rowNum, Message: "hire_date must be YYYY-MM-DD"})
			continue
		}

		_, err := s.CreateEmployee(ctx, tenantID, companyID, actorID, CreateEmployeeInput{
			EmployeeNumber: empNo,
			FirstName:      firstName,
			LastName:       cell(row, "last_name"),
			WorkEmail:      workEmail,
			HireDate:       hireDate,
			PTKPStatus:     cell(row, "ptkp_status"),
			InitialStatus:  cell(row, "initial_status"),
		}, ip, ua)
		if err != nil {
			res.FailedRows++
			res.Errors = append(res.Errors, BulkImportRowError{Row: rowNum, Message: err.Error()})
			continue
		}
		res.ImportedRows++
	}

	s.audit.Record(ctx, nil, security.AuditEvent{
		TenantID: tenantID, CompanyID: &companyID, ActorUserID: &actorID,
		Action: "employee.bulk_import", EntityType: "employee",
		ChangedFields: map[string]any{"total": res.TotalRows, "imported": res.ImportedRows, "failed": res.FailedRows},
		IPAddress:     ip, UserAgent: ua,
	})
	return res, nil
}

// ExportCSV writes company employees to CSV, masking PII unless the caller has employees:pii:read.
func (s *Service) ExportCSV(ctx context.Context, p *iam.Principal, companyID uuid.UUID) ([]byte, error) {
	items, _, err := s.ListEmployees(ctx, p, companyID, ListFilter{Limit: 200, Offset: 0})
	if err != nil {
		return nil, err
	}
	var buf bytes.Buffer
	w := csv.NewWriter(&buf)
	_ = w.Write([]string{"employee_number", "first_name", "last_name", "work_email", "status", "hire_date", "ptkp_status", "national_id_nik", "tax_id_npwp"})
	for _, e := range items {
		_ = w.Write([]string{e.EmployeeNumber, e.FirstName, e.LastName, e.WorkEmail, e.Status, e.HireDate, e.PTKPStatus, deref(e.NationalIDNIK), deref(e.TaxIDNPWP)})
	}
	w.Flush()
	return buf.Bytes(), w.Error()
}

// ExportExcel generates an .xlsx workbook of company employees respecting PII authorization.
func (s *Service) ExportExcel(ctx context.Context, p *iam.Principal, companyID uuid.UUID) ([]byte, error) {
	items, _, err := s.ListEmployees(ctx, p, companyID, ListFilter{Limit: 200, Offset: 0})
	if err != nil {
		return nil, err
	}
	f := excelize.NewFile()
	defer func() { _ = f.Close() }()
	sheet := "Employees"
	_ = f.SetSheetName("Sheet1", sheet)

	headers := []string{"Employee Number", "First Name", "Last Name", "Work Email", "Status", "Hire Date", "PTKP Status", "National ID (NIK)", "Tax ID (NPWP)"}
	for idx, h := range headers {
		cell, _ := excelize.CoordinatesToCellName(idx+1, 1)
		_ = f.SetCellValue(sheet, cell, h)
	}
	for rIdx, e := range items {
		row := rIdx + 2
		vals := []any{e.EmployeeNumber, e.FirstName, e.LastName, e.WorkEmail, e.Status, e.HireDate, e.PTKPStatus, deref(e.NationalIDNIK), deref(e.TaxIDNPWP)}
		for cIdx, v := range vals {
			cell, _ := excelize.CoordinatesToCellName(cIdx+1, row)
			_ = f.SetCellValue(sheet, cell, v)
		}
	}
	var buf bytes.Buffer
	if err := f.Write(&buf); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func deref(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}
