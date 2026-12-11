package httptransport

import (
	"context"
	"errors"
	"net/http"

	"github.com/danday-git/hris-platform/internal/config"
	"github.com/go-chi/chi/v5"
	"github.com/rs/zerolog"
)

// Server wraps net/http.Server with configured timeouts and graceful shutdown.
type Server struct {
	httpServer *http.Server
	logger     zerolog.Logger
	cfg        config.HTTPConfig
}

// NewServer creates a configured HTTP server bound to router.
func NewServer(cfg config.HTTPConfig, router http.Handler, logger zerolog.Logger) *Server {
	return &Server{
		httpServer: &http.Server{
			Addr:              cfg.Addr(),
			Handler:           router,
			ReadTimeout:       cfg.ReadTimeout,
			ReadHeaderTimeout: cfg.ReadTimeout,
			WriteTimeout:      cfg.WriteTimeout,
			IdleTimeout:       cfg.IdleTimeout,
		},
		logger: logger,
		cfg:    cfg,
	}
}

// NewRouter creates the base chi router with consistent JSON 404/405 handlers.
func NewRouter() *chi.Mux {
	r := chi.NewRouter()
	r.NotFound(func(w http.ResponseWriter, req *http.Request) {
		WriteError(w, req, http.StatusNotFound, "NOT_FOUND", "The requested resource was not found.", nil)
	})
	r.MethodNotAllowed(func(w http.ResponseWriter, req *http.Request) {
		WriteError(w, req, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "HTTP method not allowed for this route.", nil)
	})
	return r
}

// Start begins listening until Shutdown is called or a fatal error occurs.
func (s *Server) Start() error {
	s.logger.Info().Str("addr", s.cfg.Addr()).Msg("http server listening")
	if err := s.httpServer.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}

// Shutdown drains in-flight requests within the configured shutdown timeout.
func (s *Server) Shutdown(ctx context.Context) error {
	shutdownCtx, cancel := context.WithTimeout(ctx, s.cfg.ShutdownTimeout)
	defer cancel()
	s.logger.Info().Dur("timeout", s.cfg.ShutdownTimeout).Msg("http server shutting down")
	return s.httpServer.Shutdown(shutdownCtx)
}
