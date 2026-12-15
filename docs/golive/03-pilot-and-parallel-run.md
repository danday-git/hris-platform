# Rukuno Pilot Deployment & Payroll Parallel Run

## 1. Controlled Pilot Scope
- Select one pilot company or department (20-50 employees) for 2-4 weeks.
- Validate live onboarding, daily check-in/out (including overnight shifts if applicable), leave applications, manager approvals, notifications, and HR administration.
- Log all user feedback and triage defects by severity (SEV-1/2/3).

## 2. Payroll Parallel Run Reconciliation (`cmd/reconcile`)
Before switching official payroll processing to Rukuno, run at least **one full payroll cycle** in parallel with the existing legacy payroll system and compare every employee across Gross, Deductions, PPh 21, BPJS, THR, and Net Pay:
```bash
go run ./cmd/reconcile -legacy=legacy_payroll.csv -rukuno=rukuno_payroll.csv -tolerance=1.0
```
- Both CSV files require `employee_number,gross,deductions,pph21,bpjs,thr,net` in that order. Use unique nonblank employee numbers and decimal amounts (up to 13 integer digits, 2 fractional digits, no thousands separators).
- The compiled tool exits `1` on invalid files or invalid tolerance. Exit code `0` and `"approved_ready": true` confirm all employees matched within configured IDR rounding tolerance, not human approval.
- Exit code `2` lists exact per-employee field discrepancies for investigation by Payroll & Tax Officers.
- **Hard Gate**: Do not switch official payroll processing until all discrepancies are resolved and signed off by authorized payroll leadership.
