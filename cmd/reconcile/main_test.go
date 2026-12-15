package main

import (
	"math"
	"os"
	"path/filepath"
	"testing"
)

func TestInvalidPayrollFiles(t *testing.T) {
	const header = "employee_number,gross,deductions,pph21,bpjs,thr,net\n"
	const row = "EMP1,100.25,0,0,0,0,100.25\n"
	path := filepath.Join(t.TempDir(), "pay.csv")
	for i, data := range []string{"", header, "bad,gross,deductions,pph21,bpjs,thr,net\n" + row, header + row + row, header + " ,0,0,0,0,0,0", header + "A,1", header + "A,invalid,0,0,0,0,0", header + "A,0,NaN,0,0,0,0", header + "A,0,0,Inf,0,0,0", header + "A,0,0,0,0,0,0.001"} {
		if err := os.WriteFile(path, []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
		if _, err := parsePayrollCSV(path); err == nil {
			t.Errorf("accepted invalid input %d", i)
		}
	}
	if err := os.WriteFile(path, []byte(header+row), 0600); err != nil {
		t.Fatal(err)
	}
	valid, err := parsePayrollCSV(path)
	if err != nil || !Reconcile(valid, valid, 0).ApprovedReady {
		t.Fatalf("valid file: %v", err)
	}
	for _, tol := range []float64{-1, math.NaN(), math.Inf(1)} {
		if Reconcile(valid, valid, tol).ApprovedReady {
			t.Errorf("accepted tolerance %v", tol)
		}
	}
	if Reconcile(nil, nil, 0).ApprovedReady || Reconcile(nil, valid, 0).ApprovedReady || Reconcile(valid, nil, 0).ApprovedReady {
		t.Fatal("accepted missing employees")
	}
}

func TestReconcilePayrollParallelRun(t *testing.T) {
	legacy := map[string]PayrollRow{
		"EMP-001": {EmployeeNumber: "EMP-001", Gross: 15000000, Deductions: 1270423, PPh21: 750000, BPJS: 520423, THR: 0, Net: 13729577},
		"EMP-002": {EmployeeNumber: "EMP-002", Gross: 10000000, Deductions: 600000, PPh21: 300000, BPJS: 300000, THR: 0, Net: 9400000},
	}
	rukunoMatch := map[string]PayrollRow{
		"EMP-001": {EmployeeNumber: "EMP-001", Gross: 15000000, Deductions: 1270423, PPh21: 750000, BPJS: 520423, THR: 0, Net: 13729577},
		"EMP-002": {EmployeeNumber: "EMP-002", Gross: 10000000, Deductions: 600000, PPh21: 300000, BPJS: 300000, THR: 0, Net: 9400000},
	}
	repOK := Reconcile(legacy, rukunoMatch, 1.0)
	if !repOK.ApprovedReady || repOK.Matched != 2 {
		t.Fatalf("expected clean match, got %+v", repOK)
	}

	rukunoDiff := map[string]PayrollRow{
		"EMP-001": {EmployeeNumber: "EMP-001", Gross: 15000000, Deductions: 1270423, PPh21: 755000, BPJS: 520423, THR: 0, Net: 13724577},
		"EMP-002": {EmployeeNumber: "EMP-002", Gross: 10000000, Deductions: 600000, PPh21: 300000, BPJS: 300000, THR: 0, Net: 9400000},
	}
	repBad := Reconcile(legacy, rukunoDiff, 1.0)
	if repBad.ApprovedReady || len(repBad.Discrepancies) != 2 {
		t.Fatalf("expected 2 discrepancies (pph21 + net), got %+v", repBad)
	}
}
