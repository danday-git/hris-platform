# Rukuno Production Deployment Guide

## 1. Prerequisites
- Linux host with Docker Engine 26+ and Docker Compose v2.
- Domain DNS A/AAAA record pointing to the reverse proxy (`RUKUNO_DOMAIN`).
- Dedicated PostgreSQL 17, Redis 7, and S3-compatible object storage (or managed equivalents).
- Secrets provisioned in `.env.production` (never committed to Git): `DATABASE_URL`, `REDIS_URL`, `REDIS_PASSWORD`, `JWT_SECRET` (min 32 bytes random), `S3_ACCESS_KEY`, `S3_SECRET_KEY`, `SMTP_PASSWORD`.

## 2. Build & Migrate
1. Build Flutter Web bundle:
   ```bash
   cd app && flutter build web --release --dart-define=RUKUNO_API_URL=https://${RUKUNO_DOMAIN}
   ```
2. Run database migrations explicitly before starting new API containers (`MIGRATIONS_AUTO_RUN=false` in production):
   ```bash
   ./bin/rukuno-migrate -database-url "$DATABASE_URL" -dir ./migrations up
   ```
3. Start production stack with automatic HTTPS via Caddy:
   ```bash
   docker compose -f deploy/docker-compose.prod.yml up -d --build
   ```

## 3. Post-Deploy Verification
- `curl -fsS https://${RUKUNO_DOMAIN}/health/live` returns `200 OK`.
- `curl -fsS https://${RUKUNO_DOMAIN}/health/ready` confirms PostgreSQL + Redis connectivity.
- Verify TLS certificate and security headers (`HSTS`, `X-Frame-Options: DENY`, `X-Content-Type-Options: nosniff`).
