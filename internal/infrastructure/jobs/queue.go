package jobs

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/danday-git/hris-platform/internal/config"
	"github.com/hibiken/asynq"
	"github.com/rs/zerolog"
)

// EnqueueOptions configures background task scheduling.
type EnqueueOptions struct {
	Queue      string
	MaxRetry   int
	ProcessIn  time.Duration
	Timeout    time.Duration
	UniqueTTL  time.Duration
}

// HandlerFunc processes a background job payload.
type HandlerFunc func(ctx context.Context, payload []byte) error

// Queue abstracts background job enqueueing so domain modules stay decoupled from asynq.
type Queue interface {
	Enqueue(ctx context.Context, taskType string, payload any, opts ...EnqueueOptions) (string, error)
	Close() error
}

// Worker abstracts background job execution and graceful shutdown.
type Worker interface {
	Register(taskType string, handler HandlerFunc)
	Start() error
	Shutdown()
}

// AsynqQueue implements Queue backed by Redis via hibiken/asynq.
type AsynqQueue struct {
	client *asynq.Client
}

func NewAsynqQueue(redisCfg config.RedisConfig) *AsynqQueue {
	client := asynq.NewClient(asynq.RedisClientOpt{
		Addr:     redisCfg.Addr,
		Password: redisCfg.Password,
		DB:       redisCfg.DB,
	})
	return &AsynqQueue{client: client}
}

func (q *AsynqQueue) Enqueue(ctx context.Context, taskType string, payload any, opts ...EnqueueOptions) (string, error) {
	body, err := json.Marshal(payload)
	if err != nil {
		return "", fmt.Errorf("marshal job payload: %w", err)
	}

	var aopts []asynq.Option
	if len(opts) > 0 {
		o := opts[0]
		if o.Queue != "" {
			aopts = append(aopts, asynq.Queue(o.Queue))
		}
		if o.MaxRetry > 0 {
			aopts = append(aopts, asynq.MaxRetry(o.MaxRetry))
		}
		if o.ProcessIn > 0 {
			aopts = append(aopts, asynq.ProcessIn(o.ProcessIn))
		}
		if o.Timeout > 0 {
			aopts = append(aopts, asynq.Timeout(o.Timeout))
		}
		if o.UniqueTTL > 0 {
			aopts = append(aopts, asynq.Unique(o.UniqueTTL))
		}
	}

	info, err := q.client.EnqueueContext(ctx, asynq.NewTask(taskType, body), aopts...)
	if err != nil {
		return "", fmt.Errorf("enqueue task %s: %w", taskType, err)
	}
	return info.ID, nil
}

func (q *AsynqQueue) Close() error {
	if q == nil || q.client == nil {
		return nil
	}
	return q.client.Close()
}

// AsynqWorker implements Worker backed by Redis via hibiken/asynq.
type AsynqWorker struct {
	server *asynq.Server
	mux    *asynq.ServeMux
	logger zerolog.Logger
}

func NewAsynqWorker(redisCfg config.RedisConfig, jobsCfg config.JobsConfig, logger zerolog.Logger) *AsynqWorker {
	srv := asynq.NewServer(
		asynq.RedisClientOpt{
			Addr:     redisCfg.Addr,
			Password: redisCfg.Password,
			DB:       redisCfg.DB,
		},
		asynq.Config{
			Concurrency: jobsCfg.Concurrency,
			Queues:      jobsCfg.Queues,
			ErrorHandler: asynq.ErrorHandlerFunc(func(ctx context.Context, task *asynq.Task, err error) {
				logger.Error().Err(err).Str("task_type", task.Type()).Msg("background job failed")
			}),
		},
	)
	return &AsynqWorker{
		server: srv,
		mux:    asynq.NewServeMux(),
		logger: logger,
	}
}

func (w *AsynqWorker) Register(taskType string, handler HandlerFunc) {
	w.mux.HandleFunc(taskType, func(ctx context.Context, t *asynq.Task) error {
		return handler(ctx, t.Payload())
	})
}

func (w *AsynqWorker) Start() error {
	return w.server.Start(w.mux)
}

func (w *AsynqWorker) Shutdown() {
	if w != nil && w.server != nil {
		w.server.Shutdown()
	}
}
