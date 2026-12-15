package main

import (
	"encoding/csv"
	"encoding/json"
	"flag"
	"fmt"
	"math"
	"os"
	"regexp"
	"strconv"
	"strings"
)

type PayrollRow struct {
	EmployeeNumber string
	Gross          float64
	Deductions     float64
	PPh21          float64
	BPJS           float64
	THR            float64
	Net            float64
}

type Discrepancy struct {
	EmployeeNumber string  `json:"employee_number"`
	Field          string  `json:"field"`
	LegacyValue    float64 `json:"legacy_value"`
	RukunoValue    float64 `json:"rukuno_value"`
	Difference     float64 `json:"difference"`
}

type ReconciliationReport struct {
	TotalCompared int           `json:"total_compared"`
	Matched       int           `json:"matched"`
	Discrepancies []Discrepancy `json:"discrepancies"`
	ApprovedReady bool          `json:"approved_ready"`
}

var amount = regexp.MustCompile(`^[+-]?[0-9]+(\.[0-9]{1,2})?$`)

func parsePayrollCSV(path string) (map[string]PayrollRow, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	rows, err := csv.NewReader(f).ReadAll()
	if err != nil {
		return nil, err
	}
	const header = "employee_number,gross,deductions,pph21,bpjs,thr,net"
	if len(rows) < 2 {
		return nil, fmt.Errorf("expected a header and at least one employee")
	}
	rows[0][0] = strings.TrimPrefix(rows[0][0], "\ufeff")
	if len(rows[0]) != 7 || strings.ToLower(strings.Join(rows[0], ",")) != header {
		return nil, fmt.Errorf("expected columns: %s", header)
	}
	out := make(map[string]PayrollRow, len(rows))
	for i := 1; i < len(rows); i++ {
		r := rows[i]
		emp := strings.TrimSpace(r[0])
		if _, exists := out[emp]; emp == "" || exists {
			return nil, fmt.Errorf("row %d: blank or repeated employee_number", i+1)
		}
		row := PayrollRow{EmployeeNumber: emp}
		for j, dest := range []*float64{&row.Gross, &row.Deductions, &row.PPh21, &row.BPJS, &row.THR, &row.Net} {
			raw := strings.TrimSpace(r[j+1])
			v, err := strconv.ParseFloat(raw, 64)
			if err != nil || !amount.MatchString(raw) || math.Abs(v) >= 1e13 {
				return nil, fmt.Errorf("row %d: invalid %s amount", i+1, rows[0][j+1])
			}
			*dest = v
		}
		out[emp] = row
	}
	return out, nil
}

func Reconcile(legacy, rukuno map[string]PayrollRow, tolerance float64) ReconciliationReport {
	rep := ReconciliationReport{}
	seen := map[string]bool{}
	for emp, l := range legacy {
		seen[emp] = true
		rep.TotalCompared++
		r, ok := rukuno[emp]
		if !ok {
			rep.Discrepancies = append(rep.Discrepancies, Discrepancy{EmployeeNumber: emp, Field: "missing_in_rukuno", LegacyValue: l.Net})
			continue
		}
		empMatch := true
		check := func(field string, lv, rv float64) {
			diff := math.Round(rv*100) - math.Round(lv*100)
			if math.IsNaN(diff) || math.Abs(diff)/100 > tolerance {
				empMatch = false
				rep.Discrepancies = append(rep.Discrepancies, Discrepancy{
					EmployeeNumber: emp, Field: field, LegacyValue: lv, RukunoValue: rv, Difference: diff / 100,
				})
			}
		}
		check("gross", l.Gross, r.Gross)
		check("deductions", l.Deductions, r.Deductions)
		check("pph21", l.PPh21, r.PPh21)
		check("bpjs", l.BPJS, r.BPJS)
		check("thr", l.THR, r.THR)
		check("net", l.Net, r.Net)
		if empMatch {
			rep.Matched++
		}
	}
	for emp, r := range rukuno {
		if !seen[emp] {
			rep.TotalCompared++
			rep.Discrepancies = append(rep.Discrepancies, Discrepancy{EmployeeNumber: emp, Field: "missing_in_legacy", RukunoValue: r.Net})
		}
	}
	rep.ApprovedReady = tolerance >= 0 && !math.IsInf(tolerance, 0) && rep.Matched > 0 && rep.Matched == rep.TotalCompared && len(rep.Discrepancies) == 0
	return rep
}

func main() {
	legacyPath := flag.String("legacy", "", "Path to legacy payroll CSV")
	rukunoPath := flag.String("rukuno", "", "Path to Rukuno payroll CSV")
	tolerance := flag.Float64("tolerance", 1.0, "Allowed IDR rounding tolerance")
	flag.Parse()
	if *tolerance < 0 || math.IsNaN(*tolerance) || math.IsInf(*tolerance, 0) {
		fmt.Fprintln(os.Stderr, "tolerance must be finite and nonnegative")
		os.Exit(1)
	}

	if *legacyPath == "" || *rukunoPath == "" {
		fmt.Fprintln(os.Stderr, "Usage: rukuno-reconcile -legacy=legacy.csv -rukuno=rukuno.csv [-tolerance=1.0]")
		os.Exit(1)
	}
	l, err := parsePayrollCSV(*legacyPath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "legacy csv: %v\n", err)
		os.Exit(1)
	}
	r, err := parsePayrollCSV(*rukunoPath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "rukuno csv: %v\n", err)
		os.Exit(1)
	}
	rep := Reconcile(l, r, *tolerance)
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	if err := enc.Encode(rep); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	if !rep.ApprovedReady {
		os.Exit(2)
	}
}
