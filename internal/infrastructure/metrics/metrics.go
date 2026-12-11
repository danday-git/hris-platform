package metrics

import (
	"fmt"
	"runtime"
	"sync/atomic"
	"time"
)

// Collector tracks lightweight runtime and HTTP application metrics without external dependencies.
type Collector struct {
	startedAt       time.Time
	requestsTotal   atomic.Int64
	requests2xx     atomic.Int64
	requests4xx     atomic.Int64
	requests5xx     atomic.Int64
	inFlight        atomic.Int64
	durationMicros  atomic.Int64
}

func New() *Collector {
	return &Collector{startedAt: time.Now().UTC()}
}

func (c *Collector) IncInFlight() { c.inFlight.Add(1) }
func (c *Collector) DecInFlight() { c.inFlight.Add(-1) }

func (c *Collector) RecordRequest(status int, d time.Duration) {
	c.requestsTotal.Add(1)
	c.durationMicros.Add(d.Microseconds())
	switch {
	case status >= 500:
		c.requests5xx.Add(1)
	case status >= 400:
		c.requests4xx.Add(1)
	default:
		c.requests2xx.Add(1)
	}
}

// Snapshot captures point-in-time metrics for JSON or Prometheus text output.
type Snapshot struct {
	UptimeSeconds    float64 `json:"uptime_seconds"`
	RequestsTotal    int64   `json:"http_requests_total"`
	Requests2xx      int64   `json:"http_requests_2xx"`
	Requests4xx      int64   `json:"http_requests_4xx"`
	Requests5xx      int64   `json:"http_requests_5xx"`
	InFlight         int64   `json:"http_requests_in_flight"`
	AvgLatencyMs     float64 `json:"http_request_avg_latency_ms"`
	GoGoroutines     int     `json:"go_goroutines"`
	MemoryAllocBytes uint64  `json:"go_mem_alloc_bytes"`
}

func (c *Collector) Snapshot() Snapshot {
	var mem runtime.MemStats
	runtime.ReadMemStats(&mem)

	total := c.requestsTotal.Load()
	var avgMs float64
	if total > 0 {
		avgMs = float64(c.durationMicros.Load()) / float64(total) / 1000.0
	}

	return Snapshot{
		UptimeSeconds:    time.Since(c.startedAt).Seconds(),
		RequestsTotal:    total,
		Requests2xx:      c.requests2xx.Load(),
		Requests4xx:      c.requests4xx.Load(),
		Requests5xx:      c.requests5xx.Load(),
		InFlight:         c.inFlight.Load(),
		AvgLatencyMs:     avgMs,
		GoGoroutines:     runtime.NumGoroutine(),
		MemoryAllocBytes: mem.Alloc,
	}
}

// PrometheusText formats metrics in Prometheus text exposition format 0.0.4.
func (c *Collector) PrometheusText() string {
	s := c.Snapshot()
	return fmt.Sprintf(
		"# HELP rukuno_uptime_seconds Application uptime in seconds.\n"+
			"# TYPE rukuno_uptime_seconds gauge\n"+
			"rukuno_uptime_seconds %.3f\n"+
			"# HELP rukuno_http_requests_total Total HTTP requests handled.\n"+
			"# TYPE rukuno_http_requests_total counter\n"+
			"rukuno_http_requests_total{class=\"2xx\"} %d\n"+
			"rukuno_http_requests_total{class=\"4xx\"} %d\n"+
			"rukuno_http_requests_total{class=\"5xx\"} %d\n"+
			"# HELP rukuno_http_requests_in_flight Current in-flight HTTP requests.\n"+
			"# TYPE rukuno_http_requests_in_flight gauge\n"+
			"rukuno_http_requests_in_flight %d\n"+
			"# HELP rukuno_http_request_avg_latency_ms Average HTTP request latency in ms.\n"+
			"# TYPE rukuno_http_request_avg_latency_ms gauge\n"+
			"rukuno_http_request_avg_latency_ms %.3f\n"+
			"# HELP rukuno_go_goroutines Number of goroutines.\n"+
			"# TYPE rukuno_go_goroutines gauge\n"+
			"rukuno_go_goroutines %d\n"+
			"# HELP rukuno_go_mem_alloc_bytes Allocated heap bytes.\n"+
			"# TYPE rukuno_go_mem_alloc_bytes gauge\n"+
			"rukuno_go_mem_alloc_bytes %d\n",
		s.UptimeSeconds, s.Requests2xx, s.Requests4xx, s.Requests5xx,
		s.InFlight, s.AvgLatencyMs, s.GoGoroutines, s.MemoryAllocBytes,
	)
}
