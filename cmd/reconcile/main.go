package main

import (
	"encoding/csv"
	"encoding/json"
	"flag"
	"fmt"
	"math"
	"os"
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
	out := make(map[string]PayrollRow, len(rows))
	parseF := func(s string) float64 {
		v, _ := strconv.ParseFloat(strings.TrimSpace(s), 64)
		return v
	}
	for i := 1; i < len(rows); i++ {
		r := rows[i]
		if len(r) < 7 {
			continue
		}
		emp := strings.TrimSpace(r[0])
		out[emp] = PayrollRow{
			EmployeeNumber: emp,
			Gross:          parseF(r[1]),
			Deductions:     parseF(r[2]),
			PPh21:          parseF(r[3]),
			BPJS:           parseF(r[4]),
			THR:            parseF(r[5]),
			Net:            parseF(r[6]),
		}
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
			if math.Abs(lv-rv) > tolerance {
				empMatch = false
				rep.Discrepancies = append(rep.Discrepancies, Discrepancy{
					EmployeeNumber: emp, Field: field, LegacyValue: lv, RukunoValue: rv, Difference: rv - lv,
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
	rep.ApprovedReady = len(rep.Discrepancies) == 0
	return rep
}

func main() {
	legacyPath := flag.String("legacy", "", "Path to legacy payroll CSV")
	rukunoPath := flag.String("rukuno", "", "Path to Rukuno payroll CSV")
	tolerance := flag.Float64("tolerance", 1.0, "Allowed IDR rounding tolerance")
	flag.Parse()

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
	_ = enc.Encode(rep)
	if !rep.ApprovedReady {
		os.Exit(2)
	}
}
