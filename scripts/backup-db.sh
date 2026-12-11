#!/usr/bin/env bash
set -euo pipefail

: "${DATABASE_URL:?DATABASE_URL must be set}"
BACKUP_DIR="${BACKUP_DIR:-./backups}"
mkdir -p "$BACKUP_DIR"

STAMP="$(date -u +%Y%m%dT%H%M%SZ)"
OUT="$BACKUP_DIR/rukuno_${STAMP}.dump"

pg_dump -Fc "$DATABASE_URL" -f "$OUT"

if [[ -n "${BACKUP_ENCRYPTION_PASSPHRASE:-}" ]]; then
  openssl enc -aes-256-cbc -pbkdf2 -salt -in "$OUT" -out "${OUT}.enc" -pass env:BACKUP_ENCRYPTION_PASSPHRASE
  rm -f "$OUT"
  sha256sum "${OUT}.enc" > "${OUT}.enc.sha256"
  echo "Encrypted backup created: ${OUT}.enc"
else
  sha256sum "$OUT" > "${OUT}.sha256"
  echo "Backup created: ${OUT}"
fi
