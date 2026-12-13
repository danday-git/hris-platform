# Rukuno Rollback Procedure

## 1. Application Rollback (Zero-Schema Change)
1. Identify last known-good container image tag or Git commit SHA.
2. Check out the previous verified release on the protected runner, restore its matching Flutter Web bundle and confirm schema compatibility. Rebuild and redeploy both images:
   ```bash
   docker compose -p rukuno --env-file /etc/rukuno/compose.env -f deploy/docker-compose.prod.yml up -d --build --no-deps --wait api proxy
   ```
3. Verify `/readyz` returns `200 OK`.

## 2. Database Migration Rollback
- Stop writes and workers first. Never run destructive migrations without a fresh verified backup (`scripts/backup-db.sh`). Use a migration-owner environment and check the starting and ending versions. Older binaries interpret `down 1` as a full rollback. Use `steps -1` for a single step.
- Prefer forward-fix migrations for additive changes; only roll back single-step schema changes during maintenance windows:
  ```bash
  ./bin/rukuno-migrate version
  ./bin/rukuno-migrate steps -1
  ./bin/rukuno-migrate version
  ```
- Reverting 15 removes monthly opt-ins and marks queued deliveries failed; reconcile them before restarting. Reverting 14 disables company RLS. Do not accept traffic without the isolation required by the target release.
- If data corruption occurred, restore from the pre-release backup using `scripts/restore-db.sh` and replay verified business transactions.
