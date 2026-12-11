package main

import "testing"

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
