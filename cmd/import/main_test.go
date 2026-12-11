package main

import "testing"

func TestValidateEmployeesDetectsDuplicatesAndBadDates(t *testing.T) {
	rows := [][]string{
		{"employee_number", "first_name", "last_name", "work_email", "hire_date"},
		{"EMP-001", "Budi", "Santoso", "budi@rukuno.io", "2024-01-15"},
		{"EMP-001", "Dup", "User", "budi@rukuno.io", "15-01-2024"},
		{"EMP-002", "Siti", "Rahma", "siti@rukuno.io", "2025-03-01"},
	}
	rep := ValidateEmployees(rows)
	if rep.TotalRows != 3 || rep.ValidRows != 2 || rep.ErrorCount != 3 {
		t.Fatalf("unexpected report: %+v", rep)
	}
}
