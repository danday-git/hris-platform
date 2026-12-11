#!/usr/bin/env bash
set -euo pipefail

: "${TARGET_DATABASE_URL:?TARGET_DATABASE_URL must be set}"
BACKUP_FILE="${1:?Usage: restore-db.sh <backup.dump|backup.dump.enc>}"

WORK_FILE="$BACKUP_FILE"
if [[ "$BACKUP_FILE" == *.enc ]]; then
  : "${BACKUP_ENCRYPTION_PASSPHRASE:?BACKUP_ENCRYPTION_PASSPHRASE must be set to decrypt}"
  WORK_FILE="$(mktemp /tmp/rukuno_restore_XXXXXX.dump)"
  trap 'rm -f "$WORK_FILE"' EXIT
  openssl enc -d -aes-256-cbc -pbkdf2 -in "$BACKUP_FILE" -out "$WORK_FILE" -pass env:BACKUP_ENCRYPTION_PASSPHRASE
fi

pg_restore -d "$TARGET_DATABASE_URL" --clean --if-exists --no-owner --no-acl "$WORK_FILE"
psql "$TARGET_DATABASE_URL" -c "SELECT version, dirty FROM schema_migrations;"
echo "Restore completed successfully."
