package leave

import (
	"errors"
	"math"
	"time"
)

type DayBreakdown struct {
	Date          time.Time
	Portion       float64 // 1.0 or 0.5
	HalfDayPeriod string  // "", "morning", "afternoon"
}

// CalculateDays expands [startDate, endDate] into billable leave days, skipping weekends and company holidays
// unless explicitly included by policy.
func CalculateDays(
	startDate, endDate time.Time,
	holidays map[string]bool,
	isHalfDay bool,
	halfDayPeriod string,
	includeWeekends, includeHolidays bool,
) ([]DayBreakdown, float64, error) {
	if endDate.Before(startDate) {
		return nil, 0, errors.New("end_date must be on or after start_date")
	}
	if isHalfDay && !startDate.Equal(endDate) {
		return nil, 0, errors.New("half-day leave must be for a single date")
	}
	if isHalfDay && halfDayPeriod == "" {
		halfDayPeriod = "morning"
	}

	var days []DayBreakdown
	total := 0.0
	for cur := startDate; !cur.After(endDate); cur = cur.AddDate(0, 0, 1) {
		wd := cur.Weekday()
		if !includeWeekends && (wd == time.Saturday || wd == time.Sunday) {
			continue
		}
		if !includeHolidays && holidays[cur.Format("2006-01-02")] {
			continue
		}
		portion := 1.0
		period := ""
		if isHalfDay {
			portion = 0.5
			period = halfDayPeriod
		}
		days = append(days, DayBreakdown{Date: cur, Portion: portion, HalfDayPeriod: period})
		total += portion
	}
	if len(days) == 0 {
		return nil, 0, errors.New("selected date range contains zero working leave days")
	}
	return days, round2(total), nil
}

// ComputeAccrual calculates the periodic accrual increment for a leave policy frequency.
func ComputeAccrual(annualAllocation float64, frequency string) float64 {
	if annualAllocation <= 0 {
		return 0
	}
	switch frequency {
	case "monthly":
		return round2(annualAllocation / 12.0)
	case "biweekly":
		return round2(annualAllocation / 26.0)
	case "annual":
		return round2(annualAllocation)
	default:
		return 0
	}
}

// ComputeCarryForward caps unused balance at the leave type's max_carry_forward_days.
func ComputeCarryForward(remainingDays, maxCarryForward float64, allowCarryForward bool) float64 {
	if !allowCarryForward || remainingDays <= 0 {
		return 0
	}
	if maxCarryForward > 0 && remainingDays > maxCarryForward {
		return round2(maxCarryForward)
	}
	return round2(remainingDays)
}

func round2(v float64) float64 {
	return math.Round(v*100) / 100
}
