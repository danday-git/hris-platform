package middleware

import (
	"fmt"
	"net/http"
	"runtime/debug"

	"github.com/danday-git/hris-platform/internal/infrastructure/logging"
	httptransport "github.com/danday-git/hris-platform/internal/transport/http"
)

// Recovery catches panics in downstream handlers, logs the stack trace, and returns a standard 500 envelope.
func Recovery(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if rec := recover(); rec != nil {
				logger := logging.FromContext(r.Context())
				logger.Error().
					Str("panic", fmt.Sprint(rec)).
					Bytes("stack", debug.Stack()).
					Msg("panic recovered in http handler")

				httptransport.WriteError(
					w,
					r,
					http.StatusInternalServerError,
					"INTERNAL_ERROR",
					"An unexpected internal error occurred.",
					nil,
				)
			}
		}()
		next.ServeHTTP(w, r)
	})
}
