package database

import (
	"context"
	"errors"
	"fmt"

	dbgen "github.com/danday-git/hris-platform/internal/db/gen"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type txContextKey struct{}

// TxManager coordinates explicit PostgreSQL transactions for SQLC repositories.
type TxManager struct {
	pool *pgxpool.Pool
}

func NewTxManager(pool *pgxpool.Pool) *TxManager {
	return &TxManager{pool: pool}
}

// WithinTransaction executes fn inside a PostgreSQL transaction using default isolation.
// If fn returns an error or panics, the transaction is rolled back.
func (m *TxManager) WithinTransaction(ctx context.Context, fn func(ctx context.Context, q *dbgen.Queries) error) error {
	return m.WithinTxOptions(ctx, pgx.TxOptions{}, fn)
}

// WithinTxOptions executes fn inside a transaction with custom isolation / access mode.
func (m *TxManager) WithinTxOptions(ctx context.Context, opts pgx.TxOptions, fn func(ctx context.Context, q *dbgen.Queries) error) (retErr error) {
	// Reuse an existing transaction if already nested inside one.
	if existing, ok := TxFromContext(ctx); ok {
		return fn(ctx, dbgen.New(existing))
	}

	tx, err := m.pool.BeginTx(ctx, opts)
	if err != nil {
		return fmt.Errorf("begin transaction: %w", err)
	}

	defer func() {
		if r := recover(); r != nil {
			_ = tx.Rollback(ctx)
			panic(r)
		}
		if retErr != nil {
			if rbErr := tx.Rollback(ctx); rbErr != nil && !errors.Is(rbErr, pgx.ErrTxClosed) {
				retErr = errors.Join(retErr, fmt.Errorf("rollback transaction: %w", rbErr))
			}
		}
	}()

	txCtx := context.WithValue(ctx, txContextKey{}, tx)
	if err := fn(txCtx, dbgen.New(tx)); err != nil {
		retErr = err
		return retErr
	}

	if err := tx.Commit(ctx); err != nil {
		retErr = fmt.Errorf("commit transaction: %w", err)
		return retErr
	}
	return nil
}

// TxFromContext returns the active pgx.Tx attached to ctx, if any.
func TxFromContext(ctx context.Context) (pgx.Tx, bool) {
	tx, ok := ctx.Value(txContextKey{}).(pgx.Tx)
	return tx, ok && tx != nil
}
