package middleware

import (
	"net/http"
	"time"

	"github.com/danday-git/hris-platform/internal/infrastructure/logging"
	"github.com/danday-git/hris-platform/internal/infrastructure/metrics"
	httptransport "github.com/danday-git/hris-platform/internal/transport/http"
	"github.com/rs/zerolog"
)

type statusRecorder struct {
	http.ResponseWriter
	status int
	bytes  int
}

func (sr *statusRecorder) WriteHeader(code int) {
	sr.status = code
	sr.ResponseWriter.WriteHeader(code)
}

func (sr *statusRecorder) Write(b []byte) (int, error) {
	n, err := sr.ResponseWriter.Write(b)
	sr.bytes += n
	return n, err
}

// StructuredLogger attaches a request-scoped zerolog.Logger, emits structured access logs, and records metrics.
func StructuredLogger(baseLogger zerolog.Logger, collector *metrics.Collector) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			start := time.Now()
			if collector != nil {
				collector.IncInFlight()
				defer collector.DecInFlight()
			}

			reqID := httptransport.RequestIDFromContext(r.Context())
			reqLogger := baseLogger.With().
				Str("request_id", reqID).
				Str("method", r.Method).
				Str("path", r.URL.Path).
				Logger()

			rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
			next.ServeHTTP(rec, r.WithContext(logging.WithContext(r.Context(), reqLogger)))

			duration := time.Since(start)
			if collector != nil {
				collector.RecordRequest(rec.status, duration)
			}

			ev := reqLogger.Info()
			if rec.status >= 500 {
				ev = reqLogger.Error()
			} else if rec.status >= 400 {
				ev = reqLogger.Warn()
			}
			ev.
				Int("status", rec.status).
				Int("bytes", rec.bytes).
				Float64("duration_ms", float64(duration.Microseconds())/1000.0).
				Str("remote_addr", r.RemoteAddr).
				Str("user_agent", r.UserAgent()).
				Msg("http request")
		})
	}
}
