package main

import (
	"github.com/google/uuid"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestApplyEmployees(t *testing.T) {
	cid := uuid.NewString()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/employees/import/atomic" || r.Header.Get("X-Company-ID") != cid || r.Method != "POST" {
			t.Error("wrong company or route")
		}
		w.WriteHeader(201)
		w.Write([]byte(`{"data":{"imported_rows":1}}`))
	}))
	defer server.Close()
	rows := [][]string{{"employee_number", "first_name", "last_name", "work_email", "hire_date"}, {"01", "A", "B", "ab@example.org", "2025-01-01"}}
	if err := apply(rows, server.URL, cid, "test"); err != nil {
		t.Fatal(err)
	}
	rows[0][0] = "unknown"
	if ValidateEmployees(rows).ErrorCount == 0 {
		t.Fatal("expected header error")
	}
}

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
