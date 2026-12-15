#!/usr/bin/env bash
set -euo pipefail

usage() {
  cat <<'EOF'
pakai: deploy/backup.sh

Membuat folder BACKUP_DIR/inventaris-<waktu UTC> berisi:
  database.dump  dump PostgreSQL format custom (pg_restore)
  files/         salinan isi bucket S3
  manifest.txt   ringkasan dan checksum

Environment:
  BACKUP_DIR            folder tujuan, path absolut (default /var/backups/inventaris-kantor)
  BACKUP_KEEP_DAYS      hapus backup yang lebih tua dari N hari (opsional)
  BACKUP_DB_TIMEOUT     batas detik untuk pg_dump (default 3600)
  BACKUP_FILES_TIMEOUT  batas detik untuk menyalin bucket (default 21600)
  ENV_FILE              file env produksi, relatif ke folder deploy (default .env.production)

Hanya satu backup yang bisa berjalan pada satu waktu (kunci BACKUP_DIR/.backup.lock).
EOF
}

case "${1:-}" in
  "") ;;
  -h | --help)
    usage
    exit 0
    ;;
  *)
    usage >&2
    exit 2
    ;;
esac

cd "$(dirname "${BASH_SOURCE[0]}")"
ENV_FILE="${ENV_FILE:-.env.production}"
BACKUP_DIR="${BACKUP_DIR:-/var/backups/inventaris-kantor}"
BACKUP_KEEP_DAYS="${BACKUP_KEEP_DAYS:-}"
BACKUP_DB_TIMEOUT="${BACKUP_DB_TIMEOUT:-3600}"
BACKUP_FILES_TIMEOUT="${BACKUP_FILES_TIMEOUT:-21600}"

case "$BACKUP_DIR" in
  /*) ;;
  *)
    echo "backup: BACKUP_DIR harus path absolut" >&2
    exit 2
    ;;
esac
for setting in "BACKUP_KEEP_DAYS=$BACKUP_KEEP_DAYS" "BACKUP_DB_TIMEOUT=$BACKUP_DB_TIMEOUT" \
  "BACKUP_FILES_TIMEOUT=$BACKUP_FILES_TIMEOUT"; do
  value="${setting#*=}"
  if [ -n "$value" ] && ! [[ "$value" =~ ^[1-9][0-9]*$ ]]; then
    echo "backup: ${setting%%=*} harus bilangan bulat positif" >&2
    exit 2
  fi
done

compose() {
  docker compose --env-file "$ENV_FILE" -f docker-compose.yml "$@"
}

umask 077
mkdir -p "$BACKUP_DIR"
exec 9>"$BACKUP_DIR/.backup.lock"
if ! flock -n 9; then
  echo "backup: backup lain sedang berjalan (kunci $BACKUP_DIR/.backup.lock)" >&2
  exit 1
fi

find "$BACKUP_DIR" -mindepth 1 -maxdepth 1 -type d -name '.inventaris-*.partial' -print -exec rm -rf {} +

stamp="$(date -u +%Y%m%dT%H%M%SZ)"
target="$BACKUP_DIR/inventaris-$stamp"
work="$BACKUP_DIR/.inventaris-$stamp.partial"
user="$(id -u):$(id -g)"

if [ -e "$target" ]; then
  echo "backup: $target sudah ada" >&2
  exit 1
fi
mkdir -p "$work/files"
trap 'rm -rf "$work"' EXIT

echo "backup: dump PostgreSQL"
compose run --rm --no-deps -T --user "$user" -v "$work:/backup" pgtools \
  timeout "$BACKUP_DB_TIMEOUT" pg_dump --format=custom --lock-wait-timeout=60s --file=/backup/database.dump
compose run --rm --no-deps -T --user "$user" -v "$work:/backup:ro" pgverify \
  pg_restore --list /backup/database.dump >/dev/null

echo "backup: salin bucket S3"
compose run --rm --no-deps -T --user "$user" -v "$work:/backup" --entrypoint timeout rclone \
  "$BACKUP_FILES_TIMEOUT" rclone copy bucket: /backup/files
compose run --rm --no-deps -T --user "$user" -v "$work:/backup:ro" --entrypoint timeout rclone \
  "$BACKUP_FILES_TIMEOUT" rclone check bucket: /backup/files --one-way

{
  echo "created_at=$(date -u +%Y-%m-%dT%H:%M:%SZ)"
  echo "database_sha256=$(sha256sum "$work/database.dump" | cut -d' ' -f1)"
  echo "database_bytes=$(wc -c <"$work/database.dump" | tr -d ' ')"
  echo "file_objects=$(find "$work/files" -type f | wc -l | tr -d ' ')"
  echo "file_bytes=$(find "$work/files" -type f -printf '%s\n' | awk '{s += $1} END {print s + 0}')"
} >"$work/manifest.txt"

mv "$work" "$target"
trap - EXIT
echo "backup: selesai -> $target"
cat "$target/manifest.txt"

if [ -n "$BACKUP_KEEP_DAYS" ]; then
  find "$BACKUP_DIR" -mindepth 1 -maxdepth 1 -type d -name 'inventaris-[0-9]*T[0-9]*Z' -mtime +"$BACKUP_KEEP_DAYS" \
    -print -exec rm -rf {} +
fi
