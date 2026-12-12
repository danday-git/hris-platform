package attendance

import (
	"math"
	"sort"
	"time"
)

// ShiftSpec holds the shift parameters needed by the pure calculation engine.
type ShiftSpec struct {
	StartHour            int
	StartMinute          int
	EndHour              int
	EndMinute            int
	IsOvernight          bool
	BreakDurationMinutes int
	GraceLateMinutes     int
	GraceEarlyOutMinutes int
	Timezone             string
}

// PolicySpec holds per-company or per-employee attendance policy knobs.
type PolicySpec struct {
	MinWorkMinutesFullDay int
	MinWorkMinutesHalfDay int
	AllowMultipleCheckins bool
	RequireGeofence       bool
	OvertimeThresholdMins int    // extra minutes past scheduled work before OT counts
	RoundingMinutes       int    // e.g. 5 or 15; 0 disables rounding
	MissingCheckoutAction string // "flag_exception" (default), "half_day", "absent"
}

// RawPunch is a single immutable raw check-in or check-out event.
type RawPunch struct {
	LogType   string // "in" | "out"
	PunchedAt time.Time
}

// EvaluationInput bundles all inputs for evaluating a single employee work_date.
type EvaluationInput struct {
	WorkDate         time.Time // date-only (YYYY-MM-DD)
	Shift            ShiftSpec
	Policy           PolicySpec
	Punches          []RawPunch
	IsHoliday        bool
	IsRestDay        bool
	HasApprovedLeave bool
}

// EvaluationResult is the deterministic output of the attendance calculation engine.
type EvaluationResult struct {
	FirstCheckInAt    *time.Time
	LastCheckOutAt    *time.Time
	WorkedMinutes     int
	LateMinutes       int
	EarlyLeaveMinutes int
	OvertimeMinutes   int
	Status            string // present | absent | half_day | on_leave | holiday | rest_day
	Exceptions        []string
}

// ShiftWindow returns the scheduled [start, end] instants in the shift's IANA timezone for workDate.
// For overnight shifts (e.g. 22:00 -> 06:00), end falls on workDate + 1 day.
func ShiftWindow(workDate time.Time, shift ShiftSpec) (time.Time, time.Time) {
	loc, err := time.LoadLocation(shift.Timezone)
	if err != nil || loc == nil {
		loc = time.UTC
	}
	y, m, d := workDate.Date()
	start := time.Date(y, m, d, shift.StartHour, shift.StartMinute, 0, 0, loc)
	end := time.Date(y, m, d, shift.EndHour, shift.EndMinute, 0, 0, loc)
	if shift.IsOvernight || !end.After(start) {
		end = end.AddDate(0, 0, 1)
	}
	return start, end
}

// AnchorWorkDate resolves which local work_date a punch belongs to, accounting for overnight shifts.
// If an employee on an overnight shift (e.g. 22:00-06:00) punches OUT at 06:05, it anchors to the previous day.
func AnchorWorkDate(punchedAt time.Time, logType string, shift ShiftSpec) time.Time {
	loc, err := time.LoadLocation(shift.Timezone)
	if err != nil || loc == nil {
		loc = time.UTC
	}
	local := punchedAt.In(loc)
	y, m, d := local.Date()
	anchor := time.Date(y, m, d, 0, 0, 0, 0, time.UTC)

	if shift.IsOvernight {
		// Punches in the morning window (before end_time + 4h buffer) belong to the previous day's shift.
		cutoff := time.Date(y, m, d, shift.EndHour, shift.EndMinute, 0, 0, loc).Add(4 * time.Hour)
		if local.Before(cutoff) && (logType == "out" || local.Hour() < shift.StartHour) {
			anchor = anchor.AddDate(0, 0, -1)
		}
	}
	return anchor
}

// Evaluate computes daily attendance metrics, status, and exceptions from raw punches, shift, and policy.
func Evaluate(in EvaluationInput) EvaluationResult {
	res := EvaluationResult{Exceptions: []string{}}
	if in.HasApprovedLeave {
		res.Status = "on_leave"
		return res
	}
	if in.IsHoliday && len(in.Punches) == 0 {
		res.Status = "holiday"
		return res
	}
	if in.IsRestDay && len(in.Punches) == 0 {
		res.Status = "rest_day"
		return res
	}
	if len(in.Punches) == 0 {
		res.Status = "absent"
		return res
	}

	punches := make([]RawPunch, len(in.Punches))
	copy(punches, in.Punches)
	sort.Slice(punches, func(i, j int) bool { return punches[i].PunchedAt.Before(punches[j].PunchedAt) })

	var firstIn, lastOut *time.Time
	totalWorked := 0
	var openIn *time.Time

	for i := range punches {
		p := punches[i]
		if p.LogType == "in" {
			if firstIn == nil {
				t := p.PunchedAt
				firstIn = &t
			}
			if openIn == nil {
				t := p.PunchedAt
				openIn = &t
			}
		} else if p.LogType == "out" {
			t := p.PunchedAt
			lastOut = &t
			if openIn != nil && t.After(*openIn) {
				totalWorked += int(t.Sub(*openIn).Minutes())
				openIn = nil
			}
		}
	}

	res.FirstCheckInAt = firstIn
	res.LastCheckOutAt = lastOut

	shiftStart, shiftEnd := ShiftWindow(in.WorkDate, in.Shift)
	scheduledGross := int(shiftEnd.Sub(shiftStart).Minutes())
	scheduledNet := scheduledGross - in.Shift.BreakDurationMinutes
	if scheduledNet < 0 {
		scheduledNet = scheduledGross
	}

	// Late arrival calculation with grace period.
	if firstIn != nil && firstIn.After(shiftStart) {
		rawLate := int(firstIn.Sub(shiftStart).Minutes())
		if rawLate > in.Shift.GraceLateMinutes {
			res.LateMinutes = roundMinutes(rawLate, in.Policy.RoundingMinutes)
			res.Exceptions = append(res.Exceptions, "late_arrival")
		}
	}

	// Missing check-out handling according to configured policy.
	if firstIn != nil && (lastOut == nil || openIn != nil) {
		res.Exceptions = append(res.Exceptions, "missing_checkout")
		if lastOut == nil {
			switch in.Policy.MissingCheckoutAction {
			case "absent":
				res.Status = "absent"
			case "half_day":
				res.Status = "half_day"
			default:
				res.Status = "present"
			}
			return res
		}
	}

	// Deduct break only for single continuous IN/OUT pair longer than break duration.
	inCount := 0
	for _, p := range punches {
		if p.LogType == "in" {
			inCount++
		}
	}
	if inCount == 1 && totalWorked > in.Shift.BreakDurationMinutes && in.Shift.BreakDurationMinutes > 0 {
		totalWorked -= in.Shift.BreakDurationMinutes
	}
	if totalWorked < 0 {
		totalWorked = 0
	}
	res.WorkedMinutes = roundMinutes(totalWorked, in.Policy.RoundingMinutes)

	// Early departure calculation with grace period.
	if lastOut != nil && lastOut.Before(shiftEnd) {
		rawEarly := int(shiftEnd.Sub(*lastOut).Minutes())
		if rawEarly > in.Shift.GraceEarlyOutMinutes {
			res.EarlyLeaveMinutes = roundMinutes(rawEarly, in.Policy.RoundingMinutes)
			res.Exceptions = append(res.Exceptions, "early_departure")
		}
	}

	// Overtime calculation against scheduled net minutes + configured threshold.
	if res.WorkedMinutes > scheduledNet+in.Policy.OvertimeThresholdMins {
		res.OvertimeMinutes = roundMinutes(res.WorkedMinutes-scheduledNet, in.Policy.RoundingMinutes)
	}

	// Holiday worked counts as holiday with overtime; otherwise classify by policy work-minute thresholds.
	if in.IsHoliday {
		res.Status = "holiday"
		res.OvertimeMinutes = res.WorkedMinutes
		return res
	}
	fullMin := in.Policy.MinWorkMinutesFullDay
	if fullMin <= 0 {
		fullMin = 480
	}
	halfMin := in.Policy.MinWorkMinutesHalfDay
	if halfMin <= 0 {
		halfMin = 240
	}
	switch {
	case res.WorkedMinutes >= fullMin:
		res.Status = "present"
	case res.WorkedMinutes >= halfMin:
		res.Status = "half_day"
	default:
		res.Status = "absent"
	}
	return res
}

func roundMinutes(mins, step int) int {
	if step <= 1 || mins <= 0 {
		return mins
	}
	return int(math.Round(float64(mins)/float64(step))) * step
}

// DistanceMeters computes Haversine great-circle distance in meters between two WGS84 coordinates.
func DistanceMeters(lat1, lon1, lat2, lon2 float64) float64 {
	const earthRadiusM = 6371000.0
	rad := math.Pi / 180.0
	dLat := (lat2 - lat1) * rad
	dLon := (lon2 - lon1) * rad
	a := math.Sin(dLat/2)*math.Sin(dLat/2) +
		math.Cos(lat1*rad)*math.Cos(lat2*rad)*math.Sin(dLon/2)*math.Sin(dLon/2)
	return earthRadiusM * 2 * math.Atan2(math.Sqrt(a), math.Sqrt(1-a))
}
