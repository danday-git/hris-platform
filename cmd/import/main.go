package main

import (
	"encoding/csv"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/xuri/excelize/v2"
)

type ValidationError struct {
	Row     int    `json:"row"`
	Field   string `json:"field"`
	Message string `json:"message"`
}

type ImportReport struct {
	Entity     string            `json:"entity"`
	SourceFile string            `json:"source_file"`
	DryRun     bool              `json:"dry_run"`
	TotalRows  int               `json:"total_rows"`
	ValidRows  int               `json:"valid_rows"`
	ErrorCount int               `json:"error_count"`
	Errors     []ValidationError `json:"errors"`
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
		if !strings.Contains(email, "@") {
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
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	_ = enc.Encode(rep)
	if rep.ErrorCount > 0 {
		os.Exit(2)
	}
}
