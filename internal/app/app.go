package app

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"github.com/danday-git/hris-platform/internal/config"
	dbgen "github.com/danday-git/hris-platform/internal/db/gen"
	"github.com/danday-git/hris-platform/internal/infrastructure/cache"
	"github.com/danday-git/hris-platform/internal/infrastructure/database"
	"github.com/danday-git/hris-platform/internal/infrastructure/email"
	"github.com/danday-git/hris-platform/internal/infrastructure/jobs"
	"github.com/danday-git/hris-platform/internal/infrastructure/logging"
	"github.com/danday-git/hris-platform/internal/infrastructure/metrics"
	"github.com/danday-git/hris-platform/internal/infrastructure/storage"
	"github.com/danday-git/hris-platform/internal/modules/advancedhr"
	"github.com/danday-git/hris-platform/internal/modules/attendance"
	"github.com/danday-git/hris-platform/internal/modules/employee"
	"github.com/danday-git/hris-platform/internal/modules/iam"
	"github.com/danday-git/hris-platform/internal/modules/leave"
	"github.com/danday-git/hris-platform/internal/modules/notification"
	"github.com/danday-git/hris-platform/internal/modules/organization"
	"github.com/danday-git/hris-platform/internal/modules/payroll"
	"github.com/danday-git/hris-platform/internal/modules/workflow"
	httptransport "github.com/danday-git/hris-platform/internal/transport/http"
	"github.com/danday-git/hris-platform/internal/transport/http/handlers"
	"github.com/danday-git/hris-platform/internal/transport/http/middleware"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/rs/zerolog"
)

// RouteRegistrar is implemented by each modular-monolith business module to register its /api/v1 routes.
type RouteRegistrar interface {
	RegisterRoutes(v1 chi.Router)
}

// App wires together all core foundation dependencies and manages their lifecycle.
type App struct {
	Config       *config.Config
	Logger       zerolog.Logger
	DB           *database.Postgres
	Redis        *cache.Redis
	JobQueue     jobs.Queue
	JobWorker    jobs.Worker
	Storage      storage.ObjectStorage
	Email        email.Service
	Metrics      *metrics.Collector
	IAM          *iam.Module
	Organization *organization.Module
	Employee     *employee.Module
	Attendance   *attendance.Module
	Leave        *leave.Module
	Notification *notification.Module
	Workflow     *workflow.Module
	Payroll      *payroll.Module
	AdvancedHR   *advancedhr.Module
	Router       *chi.Mux
	Server       *httptransport.Server
}

// New initializes all Phase 3 core foundation components in dependency order.
func New(ctx context.Context, cfg *config.Config) (*App, error) {
	logger := logging.New(cfg.Logging, cfg.App)

	if cfg.Migrations.AutoRun {
		logger.Info().Str("dir", cfg.Migrations.Dir).Msg("running database migrations on startup")
		mg, err := database.NewMigrator(cfg.Database.URL, cfg.Migrations.Dir)
		if err != nil {
			return nil, fmt.Errorf("init migrator: %w", err)
		}
		if err := mg.Up(); err != nil {
			_ = mg.Close()
			return nil, fmt.Errorf("auto-run migrations: %w", err)
		}
		_ = mg.Close()
	}

	pg, err := database.NewPostgres(ctx, cfg.Database)
	if err != nil {
		return nil, fmt.Errorf("init postgres: %w", err)
	}
	if cfg.App.Environment == config.EnvProduction {
		var protected bool
		err = pg.Pool.QueryRow(ctx, `SELECT bool_and(row_security_active(t::regclass))
			FROM unnest(ARRAY['attendance_records','attendance_checkins','attendance_corrections','leave_applications',
			'leave_balances','leave_allocations','leave_ledger_entries','expense_claims','salary_slips','payroll_runs']) t`).Scan(&protected)
		if err != nil || !protected {
			pg.Close()
			return nil, fmt.Errorf("production requires migrations and a runtime role subject to company RLS")
		}
	}

	rds, err := cache.NewRedis(ctx, cfg.Redis)
	if err != nil {
		pg.Close()
		return nil, fmt.Errorf("init redis: %w", err)
	}

	objStorage, err := storage.New(cfg.Storage)
	if err != nil {
		_ = rds.Close()
		pg.Close()
		return nil, fmt.Errorf("init storage: %w", err)
	}

	emailSvc, err := email.New(cfg.Email, logger)
	if err != nil {
		_ = rds.Close()
		pg.Close()
		return nil, fmt.Errorf("init email: %w", err)
	}

	var (
		jobQueue  jobs.Queue
		jobWorker jobs.Worker
	)
	if cfg.Jobs.Enabled {
		jobQueue = jobs.NewAsynqQueue(cfg.Redis)
		jobWorker = jobs.NewAsynqWorker(cfg.Redis, cfg.Jobs, logger)
	}

	iamMod, err := iam.NewModule(pg, rds.Client, cfg, emailSvc, logger)
	if err != nil {
		_ = rds.Close()
		pg.Close()
		return nil, fmt.Errorf("init iam module: %w", err)
	}

	orgMod := organization.NewModule(pg, iamMod.Audit, iamMod.Middleware)
	empMod := employee.NewModule(pg, iamMod.Authz, iamMod.Audit, objStorage, iamMod.Middleware)
	attMod := attendance.NewModule(pg, iamMod.Authz, iamMod.Audit, iamMod.Middleware)
	leaveMod := leave.NewModule(pg, iamMod.Audit, iamMod.Middleware)
	notifMod := notification.NewModule(pg, emailSvc, nil, iamMod.Middleware)
	if jobWorker != nil {
		notifMod.Service.Register(jobQueue, jobWorker)
		jobWorker.Register("hr:maintenance", func(ctx context.Context, _ []byte) error {
			return maintenance(ctx, pg, leaveMod.Service)
		})
	}
	wfMod := workflow.NewModule(pg, iamMod.Audit, notifMod.Service, iamMod.Middleware)
	leaveMod.Service.Workflow = wfMod.Service
	attMod.Service.Workflow = wfMod.Service
	advMod := advancedhr.NewModule(pg, iamMod.Audit, iamMod.Middleware)
	advMod.Service.Workflow = wfMod.Service
	wfMod.Service.OnDecision = func(ctx context.Context, inst dbgen.WorkflowInstance, actor uuid.UUID) error {
		switch inst.EntityType {
		case "leave_application":
			return leaveMod.Service.WorkflowDecision(ctx, inst, actor)
		case "attendance_correction":
			return attMod.Service.WorkflowDecision(ctx, inst, actor)
		case "expense_claim":
			return advMod.Service.WorkflowDecision(ctx, inst, actor)
		}
		return workflow.ErrInvalidInput
	}
	payMod := payroll.NewModule(pg, iamMod.Audit, iamMod.Middleware)

	collector := metrics.New()
	router := BuildRouter(cfg, logger, collector, pg, rds, iamMod, orgMod, empMod, attMod, leaveMod, notifMod, wfMod, payMod, advMod)
	srv := httptransport.NewServer(cfg.HTTP, router, logger)

	return &App{
		Config:       cfg,
		Logger:       logger,
		DB:           pg,
		Redis:        rds,
		JobQueue:     jobQueue,
		JobWorker:    jobWorker,
		Storage:      objStorage,
		Email:        emailSvc,
		Metrics:      collector,
		IAM:          iamMod,
		Organization: orgMod,
		Employee:     empMod,
		Attendance:   attMod,
		Leave:        leaveMod,
		Notification: notifMod,
		Workflow:     wfMod,
		Payroll:      payMod,
		AdvancedHR:   advMod,
		Router:       router,
		Server:       srv,
	}, nil
}

// BuildRouter assembles the HTTP middleware stack and modular monolith routes.
func BuildRouter(
	cfg *config.Config,
	logger zerolog.Logger,
	collector *metrics.Collector,
	dbCheck handlers.DependencyChecker,
	redisCheck handlers.DependencyChecker,
	iamMod *iam.Module,
	extraModules ...RouteRegistrar,
) *chi.Mux {
	r := httptransport.NewRouter()

	r.Use(middleware.RequestID)
	r.Use(middleware.StructuredLogger(logger, collector))
	r.Use(middleware.Recovery)
	r.Use(middleware.CORS(cfg.CORS))
	r.Use(middleware.RateLimit(cfg.RateLimit))

	sys := handlers.NewSystemHandler(cfg.App, dbCheck, redisCheck, collector)

	// Observability & probe endpoints
	r.Get("/healthz", sys.Healthz)
	r.Get("/readyz", sys.Readyz)
	r.Get("/livez", sys.Livez)
	r.Get("/metrics", sys.Metrics)
	r.Get("/docs", sys.SwaggerUI)

	// Standardized /api/v1 namespace
	r.Route("/api/v1", func(v1 chi.Router) {
		v1.Get("/meta", sys.Meta)
		v1.Get("/openapi.yaml", sys.OpenAPISpec)
		v1.Get("/health", sys.Healthz)
		if iamMod != nil {
			iamMod.RegisterRoutes(v1)
		}
		for _, m := range extraModules {
			if m != nil {
				m.RegisterRoutes(v1)
			}
		}
	})

	return r
}

// Run starts background workers and the HTTP server, blocking until ctx is cancelled or a server error occurs.
func (a *App) Run(ctx context.Context) error {
	if a.JobWorker != nil {
		if err := a.JobWorker.Start(); err != nil {
			return fmt.Errorf("start background worker: %w", err)
		}
		a.Logger.Info().Int("concurrency", a.Config.Jobs.Concurrency).Msg("background job worker started")
		ticker := time.NewTicker(time.Hour)
		defer ticker.Stop()
		enqueue := func() {
			if _, err := a.JobQueue.Enqueue(ctx, "hr:maintenance", struct{}{}, jobs.EnqueueOptions{UniqueTTL: time.Minute, Timeout: 15 * time.Minute, MaxRetry: 3}); err != nil {
				a.Logger.Warn().Err(err).Msg("HR maintenance enqueue failed")
			}
		}
		enqueue()
		go func() {
			outbox := time.NewTicker(15 * time.Second)
			defer outbox.Stop()
			for {
				select {
				case <-ctx.Done():
					return
				case <-ticker.C:
					enqueue()
				case <-outbox.C:
					if err := a.Notification.Service.FlushQueued(ctx); err != nil {
						a.Logger.Warn().Err(err).Msg("notification outbox enqueue failed")
					}
				}
			}
		}()
	}

	errCh := make(chan error, 1)
	go func() {
		errCh <- a.Server.Start()
	}()

	select {
	case <-ctx.Done():
		a.Logger.Info().Msg("shutdown signal received")
		return a.Shutdown(context.Background())
	case err := <-errCh:
		_ = a.Shutdown(context.Background())
		return err
	}
}

// Shutdown cleanly stops HTTP, background workers, Redis, and PostgreSQL in reverse dependency order.
func (a *App) Shutdown(ctx context.Context) error {
	var firstErr error
	if a.Server != nil {
		if err := a.Server.Shutdown(ctx); err != nil && !isClosedErr(err) {
			firstErr = err
		}
	}
	if a.JobWorker != nil {
		a.JobWorker.Shutdown()
	}
	if a.JobQueue != nil {
		if err := a.JobQueue.Close(); err != nil && firstErr == nil {
			firstErr = err
		}
	}
	if a.Redis != nil {
		if err := a.Redis.Close(); err != nil && firstErr == nil {
			firstErr = err
		}
	}
	if a.DB != nil {
		a.DB.Close()
	}
	a.Logger.Info().Msg("application shutdown complete")
	return firstErr
}

func isClosedErr(err error) bool {
	return err == http.ErrServerClosed
}
