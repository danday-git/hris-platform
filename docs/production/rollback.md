# Rukuno Rollback Procedure

## 1. Application Rollback (Zero-Schema Change)
1. Identify last known-good container image tag or Git commit SHA.
2. Redeploy previous container image:
   ```bash
   docker compose -f deploy/docker-compose.prod.yml up -d --no-deps api
   ```
3. Verify `/health/ready` returns `200 OK`.

## 2. Database Migration Rollback
- Never run destructive `down` migrations on production without a fresh verified backup (`scripts/backup-db.sh`).
- Prefer forward-fix migrations for additive changes; only roll back single-step schema changes during maintenance windows:
  ```bash
  ./bin/rukuno-migrate -database-url "$DATABASE_URL" -dir ./migrations down 1
  ```
- If data corruption occurred, restore from the pre-release backup using `scripts/restore-db.sh` and replay verified business transactions.
