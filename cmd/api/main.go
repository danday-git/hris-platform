package main

import (
	"context"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/danday-git/hris-platform/internal/modules/attendance"
	"github.com/danday-git/hris-platform/internal/modules/dashboard"
	"github.com/danday-git/hris-platform/internal/modules/employee"
	"github.com/danday-git/hris-platform/internal/modules/expense"
	"github.com/danday-git/hris-platform/internal/modules/leave"
	"github.com/danday-git/hris-platform/internal/modules/organization"
	"github.com/danday-git/hris-platform/internal/modules/payroll"
	"github.com/danday-git/hris-platform/internal/modules/performance"
	"github.com/danday-git/hris-platform/internal/modules/recruitment"
	"github.com/danday-git/hris-platform/internal/platform/auth"
	"github.com/danday-git/hris-platform/internal/platform/config"
	"github.com/danday-git/hris-platform/internal/platform/database"
	"github.com/danday-git/hris-platform/internal/platform/httpx"
	"github.com/danday-git/hris-platform/internal/platform/logger"
	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/go-chi/cors"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		panic("invalid configuration: " + err.Error())
	}
	log := logger.New(cfg.Env)

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	db, err := database.Connect(ctx, cfg.DatabaseURL)
	if err != nil {
		log.Fatal().Err(err).Msg("failed to connect to PostgreSQL")
	}
	defer db.Close()

	if cfg.SeedDemo {
		if err := database.SeedDemo(ctx, db); err != nil {
			log.Warn().Err(err).Msg("demo seed skipped or failed")
		} else {
			log.Info().Msg("demo data ready (admin@peoplexio.io / admin123)")
		}
	}

	authSvc := auth.NewService(db, cfg.JWTSecret, cfg.AccessTokenTTL, cfg.RefreshTokenTTL)

	r := chi.NewRouter()
	r.Use(middleware.RequestID)
	r.Use(middleware.RealIP)
	r.Use(middleware.Recoverer)
	r.Use(middleware.Timeout(30 * time.Second))
	r.Use(cors.Handler(cors.Options{
		AllowedOrigins:   []string{"*"},
		AllowedMethods:   []string{"GET", "POST", "PUT", "PATCH", "DELETE", "OPTIONS"},
		AllowedHeaders:   []string{"Accept", "Authorization", "Content-Type"},
		AllowCredentials: false,
		MaxAge:           300,
	}))

	r.Get("/health", func(w http.ResponseWriter, r *http.Request) {
		httpx.JSON(w, http.StatusOK, map[string]string{"status": "ok", "service": "peoplexio-hris-api"})
	})

	r.Route("/api/v1", func(api chi.Router) {
		api.Post("/auth/login", authSvc.HandleLogin)
		api.Post("/auth/refresh", authSvc.HandleRefresh)

		api.Group(func(protected chi.Router) {
			protected.Use(authSvc.Middleware)
			protected.Get("/auth/me", authSvc.HandleMe)

			dashboard.New(db).RegisterRoutes(protected)
			organization.New(db).RegisterRoutes(protected)
			employee.New(db).RegisterRoutes(protected)
			attendance.New(db).RegisterRoutes(protected)
			leave.New(db).RegisterRoutes(protected)
			recruitment.New(db).RegisterRoutes(protected)
			payroll.New(db).RegisterRoutes(protected)
			performance.New(db).RegisterRoutes(protected)
			expense.New(db).RegisterRoutes(protected)
		})
	})

	// Serve built Flutter Web bundle on the same origin when present.
	if info, err := os.Stat("app/build/web"); err == nil && info.IsDir() {
		fs := http.FileServer(http.Dir("app/build/web"))
		r.Handle("/*", fs)
	}

	srv := &http.Server{
		Addr:              ":" + cfg.Port,
		Handler:           r,
		ReadHeaderTimeout: 10 * time.Second,
	}

	go func() {
		log.Info().Str("addr", srv.Addr).Bool("tls", cfg.TLSCertFile != "" && cfg.TLSKeyFile != "").Msg("Peoplexio HRIS API listening")
		var serveErr error
		if cfg.TLSCertFile != "" && cfg.TLSKeyFile != "" {
			serveErr = srv.ListenAndServeTLS(cfg.TLSCertFile, cfg.TLSKeyFile)
		} else {
			serveErr = srv.ListenAndServe()
		}
		if serveErr != nil && serveErr != http.ErrServerClosed {
			log.Fatal().Err(serveErr).Msg("server error")
		}
	}()

	sig := make(chan os.Signal, 1)
	signal.Notify(sig, syscall.SIGINT, syscall.SIGTERM)
	<-sig

	shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer shutdownCancel()
	_ = srv.Shutdown(shutdownCtx)
}
