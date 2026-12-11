package middleware

import (
	"net/http"
	"strings"

	httptransport "github.com/danday-git/hris-platform/internal/transport/http"
	"github.com/google/uuid"
)

const HeaderRequestID = "X-Request-ID"

// RequestID ensures every request carries a unique X-Request-ID in both context and response headers.
func RequestID(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id := strings.TrimSpace(r.Header.Get(HeaderRequestID))
		if id == "" || len(id) > 128 {
			id = uuid.NewString()
		}
		w.Header().Set(HeaderRequestID, id)
		ctx := httptransport.WithRequestID(r.Context(), id)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}
