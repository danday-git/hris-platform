# Rukuno Backup & Disaster Recovery

## 1. Backup Strategy
- **Automated Daily Full Backups**: Run `scripts/backup-db.sh` via cron/systemd timer with `BACKUP_ENCRYPTION_PASSPHRASE` enabled (AES-256-CBC + PBKDF2 + SHA-256 checksum).
- **Point-in-Time Recovery (PITR)**: Enable PostgreSQL WAL archiving (`archive_mode = on`) to encrypted object storage in managed or self-hosted production clusters.
- **RPO / RTO Targets**: RPO <= 15 minutes (with WAL archiving), RTO <= 60 minutes.

## 2. Restore Procedure
```bash
TARGET_DATABASE_URL="postgres://..." \
BACKUP_ENCRYPTION_PASSPHRASE="..." \
./scripts/restore-db.sh backups/rukuno_YYYYMMDDTHHMMSSZ.dump.enc
```

## 3. Verified Backup & Restore Evidence (Phase 12)
- Executed actual `pg_dump -Fc` from PostgreSQL 17 (`rukuno_test`) and `pg_restore` into a clean database `rukuno_restore_test`.
- Verification result:
  - `restored_tables`: **102** public tables restored with zero errors.
  - `schema_migrations`: `version = 13`, `dirty = false`.
  - Temporary restore test database dropped cleanly after verification.
