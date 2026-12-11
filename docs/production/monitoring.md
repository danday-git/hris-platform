# Rukuno Monitoring & Observability

## 1. Endpoints
- `GET /health/live`: Liveness probe (process up).
- `GET /health/ready`: Readiness probe (verifies PostgreSQL pool + Redis ping).
- `GET /metrics`: Prometheus-compatible HTTP request count, latency histograms, and error rates.

## 2. Structured Logging
- All backend logs use Zerolog JSON with `request_id`, `tenant_id`, `user_id`, HTTP method, path, status, and duration.
- Secrets, passwords, JWTs, and PII fields are never logged.

## 3. Recommended Production Alerts
- **P1 Critical**: `/health/ready` failing > 1 min, 5xx error rate > 2%, PostgreSQL connection pool > 85% utilization, failed daily backup.
- **P2 High**: API p95 latency > 500ms for 5 min, Asynq dead-letter queue > 10 jobs, disk usage > 80%.
- **P3 Warning**: Elevated 401/403 spikes (potential credential stuffing), expiring employee documents/certifications batch failures.
