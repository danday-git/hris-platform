package httptransport

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// Envelope is the standard JSON response wrapper for all /api/v1 endpoints.
type Envelope struct {
	Success   bool       `json:"success"`
	Data      any        `json:"data,omitempty"`
	Meta      *Meta      `json:"meta,omitempty"`
	Error     *APIError  `json:"error,omitempty"`
	RequestID string     `json:"request_id,omitempty"`
	Timestamp time.Time  `json:"timestamp"`
}

// Meta carries pagination, sorting, and filter metadata for list responses.
type Meta struct {
	Page       int               `json:"page,omitempty"`
	PerPage    int               `json:"per_page,omitempty"`
	Total      int64             `json:"total,omitempty"`
	TotalPages int64             `json:"total_pages,omitempty"`
	Sort       string            `json:"sort,omitempty"`
	Order      string            `json:"order,omitempty"`
	Filters    map[string]string `json:"filters,omitempty"`
}

// APIError is the consistent error payload returned on 4xx/5xx responses.
type APIError struct {
	Code    string            `json:"code"`
	Message string            `json:"message"`
	Details map[string]string `json:"details,omitempty"`
}

// ListQuery encapsulates standardized pagination, sorting, and filtering parameters.
type ListQuery struct {
	Page    int
	PerPage int
	Offset  int
	Sort    string
	Order   string // asc | desc
	Filters map[string]string
}

// ParseListQuery extracts standardized ?page=&per_page=&sort=&order=&filter[k]=v query parameters.
// allowedSorts restricts sortable columns to prevent SQL injection.
func ParseListQuery(r *http.Request, defaultSort string, allowedSorts []string, allowedFilters []string) ListQuery {
	q := r.URL.Query()

	page := 1
	if v, err := strconv.Atoi(q.Get("page")); err == nil && v >= 1 {
		page = v
	}
	perPage := 20
	if v, err := strconv.Atoi(q.Get("per_page")); err == nil && v >= 1 {
		if v > 100 {
			v = 100
		}
		perPage = v
	}

	sortCol := defaultSort
	if reqSort := strings.TrimSpace(q.Get("sort")); reqSort != "" {
		for _, a := range allowedSorts {
			if reqSort == a {
				sortCol = reqSort
				break
			}
		}
	}

	order := "desc"
	if strings.EqualFold(q.Get("order"), "asc") {
		order = "asc"
	}

	allowedFilterSet := make(map[string]struct{}, len(allowedFilters))
	for _, f := range allowedFilters {
		allowedFilterSet[f] = struct{}{}
	}
	filters := make(map[string]string)
	for key, vals := range q {
		if len(vals) == 0 || strings.TrimSpace(vals[0]) == "" {
			continue
		}
		// Supports both filter[status]=active and direct ?status=active for whitelisted keys.
		name := key
		if strings.HasPrefix(key, "filter[") && strings.HasSuffix(key, "]") {
			name = key[len("filter[") : len(key)-1]
		}
		if _, ok := allowedFilterSet[name]; ok {
			filters[name] = strings.TrimSpace(vals[0])
		}
	}

	return ListQuery{
		Page:    page,
		PerPage: perPage,
		Offset:  (page - 1) * perPage,
		Sort:    sortCol,
		Order:   order,
		Filters: filters,
	}
}

// BuildMeta creates pagination metadata from a ListQuery and total count.
func (lq ListQuery) BuildMeta(total int64) *Meta {
	totalPages := (total + int64(lq.PerPage) - 1) / int64(lq.PerPage)
	return &Meta{
		Page:       lq.Page,
		PerPage:    lq.PerPage,
		Total:      total,
		TotalPages: totalPages,
		Sort:       lq.Sort,
		Order:      lq.Order,
		Filters:    lq.Filters,
	}
}

// WriteJSON sends a standard success envelope.
func WriteJSON(w http.ResponseWriter, r *http.Request, status int, data any, meta *Meta) {
	writeEnvelope(w, status, Envelope{
		Success:   status >= 200 && status < 300,
		Data:      data,
		Meta:      meta,
		RequestID: RequestIDFromContext(r.Context()),
		Timestamp: time.Now().UTC(),
	})
}

// WriteError sends a standard error envelope.
func WriteError(w http.ResponseWriter, r *http.Request, status int, code, message string, details map[string]string) {
	writeEnvelope(w, status, Envelope{
		Success: false,
		Error: &APIError{
			Code:    code,
			Message: message,
			Details: details,
		},
		RequestID: RequestIDFromContext(r.Context()),
		Timestamp: time.Now().UTC(),
	})
}

func writeEnvelope(w http.ResponseWriter, status int, env Envelope) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(env)
}
