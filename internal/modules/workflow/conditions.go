package workflow

import (
	"fmt"
	"strconv"
	"strings"

	dbgen "github.com/danday-git/hris-platform/internal/db/gen"
)

// EvaluateConditions checks whether all workflow_conditions attached to a step match the submission payload.
// A step with zero conditions always matches.
func EvaluateConditions(conditions []dbgen.WorkflowCondition, payload map[string]any) bool {
	for _, c := range conditions {
		val, exists := payload[c.FieldName]
		if !exists {
			return false
		}
		if !matchCondition(val, c.Operator, c.ComparisonValue) {
			return false
		}
	}
	return true
}

func matchCondition(actual any, operator, expected string) bool {
	actualStr := strings.TrimSpace(fmt.Sprintf("%v", actual))
	exp := strings.TrimSpace(expected)

	switch operator {
	case "eq":
		return strings.EqualFold(actualStr, exp)
	case "neq":
		return !strings.EqualFold(actualStr, exp)
	case "in":
		for _, item := range strings.Split(exp, ",") {
			if strings.EqualFold(actualStr, strings.TrimSpace(item)) {
				return true
			}
		}
		return false
	case "gt", "gte", "lt", "lte":
		aNum, errA := strconv.ParseFloat(actualStr, 64)
		eNum, errE := strconv.ParseFloat(exp, 64)
		if errA != nil || errE != nil {
			return false
		}
		switch operator {
		case "gt":
			return aNum > eNum
		case "gte":
			return aNum >= eNum
		case "lt":
			return aNum < eNum
		case "lte":
			return aNum <= eNum
		}
	}
	return false
}
