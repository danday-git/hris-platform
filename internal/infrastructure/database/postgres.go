package database

import (
	"context"
	"fmt"
	"time"

	"github.com/danday-git/hris-platform/internal/config"
	dbgen "github.com/danday-git/hris-platform/internal/db/gen"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type companyKey struct{}

func WithCompany(ctx context.Context, tenant, company uuid.UUID) context.Context {
	return context.WithValue(ctx, companyKey{}, tenant.String()+":"+company.String())
}

// Postgres wraps a pgxpool.Pool, generated SQLC Queries, and transaction manager.
type Postgres struct {
	Pool    *pgxpool.Pool
	Queries *dbgen.Queries
	Tx      *TxManager
}

// NewPostgres opens and verifies a PostgreSQL connection pool with lifecycle limits.
func NewPostgres(ctx context.Context, cfg config.DatabaseConfig) (*Postgres, error) {
	poolCfg, err := pgxpool.ParseConfig(cfg.URL)
	if err != nil {
		return nil, fmt.Errorf("parse database url: %w", err)
	}

	poolCfg.MaxConns = cfg.MaxConns
	poolCfg.MinConns = cfg.MinConns
	poolCfg.MaxConnLifetime = cfg.MaxConnLifetime
	poolCfg.MaxConnIdleTime = cfg.MaxConnIdleTime
	poolCfg.HealthCheckPeriod = cfg.HealthCheckPeriod
	poolCfg.ConnConfig.ConnectTimeout = cfg.ConnectTimeout
	// Always replace the previous borrower's RLS context, including for unscoped calls.
	poolCfg.PrepareConn = func(ctx context.Context, c *pgx.Conn) (bool, error) {
		scope, _ := ctx.Value(companyKey{}).(string)
		_, err := c.Exec(ctx, `SELECT set_config('rukuno.company_scope',$1,false)`, scope)
		return err == nil, err
	}

	connectCtx, cancel := context.WithTimeout(ctx, cfg.ConnectTimeout)
	defer cancel()

	pool, err := pgxpool.NewWithConfig(connectCtx, poolCfg)
	if err != nil {
		return nil, fmt.Errorf("create pgx pool: %w", err)
	}

	if err := pool.Ping(connectCtx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("ping postgres: %w", err)
	}

	return &Postgres{
		Pool:    pool,
		Queries: dbgen.New(pool),
		Tx:      NewTxManager(pool),
	}, nil
}

// HealthCheck verifies database connectivity via SQLC PingDatabase query.
func (p *Postgres) HealthCheck(ctx context.Context) error {
	checkCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	_, err := p.Queries.PingDatabase(checkCtx)
	return err
}

// PoolStats returns a snapshot of current pool utilization for observability.
type PoolStats struct {
	AcquiredConns int32 `json:"acquired_conns"`
	IdleConns     int32 `json:"idle_conns"`
	TotalConns    int32 `json:"total_conns"`
	MaxConns      int32 `json:"max_conns"`
}

func (p *Postgres) Stats() PoolStats {
	st := p.Pool.Stat()
	return PoolStats{
		AcquiredConns: st.AcquiredConns(),
		IdleConns:     st.IdleConns(),
		TotalConns:    st.TotalConns(),
		MaxConns:      st.MaxConns(),
	}
}

// Close gracefully closes all pooled connections.
func (p *Postgres) Close() {
	if p != nil && p.Pool != nil {
		p.Pool.Close()
	}
}
