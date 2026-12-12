package payroll_test

import (
	"testing"
	"time"

	"github.com/danday-git/hris-platform/internal/modules/payroll"
)

func BenchmarkPayrollCalculate1000Employees(b *testing.B) {
	brackets := []payroll.TaxBracket{
		{ID: "t1", Scheme: "pph21_ter", TERCategory: "A", MinIncome: 0, MaxIncome: fptr(5400000), RatePercent: 0},
		{ID: "t2", Scheme: "pph21_ter", TERCategory: "A", MinIncome: 5400001, MaxIncome: fptr(15000000), RatePercent: 5},
		{ID: "t3", Scheme: "pph21_ter", TERCategory: "A", MinIncome: 15000001, MaxIncome: nil, RatePercent: 10},
	}
	bpjs := []payroll.BPJSRate{
		{ID: "b1", ProgramCode: "bpjs_kes", EmployerRatePercent: 4, EmployeeRatePercent: 1, WageCapAmount: fptr(12000000)},
		{ID: "b2", ProgramCode: "jht", EmployerRatePercent: 3.7, EmployeeRatePercent: 2},
		{ID: "b3", ProgramCode: "jp", EmployerRatePercent: 2, EmployeeRatePercent: 1, WageCapAmount: fptr(10042300)},
	}
	in := payroll.CalculationInput{
		BaseSalary: 14500000, PTKPStatus: "TK/0", TaxMethod: "gross",
		PeriodStart:     time.Date(2026, 4, 1, 0, 0, 0, 0, time.UTC),
		PeriodEnd:       time.Date(2026, 4, 30, 0, 0, 0, 0, time.UTC),
		HireDate:        time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC),
		OvertimeMinutes: 180, UnpaidLeaveDays: 1, IncludeTHR: true,
		TaxBrackets: brackets, BPJSRates: bpjs,
	}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		for e := 0; e < 1000; e++ {
			_ = payroll.Calculate(in)
		}
	}
}
