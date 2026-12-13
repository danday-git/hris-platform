package main

import (
	"bytes"
	"encoding/csv"
	"encoding/json"
	"flag"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/go-playground/validator/v10"
	"github.com/google/uuid"
	"github.com/xuri/excelize/v2"
)

type ValidationError struct {
	Row     int    `json:"row"`
	Field   string `json:"field"`
	Message string `json:"message"`
}

type ImportReport struct {
	Entity       string            `json:"entity"`
	SourceFile   string            `json:"source_file"`
	DryRun       bool              `json:"dry_run"`
	TotalRows    int               `json:"total_rows"`
	ValidRows    int               `json:"valid_rows"`
	ImportedRows int               `json:"imported_rows"`
	ErrorCount   int               `json:"error_count"`
	Errors       []ValidationError `json:"errors"`
}

func readTabularFile(path string) ([][]string, error) {
	ext := strings.ToLower(filepath.Ext(path))
	if ext == ".xlsx" {
		f, err := excelize.OpenFile(path)
		if err != nil {
			return nil, err
		}
		defer f.Close()
		sheets := f.GetSheetList()
		if len(sheets) == 0 {
			return nil, fmt.Errorf("excel workbook has no sheets")
		}
		return f.GetRows(sheets[0])
	}
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	return csv.NewReader(file).ReadAll()
}

func ValidateEmployees(rows [][]string) ImportReport {
	rep := ImportReport{Entity: "employees", DryRun: true}
	if len(rows) < 2 {
		rep.Errors = append(rep.Errors, ValidationError{Row: 1, Field: "file", Message: "header and at least one data row required"})
		rep.ErrorCount = len(rep.Errors)
		return rep
	}
	header := rows[0]
	if len(header) < 5 || len(header) > 7 || strings.Join(header[:5], ",") != "employee_number,first_name,last_name,work_email,hire_date" || (len(header) > 5 && header[5] != "ptkp_status") || (len(header) > 6 && header[6] != "initial_status" && header[6] != "status") {
		rep.Errors = []ValidationError{{Row: 1, Field: "header", Message: "expected employee_number,first_name,last_name,work_email,hire_date[,ptkp_status[,initial_status]]"}}
		rep.ErrorCount = 1
		return rep
	}
	v := validator.New()
	seenEmpNo := map[string]int{}
	seenEmail := map[string]int{}
	rep.TotalRows = len(rows) - 1

	for i := 1; i < len(rows); i++ {
		r := rows[i]
		rowNum := i + 1
		get := func(idx int) string {
			if idx < len(r) {
				return strings.TrimSpace(r[idx])
			}
			return ""
		}
		empNo, first, last, email, hireDate := get(0), get(1), get(2), strings.ToLower(get(3)), get(4)
		rowValid := true
		if len(r) > len(header) || v.Var(get(5), "omitempty,oneof=TK/0 TK/1 TK/2 TK/3 K/0 K/1 K/2 K/3 K/I/0 K/I/1 K/I/2 K/I/3") != nil || v.Var(get(6), "omitempty,oneof=onboarding active probation") != nil {
			rep.Errors = append(rep.Errors, ValidationError{Row: rowNum, Field: "row", Message: "unexpected columns, PTKP or status"})
			rowValid = false
		}

		if empNo == "" {
			rep.Errors = append(rep.Errors, ValidationError{Row: rowNum, Field: "employee_number", Message: "required"})
			rowValid = false
		} else if prev, dup := seenEmpNo[strings.ToLower(empNo)]; dup {
			rep.Errors = append(rep.Errors, ValidationError{Row: rowNum, Field: "employee_number", Message: fmt.Sprintf("duplicate of row %d", prev)})
			rowValid = false
		} else {
			seenEmpNo[strings.ToLower(empNo)] = rowNum
		}

		if first == "" || last == "" {
			rep.Errors = append(rep.Errors, ValidationError{Row: rowNum, Field: "name", Message: "first_name and last_name required"})
			rowValid = false
		}
		if v.Var(email, "required,email,max=255") != nil {
			rep.Errors = append(rep.Errors, ValidationError{Row: rowNum, Field: "work_email", Message: "invalid email"})
			rowValid = false
		} else if prev, dup := seenEmail[email]; dup {
			rep.Errors = append(rep.Errors, ValidationError{Row: rowNum, Field: "work_email", Message: fmt.Sprintf("duplicate of row %d", prev)})
			rowValid = false
		} else {
			seenEmail[email] = rowNum
		}
		if _, err := time.Parse("2006-01-02", hireDate); err != nil {
			rep.Errors = append(rep.Errors, ValidationError{Row: rowNum, Field: "hire_date", Message: "expected YYYY-MM-DD"})
			rowValid = false
		}
		if rowValid {
			rep.ValidRows++
		}
	}
	rep.ErrorCount = len(rep.Errors)
	return rep
}

func apply(rows [][]string, base, company, token string) error {
	u, err := url.Parse(base)
	_, companyErr := uuid.Parse(company)
	if err != nil || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || (u.Scheme != "https" && !(u.Scheme == "http" && (u.Hostname() == "localhost" || u.Hostname() == "127.0.0.1"))) || companyErr != nil || token == "" {
		return fmt.Errorf("set HTTPS RUKUNO_API_URL, RUKUNO_COMPANY_ID and RUKUNO_ACCESS_TOKEN")
	}
	batch := make([]map[string]string, 0, len(rows)-1)
	for _, r := range rows[1:] {
		entry := map[string]string{}
		for i, value := range r {
			field := rows[0][i]
			if field == "status" {
				field = "initial_status"
			}
			entry[field] = strings.TrimSpace(value)
		}
		batch = append(batch, entry)
	}
	body, err := json.Marshal(map[string]any{"rows": batch})
	if err != nil {
		return err
	}
	if len(batch) > 500 || len(body) > 1<<20 {
		return fmt.Errorf("batch exceeds 500 rows or 1 MiB")
	}
	req, err := http.NewRequest("POST", u.JoinPath("api/v1/employees/import/atomic").String(), bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("X-Company-ID", company)
	client := http.Client{Timeout: 60 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	res, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("import response unavailable; reconcile before retrying")
	}
	defer res.Body.Close()
	if res.StatusCode != 201 {
		return fmt.Errorf("import returned HTTP %d; reconcile before retrying", res.StatusCode)
	}
	var result struct {
		Data struct {
			Count int `json:"imported_rows"`
		} `json:"data"`
	}
	if json.NewDecoder(res.Body).Decode(&result) != nil || result.Data.Count != len(batch) {
		return fmt.Errorf("unexpected import count; reconcile before retrying")
	}
	return nil
}

func main() {
	file := flag.String("file", "", "Path to CSV or XLSX migration file")
	dryRun := flag.Bool("dry-run", true, "Validate and preview without modifying database")
	flag.Parse()

	if *file == "" {
		fmt.Fprintln(os.Stderr, "Usage: rukuno-import -file=<path.csv|path.xlsx> [-dry-run=true]")
		os.Exit(1)
	}
	rows, err := readTabularFile(*file)
	if err != nil {
		fmt.Fprintf(os.Stderr, "failed to read %s: %v\n", *file, err)
		os.Exit(1)
	}
	rep := ValidateEmployees(rows)
	rep.SourceFile = *file
	rep.DryRun = *dryRun
	if !*dryRun && rep.ErrorCount == 0 {
		if err := apply(rows, os.Getenv("RUKUNO_API_URL"), os.Getenv("RUKUNO_COMPANY_ID"), os.Getenv("RUKUNO_ACCESS_TOKEN")); err != nil {
			rep.Errors = append(rep.Errors, ValidationError{Field: "batch", Message: err.Error()})
			rep.ErrorCount++
		} else {
			rep.ImportedRows = rep.ValidRows
		}
	}
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	_ = enc.Encode(rep)
	if rep.ErrorCount > 0 {
		os.Exit(2)
	}
}
