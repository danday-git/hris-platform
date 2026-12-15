package payroll

import (
	"fmt"
	"math"
	"strings"
	"time"
)

const EngineVersion = "rukuno-payroll-v2"

// TaxBracket mirrors an effective-dated row from tax_configurations (zero hardcoded rates).
type TaxBracket struct {
	ID            string   `json:"id"`
	Scheme        string   `json:"scheme"`
	TERCategory   string   `json:"ter_category"`
	MinIncome     float64  `json:"min_income"`
	MaxIncome     *float64 `json:"max_income,omitempty"`
	RatePercent   float64  `json:"rate_percent"`
	RegulationRef string   `json:"regulation_ref,omitempty"`
}

// BPJSRate mirrors an effective-dated row from bpjs_configurations (zero hardcoded rates).
type BPJSRate struct {
	ID                  string   `json:"id"`
	ProgramCode         string   `json:"program_code"`
	EmployerRatePercent float64  `json:"employer_rate_percent"`
	EmployeeRatePercent float64  `json:"employee_rate_percent"`
	WageCapAmount       *float64 `json:"wage_cap_amount,omitempty"`
	RegulationRef       string   `json:"regulation_ref,omitempty"`
}

// ComponentInput represents an earning, deduction, or adjustment line feeding into the engine.
type ComponentInput struct {
	AdjustmentID  string  `json:"adjustment_id,omitempty"`
	ComponentID   string  `json:"component_id,omitempty"`
	Code          string  `json:"code"`
	Name          string  `json:"name"`
	ComponentType string  `json:"component_type"` // earning | deduction | employer_contribution
	Amount        float64 `json:"amount"`
	IsTaxable     bool    `json:"is_taxable"`
	IsFixedForTHR bool    `json:"is_fixed_for_thr"`
	IsBPJSBase    bool    `json:"is_bpjs_base"`
}

// CalculationInput holds all explicit, deterministic inputs for one employee's payslip.
type CalculationInput struct {
	BaseSalary      float64          `json:"base_salary"`
	PTKPStatus      string           `json:"ptkp_status"` // TK/0..K/3
	TaxMethod       string           `json:"tax_method"`  // gross | gross_up | net
	PeriodStart     time.Time        `json:"period_start"`
	PeriodEnd       time.Time        `json:"period_end"`
	HireDate        time.Time        `json:"hire_date"`
	TerminationDate *time.Time       `json:"termination_date,omitempty"`
	WorkingDays     float64          `json:"working_days"`
	UnpaidLeaveDays float64          `json:"unpaid_leave_days"`
	OvertimeMinutes int              `json:"overtime_minutes"`
	IncludeTHR      bool             `json:"include_thr"`
	StructureItems  []ComponentInput `json:"structure_items"`
	Adjustments     []ComponentInput `json:"adjustments"`
	TaxBrackets     []TaxBracket     `json:"tax_brackets"`
	BPJSRates       []BPJSRate       `json:"bpjs_rates"`
	RoundingStep    float64          `json:"rounding_step"` // default 1 IDR
}

type SlipLine struct {
	ComponentID   string  `json:"component_id,omitempty"`
	Code          string  `json:"code"`
	Name          string  `json:"name"`
	ComponentType string  `json:"component_type"`
	Amount        float64 `json:"amount"`
}

type CalculationResult struct {
	EngineVersion     string           `json:"engine_version"`
	TERCategory       string           `json:"ter_category"`
	TERRatePercent    float64          `json:"ter_rate_percent"`
	TaxConfigID       string           `json:"tax_config_id,omitempty"`
	WorkingDays       float64          `json:"working_days"`
	PaidDays          float64          `json:"paid_days"`
	ProrationFactor   float64          `json:"proration_factor"`
	ProratedBase      float64          `json:"prorated_base"`
	OvertimePay       float64          `json:"overtime_pay"`
	UnpaidDeduction   float64          `json:"unpaid_deduction"`
	THRAmount         float64          `json:"thr_amount"`
	GrossPay          float64          `json:"gross_pay"`
	TaxableGross      float64          `json:"taxable_gross"`
	PPh21Tax          float64          `json:"pph21_tax"`
	BPJSEmployeeTotal float64          `json:"bpjs_employee_total"`
	BPJSEmployerTotal float64          `json:"bpjs_employer_total"`
	TotalDeductions   float64          `json:"total_deductions"`
	NetPay            float64          `json:"net_pay"`
	Lines             []SlipLine       `json:"lines"`
	Inputs            CalculationInput `json:"inputs"`
}

// TERCategoryForPTKP maps Indonesian PTKP status to PP 58/2023 TER Category A, B, or C.
func TERCategoryForPTKP(ptkp string) string {
	switch strings.ToUpper(strings.TrimSpace(ptkp)) {
	case "TK/0", "TK/1", "K/0":
		return "A"
	case "TK/2", "TK/3", "K/1", "K/2":
		return "B"
	case "K/3":
		return "C"
	default:
		return "A"
	}
}

// ComputeOvertimePay computes Indonesian workday overtime pay using PP 35/2021 (hourly = fixedWage / 173, 1st hour 1.5x, remaining 2.0x).
func ComputeOvertimePay(fixedMonthlyWage float64, overtimeMinutes int, rounding float64) float64 {
	if fixedMonthlyWage <= 0 || overtimeMinutes <= 0 {
		return 0
	}
	hours := float64(overtimeMinutes) / 60.0
	hourly := fixedMonthlyWage / 173.0
	var weighted float64
	if hours <= 1.0 {
		weighted = hours * 1.5
	} else {
		weighted = 1.5 + (hours-1.0)*2.0
	}
	return roundAmount(hourly*weighted, rounding)
}

// ComputeTHR computes Permenaker 6/2016 THR proration based on completed service months as of period end.
func ComputeTHR(thrBase float64, hireDate, asOf time.Time, rounding float64) float64 {
	if thrBase <= 0 || hireDate.After(asOf) {
		return 0
	}
	months := serviceMonths(hireDate, asOf)
	if months < 1 {
		return 0
	}
	if months >= 12 {
		return roundAmount(thrBase, rounding)
	}
	return roundAmount(thrBase*(float64(months)/12.0), rounding)
}

// Calculate executes deterministic, reproducible Indonesian payroll calculation using only explicit inputs and DB statutory configs.
func Calculate(in CalculationInput) CalculationResult {
	rounding := in.RoundingStep
	if rounding <= 0 {
		rounding = 1
	}
	workingDays := in.WorkingDays
	if workingDays <= 0 {
		workingDays = countWeekdays(in.PeriodStart, in.PeriodEnd)
		if workingDays <= 0 {
			workingDays = 22
		}
	}

	// 1. Proration for mid-month hire or termination
	activeStart := in.PeriodStart
	if in.HireDate.After(activeStart) {
		activeStart = in.HireDate
	}
	activeEnd := in.PeriodEnd
	if in.TerminationDate != nil && in.TerminationDate.Before(activeEnd) {
		activeEnd = *in.TerminationDate
	}
	var activeDays float64
	if !activeEnd.Before(activeStart) {
		activeDays = countWeekdays(activeStart, activeEnd)
	}
	if activeDays > workingDays {
		activeDays = workingDays
	}
	proration := activeDays / workingDays
	if proration < 0 {
		proration = 0
	}
	if proration > 1 {
		proration = 1
	}

	paidDays := activeDays - in.UnpaidLeaveDays
	if paidDays < 0 {
		paidDays = 0
	}

	proratedBase := roundAmount(in.BaseSalary*proration, rounding)
	lines := []SlipLine{
		{Code: "BASE", Name: "Base Salary", ComponentType: "earning", Amount: proratedBase},
	}

	grossPay := proratedBase
	taxableGross := proratedBase
	fixedTHRBase := in.BaseSalary
	bpjsBase := in.BaseSalary
	otherDeductions := 0.0

	// 2. Structure components (prorated earnings/deductions)
	for _, item := range in.StructureItems {
		amt := roundAmount(item.Amount*proration, rounding)
		if amt == 0 {
			continue
		}
		lines = append(lines, SlipLine{
			ComponentID: item.ComponentID, Code: item.Code, Name: item.Name, ComponentType: item.ComponentType, Amount: amt,
		})
		switch item.ComponentType {
		case "earning":
			grossPay += amt
			if item.IsTaxable {
				taxableGross += amt
			}
			if item.IsFixedForTHR {
				fixedTHRBase += item.Amount
			}
			if item.IsBPJSBase {
				bpjsBase += item.Amount
			}
		case "deduction":
			otherDeductions += amt
		}
	}

	// 3. Overtime pay (PP 35/2021)
	overtimePay := ComputeOvertimePay(fixedTHRBase, in.OvertimeMinutes, rounding)
	if overtimePay > 0 {
		grossPay += overtimePay
		taxableGross += overtimePay
		lines = append(lines, SlipLine{Code: "OVERTIME", Name: "Overtime Pay", ComponentType: "earning", Amount: overtimePay})
	}

	// 4. THR (Permenaker 6/2016)
	thrAmt := 0.0
	if in.IncludeTHR {
		thrAmt = ComputeTHR(fixedTHRBase, in.HireDate, in.PeriodEnd, rounding)
		if thrAmt > 0 {
			grossPay += thrAmt
			taxableGross += thrAmt
			lines = append(lines, SlipLine{Code: "THR", Name: "Tunjangan Hari Raya (THR)", ComponentType: "earning", Amount: thrAmt})
		}
	}

	// 5. Adjustments (bonuses, retro pay, corrections, deductions)
	for _, adj := range in.Adjustments {
		amt := roundAmount(math.Abs(adj.Amount), rounding)
		if amt == 0 {
			continue
		}
		if adj.ComponentType == "deduction" || adj.Amount < 0 {
			otherDeductions += amt
			lines = append(lines, SlipLine{ComponentID: adj.ComponentID, Code: adj.Code, Name: adj.Name, ComponentType: "deduction", Amount: amt})
		} else {
			grossPay += amt
			if adj.IsTaxable {
				taxableGross += amt
			}
			lines = append(lines, SlipLine{ComponentID: adj.ComponentID, Code: adj.Code, Name: adj.Name, ComponentType: "earning", Amount: amt})
		}
	}

	// 6. Unpaid leave deduction
	unpaidDed := 0.0
	if in.UnpaidLeaveDays > 0 && workingDays > 0 {
		unpaidDed = roundAmount(in.BaseSalary*(in.UnpaidLeaveDays/workingDays), rounding)
		if unpaidDed > 0 {
			otherDeductions += unpaidDed
			taxableGross -= unpaidDed
			if taxableGross < 0 {
				taxableGross = 0
			}
			lines = append(lines, SlipLine{Code: "UNPAID_LEAVE", Name: "Unpaid Leave Deduction", ComponentType: "deduction", Amount: unpaidDed})
		}
	}

	// 7. BPJS Kesehatan & Ketenagakerjaan (strictly from DB effective-dated BPJSRates!)
	bpjsEmpTotal := 0.0
	bpjsErTotal := 0.0
	for _, cfg := range in.BPJSRates {
		base := bpjsBase
		if cfg.WageCapAmount != nil && *cfg.WageCapAmount > 0 && base > *cfg.WageCapAmount {
			base = *cfg.WageCapAmount
		}
		empAmt := roundAmount(base*(cfg.EmployeeRatePercent/100.0), rounding)
		erAmt := roundAmount(base*(cfg.EmployerRatePercent/100.0), rounding)
		if empAmt > 0 {
			bpjsEmpTotal += empAmt
			lines = append(lines, SlipLine{
				Code: strings.ToUpper(cfg.ProgramCode) + "_EMP", Name: fmt.Sprintf("%s (Employee)", strings.ToUpper(cfg.ProgramCode)),
				ComponentType: "deduction", Amount: empAmt,
			})
		}
		if erAmt > 0 {
			bpjsErTotal += erAmt
			lines = append(lines, SlipLine{
				Code: strings.ToUpper(cfg.ProgramCode) + "_ER", Name: fmt.Sprintf("%s (Employer)", strings.ToUpper(cfg.ProgramCode)),
				ComponentType: "employer_contribution", Amount: erAmt,
			})
			// Per PMK 168/2023, employer BPJS Kes, JKK, and JKM are taxable benefits in monthly PPh 21 TER.
			if cfg.ProgramCode == "bpjs_kes" || cfg.ProgramCode == "jkm" || strings.HasPrefix(cfg.ProgramCode, "jkk_") {
				taxableGross += erAmt
			}
		}
	}

	// 8. PPh 21 TER (strictly from DB effective-dated TaxBrackets!)
	terCat := TERCategoryForPTKP(in.PTKPStatus)
	rate, taxCfgID := lookupTERRate(in.TaxBrackets, terCat, taxableGross)
	pph21 := roundAmount(taxableGross*(rate/100.0), rounding)

	taxMethod := strings.ToLower(strings.TrimSpace(in.TaxMethod))
	if taxMethod == "" {
		taxMethod = "gross"
	}
	if taxMethod == "gross_up" && rate > 0 && rate < 100 {
		// Recompute tax allowance so gross_up covers the tax cleanly.
		grossed := taxableGross / (1.0 - rate/100.0)
		rate2, cfg2 := lookupTERRate(in.TaxBrackets, terCat, grossed)
		rate, taxCfgID = rate2, cfg2
		pph21 = roundAmount(grossed*(rate/100.0), rounding)
		grossPay += pph21
		lines = append(lines, SlipLine{Code: "PPH21_ALLOW", Name: "PPh 21 Tax Allowance (Gross-Up)", ComponentType: "earning", Amount: pph21})
	}

	totalDeductions := otherDeductions + bpjsEmpTotal
	if taxMethod == "gross" || taxMethod == "gross_up" {
		if pph21 > 0 {
			totalDeductions += pph21
			lines = append(lines, SlipLine{Code: "PPH21", Name: "PPh 21 Tax Deduction", ComponentType: "deduction", Amount: pph21})
		}
	} else if pph21 > 0 {
		// Net method: employer bears PPh 21; record as employer contribution without deducting from take-home pay.
		lines = append(lines, SlipLine{Code: "PPH21_ER", Name: "PPh 21 Borne by Employer (Net)", ComponentType: "employer_contribution", Amount: pph21})
	}

	netPay := roundAmount(grossPay-totalDeductions, rounding)
	if netPay < 0 {
		netPay = 0
	}

	return CalculationResult{
		EngineVersion:     EngineVersion,
		TERCategory:       terCat,
		TERRatePercent:    rate,
		TaxConfigID:       taxCfgID,
		WorkingDays:       workingDays,
		PaidDays:          paidDays,
		ProrationFactor:   math.Round(proration*10000) / 10000,
		ProratedBase:      proratedBase,
		OvertimePay:       overtimePay,
		UnpaidDeduction:   unpaidDed,
		THRAmount:         thrAmt,
		GrossPay:          roundAmount(grossPay, rounding),
		TaxableGross:      roundAmount(taxableGross, rounding),
		PPh21Tax:          pph21,
		BPJSEmployeeTotal: roundAmount(bpjsEmpTotal, rounding),
		BPJSEmployerTotal: roundAmount(bpjsErTotal, rounding),
		TotalDeductions:   roundAmount(totalDeductions, rounding),
		NetPay:            netPay,
		Lines:             lines,
		Inputs:            in,
	}
}

func lookupTERRate(brackets []TaxBracket, category string, taxableGross float64) (float64, string) {
	for _, b := range brackets {
		if b.TERCategory != category {
			continue
		}
		if taxableGross >= b.MinIncome && (b.MaxIncome == nil || taxableGross <= *b.MaxIncome) {
			return b.RatePercent, b.ID
		}
	}
	return 0, ""
}

func countWeekdays(start, end time.Time) float64 {
	if end.Before(start) {
		return 0
	}
	c := 0.0
	for d := start; !d.After(end); d = d.AddDate(0, 0, 1) {
		wd := d.Weekday()
		if wd != time.Saturday && wd != time.Sunday {
			c++
		}
	}
	return c
}

func serviceMonths(hire, asOf time.Time) int {
	years := asOf.Year() - hire.Year()
	months := int(asOf.Month()) - int(hire.Month())
	total := years*12 + months
	if asOf.Day() < hire.Day() {
		total--
	}
	if total < 0 {
		return 0
	}
	return total
}

func roundAmount(v, step float64) float64 {
	if step <= 0 {
		step = 1
	}
	return math.Round(v/step) * step
}
