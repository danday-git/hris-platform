package payroll

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/danday-git/hris-platform/internal/modules/iam"
	"strings"
	"time"

	dbgen "github.com/danday-git/hris-platform/internal/db/gen"
	"github.com/danday-git/hris-platform/internal/infrastructure/database"
	"github.com/danday-git/hris-platform/internal/modules/iam/security"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
)

const (
	PermPayrollRead     = "payroll:read"
	PermPayrollWrite    = "payroll:write"
	PermPayrollApprove  = "payroll:approve"
	PermPayrollFinalize = "payroll:finalize"
)

var (
	ErrNotFound           = errors.New("payroll record not found")
	ErrConflict           = errors.New("payroll conflict")
	ErrInvalidInput       = errors.New("invalid payroll input")
	ErrFinalizedImmutable = errors.New("finalized payroll run is immutable; use payroll adjustments")
	ErrInvalidTransition  = errors.New("invalid payroll run status transition")
)

type Service struct {
	pg      *database.Postgres
	queries *dbgen.Queries
	tx      *database.TxManager
	audit   *security.AuditLogger
}

func NewService(pg *database.Postgres, audit *security.AuditLogger) *Service {
	return &Service{
		pg:      pg,
		queries: dbgen.New(pg.Pool),
		tx:      database.NewTxManager(pg.Pool),
		audit:   audit,
	}
}

// --- Salary Components, Structures, Assignments & Statutory Configs ---

type CreateComponentInput struct {
	Code          string `json:"code" validate:"required,min=2,max=32"`
	Name          string `json:"name" validate:"required,min=2,max=150"`
	ComponentType string `json:"component_type" validate:"required,oneof=earning deduction employer_contribution"`
	IsTaxable     bool   `json:"is_taxable"`
	IsFixedForTHR bool   `json:"is_fixed_for_thr"`
	IsBPJSBase    bool   `json:"is_bpjs_base"`
	IsStatutory   bool   `json:"is_statutory"`
	DisplayOrder  int16  `json:"display_order"`
}

func (s *Service) CreateComponent(ctx context.Context, tenantID, companyID uuid.UUID, in CreateComponentInput) (dbgen.SalaryComponent, error) {
	if in.DisplayOrder == 0 {
		in.DisplayOrder = 10
	}
	row, err := s.queries.CreateSalaryComponent(ctx, dbgen.CreateSalaryComponentParams{
		TenantID: tenantID, CompanyID: companyID, Upper: in.Code, Name: in.Name,
		ComponentType: in.ComponentType, IsTaxable: in.IsTaxable, IsFixedForThr: in.IsFixedForTHR,
		IsBpjsBase: in.IsBPJSBase, IsStatutory: in.IsStatutory, DisplayOrder: in.DisplayOrder,
	})
	return row, mapPGErr(err)
}

type StructureItemInput struct {
	SalaryComponentID uuid.UUID `json:"salary_component_id" validate:"required"`
	CalculationType   string    `json:"calculation_type" validate:"required,oneof=fixed percent_of_base formula"`
	Amount            float64   `json:"amount" validate:"gte=0"`
	Percentage        *float64  `json:"percentage"`
}

type CreateStructureInput struct {
	Code         string               `json:"code" validate:"required,min=2,max=32"`
	Name         string               `json:"name" validate:"required,min=2,max=150"`
	PayFrequency string               `json:"pay_frequency" validate:"omitempty,oneof=monthly biweekly weekly"`
	Currency     string               `json:"currency" validate:"omitempty,len=3"`
	Components   []StructureItemInput `json:"components"`
}

func (s *Service) CreateStructure(ctx context.Context, tenantID, companyID, actorID uuid.UUID, in CreateStructureInput) (dbgen.SalaryStructure, error) {
	if in.PayFrequency == "" {
		in.PayFrequency = "monthly"
	}
	if in.Currency == "" {
		in.Currency = "IDR"
	}
	var st dbgen.SalaryStructure
	err := s.tx.WithinTransaction(ctx, func(txCtx context.Context, q *dbgen.Queries) error {
		var err error
		st, err = q.CreateSalaryStructure(txCtx, dbgen.CreateSalaryStructureParams{
			TenantID: tenantID, CompanyID: companyID, Upper: in.Code, Name: in.Name,
			PayFrequency: in.PayFrequency, Currency: strings.ToUpper(in.Currency),
			CreatedBy: uuid.NullUUID{UUID: actorID, Valid: true},
		})
		if err != nil {
			return mapPGErr(err)
		}
		for _, c := range in.Components {
			var pct pgtype.Numeric
			if c.Percentage != nil {
				pct = toNum4(*c.Percentage)
			}
			if _, err := q.AddSalaryStructureComponent(txCtx, dbgen.AddSalaryStructureComponentParams{
				TenantID: tenantID, SalaryStructureID: st.ID, SalaryComponentID: c.SalaryComponentID,
				CalculationType: c.CalculationType, Amount: toNum(c.Amount), Percentage: pct,
			}); err != nil {
				return mapPGErr(err)
			}
		}
		return nil
	})
	return st, err
}

type CreateAssignmentInput struct {
	EmployeeID        uuid.UUID `json:"employee_id" validate:"required"`
	SalaryStructureID uuid.UUID `json:"salary_structure_id" validate:"required"`
	BaseSalary        float64   `json:"base_salary" validate:"gte=0"`
	Currency          string    `json:"currency" validate:"omitempty,len=3"`
	TaxMethod         string    `json:"tax_method" validate:"omitempty,oneof=gross gross_up net"`
	EffectiveFrom     string    `json:"effective_from" validate:"required"`
	EffectiveTo       *string   `json:"effective_to"`
}

func (s *Service) CreateAssignment(ctx context.Context, tenantID, companyID, actorID uuid.UUID, in CreateAssignmentInput) (dbgen.SalaryAssignment, error) {
	ef, err := time.Parse("2006-01-02", in.EffectiveFrom)
	if err != nil {
		return dbgen.SalaryAssignment{}, ErrInvalidInput
	}
	var et pgtype.Date
	if in.EffectiveTo != nil && *in.EffectiveTo != "" {
		t, err := time.Parse("2006-01-02", *in.EffectiveTo)
		if err != nil {
			return dbgen.SalaryAssignment{}, ErrInvalidInput
		}
		et = pgtype.Date{Time: t, Valid: true}
	}
	if in.Currency == "" {
		in.Currency = "IDR"
	}
	if in.TaxMethod == "" {
		in.TaxMethod = "gross"
	}
	row, err := s.queries.CreateSalaryAssignment(ctx, dbgen.CreateSalaryAssignmentParams{
		TenantID: tenantID, CompanyID: companyID, EmployeeID: in.EmployeeID, SalaryStructureID: in.SalaryStructureID,
		BaseSalary: toNum(in.BaseSalary), Currency: strings.ToUpper(in.Currency), TaxMethod: in.TaxMethod,
		EffectiveFrom: pgtype.Date{Time: ef, Valid: true}, EffectiveTo: et,
		CreatedBy: uuid.NullUUID{UUID: actorID, Valid: true},
	})
	return row, mapPGErr(err)
}

type CreateTaxConfigInput struct {
	Scheme        string   `json:"scheme" validate:"required,oneof=pph21_ter pph21_pasal17"`
	TERCategory   *string  `json:"ter_category"`
	MinIncome     float64  `json:"min_income" validate:"gte=0"`
	MaxIncome     *float64 `json:"max_income"`
	RatePercent   float64  `json:"rate_percent" validate:"gte=0,lte=100"`
	EffectiveFrom string   `json:"effective_from" validate:"required"`
	RegulationRef *string  `json:"regulation_ref"`
}

func (s *Service) CreateTaxConfig(ctx context.Context, tenantID, companyID uuid.UUID, in CreateTaxConfigInput) (dbgen.TaxConfiguration, error) {
	ef, err := time.Parse("2006-01-02", in.EffectiveFrom)
	if err != nil {
		return dbgen.TaxConfiguration{}, ErrInvalidInput
	}
	var maxInc pgtype.Numeric
	if in.MaxIncome != nil {
		maxInc = toNum(*in.MaxIncome)
	}
	row, err := s.queries.CreateTaxConfiguration(ctx, dbgen.CreateTaxConfigurationParams{
		TenantID: tenantID, CompanyID: uuid.NullUUID{UUID: companyID, Valid: true}, CountryCode: "ID",
		Scheme: in.Scheme, TerCategory: optText(in.TERCategory), MinIncome: toNum(in.MinIncome),
		MaxIncome: maxInc, RatePercent: toNum4(in.RatePercent),
		EffectiveFrom: pgtype.Date{Time: ef, Valid: true}, RegulationRef: optText(in.RegulationRef),
	})
	return row, mapPGErr(err)
}

type CreateBPJSConfigInput struct {
	ProgramCode         string   `json:"program_code" validate:"required,oneof=bpjs_kes jht jp jkm jkk_very_low jkk_low jkk_medium jkk_high jkk_very_high"`
	EmployerRatePercent float64  `json:"employer_rate_percent" validate:"gte=0,lte=100"`
	EmployeeRatePercent float64  `json:"employee_rate_percent" validate:"gte=0,lte=100"`
	WageCapAmount       *float64 `json:"wage_cap_amount"`
	EffectiveFrom       string   `json:"effective_from" validate:"required"`
	RegulationRef       *string  `json:"regulation_ref"`
}

func (s *Service) CreateBPJSConfig(ctx context.Context, tenantID, companyID uuid.UUID, in CreateBPJSConfigInput) (dbgen.BpjsConfiguration, error) {
	ef, err := time.Parse("2006-01-02", in.EffectiveFrom)
	if err != nil {
		return dbgen.BpjsConfiguration{}, ErrInvalidInput
	}
	var capAmt pgtype.Numeric
	if in.WageCapAmount != nil && *in.WageCapAmount > 0 {
		capAmt = toNum(*in.WageCapAmount)
	}
	row, err := s.queries.CreateBPJSConfiguration(ctx, dbgen.CreateBPJSConfigurationParams{
		TenantID: tenantID, CompanyID: uuid.NullUUID{UUID: companyID, Valid: true}, ProgramCode: in.ProgramCode,
		EmployerRatePercent: toNum4(in.EmployerRatePercent), EmployeeRatePercent: toNum4(in.EmployeeRatePercent),
		WageCapAmount: capAmt, EffectiveFrom: pgtype.Date{Time: ef, Valid: true}, RegulationRef: optText(in.RegulationRef),
	})
	return row, mapPGErr(err)
}

type CreateAdjustmentInput struct {
	EmployeeID        uuid.UUID  `json:"employee_id" validate:"required"`
	PayrollPeriodID   uuid.UUID  `json:"payroll_period_id" validate:"required"`
	SalaryComponentID uuid.UUID  `json:"salary_component_id" validate:"required"`
	ReferenceSlipID   *uuid.UUID `json:"reference_slip_id"`
	AdjustmentType    string     `json:"adjustment_type" validate:"required,oneof=bonus retro_pay reimbursement deduction correction"`
	Amount            float64    `json:"amount" validate:"required"`
	Reason            string     `json:"reason" validate:"required,min=3,max=500"`
}

func (s *Service) CreateAdjustment(ctx context.Context, tenantID, companyID, actorID uuid.UUID, in CreateAdjustmentInput) (dbgen.PayrollAdjustment, error) {
	if in.Amount == 0 {
		return dbgen.PayrollAdjustment{}, ErrInvalidInput
	}
	var refSlip uuid.NullUUID
	if in.ReferenceSlipID != nil {
		refSlip = uuid.NullUUID{UUID: *in.ReferenceSlipID, Valid: true}
	}
	row, err := s.queries.CreatePayrollAdjustment(ctx, dbgen.CreatePayrollAdjustmentParams{
		TenantID: tenantID, CompanyID: companyID, EmployeeID: in.EmployeeID, PayrollPeriodID: in.PayrollPeriodID,
		SalaryComponentID: in.SalaryComponentID, ReferenceSlipID: refSlip, AdjustmentType: in.AdjustmentType,
		Amount: toNum(in.Amount), Reason: in.Reason, CreatedBy: uuid.NullUUID{UUID: actorID, Valid: true},
	})
	return row, mapPGErr(err)
}

// --- Payroll Periods & Runs ---

type CreatePeriodInput struct {
	Code      string `json:"code" validate:"required,min=2,max=32"`
	Name      string `json:"name" validate:"required,min=2,max=100"`
	StartDate string `json:"start_date" validate:"required"`
	EndDate   string `json:"end_date" validate:"required"`
	PayDate   string `json:"pay_date" validate:"required"`
}

func (s *Service) ListPeriods(ctx context.Context, tenantID, companyID uuid.UUID) ([]dbgen.PayrollPeriod, error) {
	return s.queries.ListPayrollPeriods(ctx, dbgen.ListPayrollPeriodsParams{TenantID: tenantID, CompanyID: companyID})
}

func (s *Service) CreatePeriod(ctx context.Context, tenantID, companyID uuid.UUID, in CreatePeriodInput) (dbgen.PayrollPeriod, error) {
	sd, err := time.Parse("2006-01-02", in.StartDate)
	if err != nil {
		return dbgen.PayrollPeriod{}, ErrInvalidInput
	}
	ed, err := time.Parse("2006-01-02", in.EndDate)
	if err != nil || ed.Before(sd) {
		return dbgen.PayrollPeriod{}, ErrInvalidInput
	}
	pd, err := time.Parse("2006-01-02", in.PayDate)
	if err != nil {
		return dbgen.PayrollPeriod{}, ErrInvalidInput
	}
	row, err := s.queries.CreatePayrollPeriod(ctx, dbgen.CreatePayrollPeriodParams{
		TenantID: tenantID, CompanyID: companyID, Upper: in.Code, Name: in.Name,
		StartDate: pgtype.Date{Time: sd, Valid: true}, EndDate: pgtype.Date{Time: ed, Valid: true},
		PayDate: pgtype.Date{Time: pd, Valid: true},
	})
	return row, mapPGErr(err)
}

type CreateRunInput struct {
	PayrollPeriodID uuid.UUID `json:"payroll_period_id" validate:"required"`
	RunCode         string    `json:"run_code" validate:"required,min=2,max=40"`
	RunType         string    `json:"run_type" validate:"omitempty,oneof=regular thr off_cycle final_settlement"`
	IncludeTHR      bool      `json:"include_thr"`
}

func (s *Service) CreateRun(ctx context.Context, tenantID, companyID, actorID uuid.UUID, in CreateRunInput) (dbgen.PayrollRun, error) {
	if in.RunType == "" {
		in.RunType = "regular"
	}
	if in.RunType == "thr" {
		in.IncludeTHR = true
	}
	row, err := s.queries.CreatePayrollRun(ctx, dbgen.CreatePayrollRunParams{
		TenantID: tenantID, CompanyID: companyID, PayrollPeriodID: in.PayrollPeriodID,
		Upper: in.RunCode, RunType: in.RunType, IncludeThr: in.IncludeTHR,
		CreatedBy: uuid.NullUUID{UUID: actorID, Valid: true},
	})
	return row, mapPGErr(err)
}

func (s *Service) ListRuns(ctx context.Context, tenantID, companyID uuid.UUID) ([]dbgen.PayrollRun, error) {
	return s.queries.ListPayrollRuns(ctx, dbgen.ListPayrollRunsParams{TenantID: tenantID, CompanyID: companyID})
}

func (s *Service) GetRun(ctx context.Context, tenantID, companyID, runID uuid.UUID) (dbgen.PayrollRun, error) {
	row, err := s.queries.GetPayrollRunByID(ctx, dbgen.GetPayrollRunByIDParams{ID: runID, TenantID: tenantID, CompanyID: companyID})
	if errors.Is(err, pgx.ErrNoRows) {
		return dbgen.PayrollRun{}, ErrNotFound
	}
	return row, err
}

// CalculateRun executes deterministic payroll calculation for all eligible employees in the period.
// Recalculable while status is draft/processing; strictly rejected once finalized.
func (s *Service) CalculateRun(ctx context.Context, tenantID, companyID, runID, actorID uuid.UUID) (dbgen.PayrollRun, error) {
	var updatedRun dbgen.PayrollRun
	err := s.tx.WithinTransaction(ctx, func(txCtx context.Context, q *dbgen.Queries) error {
		run, err := q.GetPayrollRunForUpdate(txCtx, dbgen.GetPayrollRunForUpdateParams{ID: runID, TenantID: tenantID, CompanyID: companyID})
		if err != nil {
			return ErrNotFound
		}
		if run.Status == "finalized" {
			return ErrFinalizedImmutable
		}
		if run.Status != "draft" && run.Status != "processing" {
			return ErrInvalidTransition
		}

		period, err := q.GetPayrollPeriodByID(txCtx, dbgen.GetPayrollPeriodByIDParams{ID: run.PayrollPeriodID, TenantID: tenantID, CompanyID: companyID})
		if err != nil {
			return ErrNotFound
		}

		// Clean previous draft slips cleanly for idempotent recalculation.
		if err := q.DeleteDraftSlipComponentsByRun(txCtx, dbgen.DeleteDraftSlipComponentsByRunParams{TenantID: tenantID, PayrollRunID: runID}); err != nil {
			return err
		}
		if err := q.DeleteDraftSlipsByRun(txCtx, dbgen.DeleteDraftSlipsByRunParams{TenantID: tenantID, PayrollRunID: runID}); err != nil {
			return err
		}
		if err := q.DeletePayrollRunEmployeesByRun(txCtx, dbgen.DeletePayrollRunEmployeesByRunParams{TenantID: tenantID, PayrollRunID: runID}); err != nil {
			return err
		}

		// Load effective-dated Tax & BPJS configs as of period.PayDate.
		dbTax, err := q.ListEffectiveTaxConfigs(txCtx, dbgen.ListEffectiveTaxConfigsParams{
			TenantID: tenantID, CompanyID: uuid.NullUUID{UUID: companyID, Valid: true},
			Scheme: "pph21_ter", EffectiveFrom: period.PayDate,
		})
		if err != nil {
			return err
		}
		brackets := make([]TaxBracket, 0, len(dbTax))
		for _, t := range dbTax {
			var maxInc *float64
			if t.MaxIncome.Valid {
				v := numFloat(t.MaxIncome)
				maxInc = &v
			}
			brackets = append(brackets, TaxBracket{
				ID: t.ID.String(), Scheme: t.Scheme, TERCategory: t.TerCategory.String,
				MinIncome: numFloat(t.MinIncome), MaxIncome: maxInc,
				RatePercent: numFloat(t.RatePercent), RegulationRef: t.RegulationRef.String,
			})
		}

		dbBPJS, err := q.ListEffectiveBPJSConfigs(txCtx, dbgen.ListEffectiveBPJSConfigsParams{
			TenantID: tenantID, CompanyID: uuid.NullUUID{UUID: companyID, Valid: true}, EffectiveFrom: period.PayDate,
		})
		if err != nil {
			return err
		}
		bpjsRates := make([]BPJSRate, 0, len(dbBPJS))
		for _, b := range dbBPJS {
			var capAmt *float64
			if b.WageCapAmount.Valid {
				v := numFloat(b.WageCapAmount)
				capAmt = &v
			}
			bpjsRates = append(bpjsRates, BPJSRate{
				ID: b.ID.String(), ProgramCode: b.ProgramCode,
				EmployerRatePercent: numFloat(b.EmployerRatePercent),
				EmployeeRatePercent: numFloat(b.EmployeeRatePercent),
				WageCapAmount:       capAmt, RegulationRef: b.RegulationRef.String,
			})
		}

		if len(bpjsRates) == 0 || len(brackets) == 0 {
			return fmt.Errorf("%w: configure effective PPh 21 TER and BPJS rates for the pay date", ErrInvalidInput)
		}

		assigns, err := q.ListActiveSalaryAssignmentsForPeriod(txCtx, dbgen.ListActiveSalaryAssignmentsForPeriodParams{
			TenantID: tenantID, CompanyID: companyID,
			EffectiveTo: period.StartDate, EffectiveFrom: period.EndDate,
		})
		if err != nil {
			return err
		}

		if len(assigns) == 0 {
			return fmt.Errorf("%w: no eligible salary assignments", ErrInvalidInput)
		}
		seenEmp := make(map[uuid.UUID]bool)
		totalGross, totalDed, totalNet := 0.0, 0.0, 0.0
		seq := 0
		for _, a := range assigns {
			start, end := period.StartDate.Time, period.EndDate.Time
			if a.HireDate.Time.After(start) {
				start = a.HireDate.Time
			}
			if a.TerminationDate.Valid && a.TerminationDate.Time.Before(end) {
				end = a.TerminationDate.Time
			}
			if seenEmp[a.EmployeeID] || a.EffectiveFrom.Time.After(start) || (a.EffectiveTo.Valid && a.EffectiveTo.Time.Before(end)) {
				return fmt.Errorf("%w: review salary changes for %s; one assignment must cover the employed dates", ErrInvalidInput, a.EmployeeNumber)
			}
			seenEmp[a.EmployeeID] = true
			seq++

			if _, err := q.InsertPayrollRunEmployee(txCtx, dbgen.InsertPayrollRunEmployeeParams{
				TenantID: tenantID, PayrollRunID: runID, EmployeeID: a.EmployeeID,
				SalaryAssignmentID: a.ID, Status: "calculated",
			}); err != nil {
				return err
			}

			structRows, err := q.ListStructureComponentsWithDetails(txCtx, dbgen.ListStructureComponentsWithDetailsParams{
				TenantID: tenantID, SalaryStructureID: a.SalaryStructureID,
			})
			if err != nil {
				return err
			}
			baseVal := numFloat(a.BaseSalary)
			structItems := make([]ComponentInput, 0, len(structRows))
			for _, sr := range structRows {
				amt := numFloat(sr.Amount)
				if sr.CalculationType == "percent_of_base" && sr.Percentage.Valid {
					amt = baseVal * (numFloat(sr.Percentage) / 100.0)
				}
				structItems = append(structItems, ComponentInput{
					ComponentID: sr.SalaryComponentID.String(), Code: sr.ComponentCode, Name: sr.ComponentName,
					ComponentType: sr.ComponentType, Amount: amt, IsTaxable: sr.IsTaxable,
					IsFixedForTHR: sr.IsFixedForThr, IsBPJSBase: sr.IsBpjsBase,
				})
			}

			otMins, err := q.SumEmployeeOvertimeMinutesForPeriod(txCtx, dbgen.SumEmployeeOvertimeMinutesForPeriodParams{
				TenantID: tenantID, CompanyID: companyID, EmployeeID: a.EmployeeID,
				WorkDate: period.StartDate, WorkDate_2: period.EndDate,
			})
			if err != nil {
				return err
			}
			unpaidNum, err := q.SumEmployeeUnpaidLeaveDaysForPeriod(txCtx, dbgen.SumEmployeeUnpaidLeaveDaysForPeriodParams{
				TenantID: tenantID, CompanyID: companyID, EmployeeID: a.EmployeeID,
				LeaveDate: period.StartDate, LeaveDate_2: period.EndDate,
			})
			if err != nil {
				return err
			}
			adjRows, err := q.ListPendingAdjustmentsForEmployeePeriod(txCtx, dbgen.ListPendingAdjustmentsForEmployeePeriodParams{
				TenantID: tenantID, CompanyID: companyID, EmployeeID: a.EmployeeID, PayrollPeriodID: period.ID,
			})
			if err != nil {
				return err
			}
			adjs := make([]ComponentInput, 0, len(adjRows))
			for _, ar := range adjRows {
				adjs = append(adjs, ComponentInput{
					AdjustmentID: ar.ID.String(),
					ComponentID:  ar.SalaryComponentID.String(), Code: ar.ComponentCode, Name: ar.ComponentName,
					ComponentType: ar.ComponentType, Amount: numFloat(ar.Amount), IsTaxable: ar.IsTaxable,
				})
			}

			var termDate *time.Time
			if a.TerminationDate.Valid {
				t := a.TerminationDate.Time
				termDate = &t
			}
			ptkp := "TK/0"
			if a.PtkpStatus != "" {
				ptkp = a.PtkpStatus
			}

			calc := Calculate(CalculationInput{
				BaseSalary:      baseVal,
				PTKPStatus:      ptkp,
				TaxMethod:       a.TaxMethod,
				PeriodStart:     period.StartDate.Time,
				PeriodEnd:       period.EndDate.Time,
				HireDate:        a.HireDate.Time,
				TerminationDate: termDate,
				UnpaidLeaveDays: numFloat(unpaidNum),
				OvertimeMinutes: int(otMins),
				IncludeTHR:      run.IncludeThr,
				StructureItems:  structItems,
				Adjustments:     adjs,
				TaxBrackets:     brackets,
				BPJSRates:       bpjsRates,
				RoundingStep:    1,
			})

			if calc.TaxConfigID == "" {
				return fmt.Errorf("%w: no matching TER bracket for %s (category %s)", ErrInvalidInput, a.EmployeeNumber, calc.TERCategory)
			}
			snapJSON, err := json.Marshal(calc)
			if err != nil {
				return err
			}
			slipNum := fmt.Sprintf("SLP-%s-%04d", run.RunCode, seq)
			slip, err := q.InsertSalarySlip(txCtx, dbgen.InsertSalarySlipParams{
				TenantID: tenantID, CompanyID: companyID, PayrollRunID: runID, PayrollPeriodID: period.ID,
				EmployeeID: a.EmployeeID, SalaryStructureID: a.SalaryStructureID, SlipNumber: slipNum,
				Currency: a.Currency, PtkpStatusSnapshot: ptkp, TaxMethodSnapshot: a.TaxMethod,
				WorkingDays: toNum(calc.WorkingDays), PaidDays: toNum(calc.PaidDays), BaseSalary: toNum(calc.ProratedBase),
				ThrAmount: toNum(calc.THRAmount), GrossPay: toNum(calc.GrossPay), TotalDeductions: toNum(calc.TotalDeductions),
				Pph21Tax: toNum(calc.PPh21Tax), BpjsEmployeeTotal: toNum(calc.BPJSEmployeeTotal),
				BpjsEmployerTotal: toNum(calc.BPJSEmployerTotal), NetPay: toNum(calc.NetPay),
				CalculationSnapshot: snapJSON,
			})
			if err != nil {
				return mapPGErr(err)
			}
			for _, ln := range calc.Lines {
				var cid uuid.NullUUID
				if ln.ComponentID != "" {
					if parsed, err := uuid.Parse(ln.ComponentID); err == nil {
						cid = uuid.NullUUID{UUID: parsed, Valid: true}
					}
				}
				if _, err := q.InsertSalarySlipComponent(txCtx, dbgen.InsertSalarySlipComponentParams{
					TenantID: tenantID, SalarySlipID: slip.ID, SalaryComponentID: cid,
					ComponentCode: ln.Code, ComponentName: ln.Name, ComponentType: ln.ComponentType, Amount: toNum(ln.Amount),
				}); err != nil {
					return err
				}
			}

			totalGross += calc.GrossPay
			totalDed += calc.TotalDeductions
			totalNet += calc.NetPay
		}

		updatedRun, err = q.UpdatePayrollRunTotalsAndStatus(txCtx, dbgen.UpdatePayrollRunTotalsAndStatusParams{
			ID: runID, TenantID: tenantID, CompanyID: companyID,
			TotalGross: toNum(totalGross), TotalDeductions: toNum(totalDed), TotalNet: toNum(totalNet),
			Status: "processing",
		})
		return err
	})
	if err == nil {
		s.audit.Record(ctx, nil, security.AuditEvent{
			TenantID: tenantID, CompanyID: &companyID, ActorUserID: &actorID,
			Action: "payroll.run.calculate", EntityType: "payroll_run", EntityID: &runID,
			ChangedFields: map[string]any{"total_gross": numFloat(updatedRun.TotalGross), "total_net": numFloat(updatedRun.TotalNet)},
		})
	}
	return updatedRun, err
}

func (s *Service) TransitionRun(ctx context.Context, tenantID, companyID, runID, actorID uuid.UUID, targetStatus string) (dbgen.PayrollRun, error) {
	var updated dbgen.PayrollRun
	err := s.tx.WithinTransaction(ctx, func(txCtx context.Context, q *dbgen.Queries) error {
		run, err := q.GetPayrollRunForUpdate(txCtx, dbgen.GetPayrollRunForUpdateParams{ID: runID, TenantID: tenantID, CompanyID: companyID})
		if err != nil {
			return ErrNotFound
		}
		if run.Status == "finalized" {
			return ErrFinalizedImmutable
		}
		valid := (targetStatus == "pending_approval" && run.Status == "processing") ||
			(targetStatus == "approved" && run.Status == "pending_approval") ||
			(targetStatus == "finalized" && run.Status == "approved") ||
			(targetStatus == "cancelled" && run.Status != "finalized")
		if !valid {
			return ErrInvalidTransition
		}

		var finBy uuid.NullUUID
		var totals dbgen.CheckCalculatedRunRow
		if targetStatus != "cancelled" {
			totals, err = q.CheckCalculatedRun(txCtx, dbgen.CheckCalculatedRunParams{
				TenantID: tenantID, CompanyID: companyID, PayrollRunID: runID, EngineVersion: EngineVersion,
			})
			if errors.Is(err, pgx.ErrNoRows) {
				return fmt.Errorf("%w: missing or inconsistent slips; recalculate or replace the run", ErrConflict)
			}
			if err != nil {
				return err
			}
		}
		if targetStatus == "finalized" {
			finBy = uuid.NullUUID{UUID: actorID, Valid: true}
			finalized, err := q.FinalizeSlipsByRun(txCtx, dbgen.FinalizeSlipsByRunParams{TenantID: tenantID, CompanyID: companyID, PayrollRunID: runID})
			if err != nil {
				return err
			}
			if finalized != totals.SlipCount {
				return fmt.Errorf("%w: calculated slips have changed; replace the run", ErrConflict)
			}
			applied, err := q.MarkAdjustmentsApplied(txCtx, dbgen.MarkAdjustmentsAppliedParams{
				TenantID: tenantID, CompanyID: companyID, PayrollRunID: runID,
			})
			if err != nil {
				return err
			}
			if applied != totals.AdjustmentCount {
				return fmt.Errorf("%w: calculated adjustments have changed; replace the run", ErrConflict)
			}
		}

		updated, err = q.UpdatePayrollRunTotalsAndStatus(txCtx, dbgen.UpdatePayrollRunTotalsAndStatusParams{
			ID: runID, TenantID: tenantID, CompanyID: companyID,
			TotalGross: run.TotalGross, TotalDeductions: run.TotalDeductions, TotalNet: run.TotalNet,
			Status: targetStatus, FinalizedBy: finBy,
		})
		return err
	})
	if err == nil {
		s.audit.Record(ctx, nil, security.AuditEvent{
			TenantID: tenantID, CompanyID: &companyID, ActorUserID: &actorID,
			Action: "payroll.run." + targetStatus, EntityType: "payroll_run", EntityID: &runID,
			ChangedFields: map[string]any{"status": targetStatus},
		})
	}
	return updated, err
}

// --- Payslips ---

type SlipDetail struct {
	Slip       dbgen.SalarySlip            `json:"slip"`
	Components []dbgen.SalarySlipComponent `json:"components"`
}

func (s *Service) ListSlips(ctx context.Context, tenantID, companyID uuid.UUID, runID, empID *uuid.UUID, limit, offset int32) ([]dbgen.SalarySlip, error) {
	if limit <= 0 || limit > 200 {
		limit = 25
	}
	return s.queries.ListSalarySlips(ctx, dbgen.ListSalarySlipsParams{
		VisibleIds: iam.VisibleIDs(ctx),
		TenantID:   tenantID, CompanyID: companyID, PayrollRunID: optUUID(runID), EmployeeID: optUUID(empID),
		Limit: limit, Offset: offset,
	})
}

func (s *Service) GetSlipDetail(ctx context.Context, tenantID, companyID, slipID uuid.UUID) (SlipDetail, error) {
	slip, err := s.queries.GetSalarySlipByID(ctx, dbgen.GetSalarySlipByIDParams{ID: slipID, TenantID: tenantID, CompanyID: companyID})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return SlipDetail{}, ErrNotFound
		}
		return SlipDetail{}, err
	}
	comps, err := s.queries.ListSalarySlipComponents(ctx, dbgen.ListSalarySlipComponentsParams{TenantID: tenantID, SalarySlipID: slipID})
	if err != nil {
		return SlipDetail{}, err
	}
	return SlipDetail{Slip: slip, Components: comps}, nil
}

// --- Helpers ---

func optUUID(v *uuid.UUID) uuid.NullUUID {
	if v == nil {
		return uuid.NullUUID{}
	}
	return uuid.NullUUID{UUID: *v, Valid: true}
}

func optText(v *string) pgtype.Text {
	if v == nil || strings.TrimSpace(*v) == "" {
		return pgtype.Text{}
	}
	return pgtype.Text{String: strings.TrimSpace(*v), Valid: true}
}

func toNum(f float64) pgtype.Numeric {
	var n pgtype.Numeric
	_ = n.Scan(fmt.Sprintf("%.2f", f))
	return n
}

func toNum4(f float64) pgtype.Numeric {
	var n pgtype.Numeric
	_ = n.Scan(fmt.Sprintf("%.4f", f))
	return n
}

func numFloat(n pgtype.Numeric) float64 {
	if !n.Valid {
		return 0
	}
	v, _ := n.Float64Value()
	return v.Float64
}

func mapPGErr(err error) error {
	if err == nil {
		return nil
	}
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		switch pgErr.Code {
		case "23505", "23P01":
			return fmt.Errorf("%w: %s", ErrConflict, pgErr.ConstraintName)
		case "23503", "23514":
			return fmt.Errorf("%w: %s", ErrInvalidInput, pgErr.ConstraintName)
		}
	}
	return err
}
