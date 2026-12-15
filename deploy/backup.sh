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
  BACKUP_DIR        folder tujuan, path absolut (default /var/backups/inventaris-kantor)
  BACKUP_KEEP_DAYS  hapus backup inventaris-* yang lebih tua dari N hari (opsional)
  ENV_FILE          file env produksi, relatif ke folder deploy (default .env.production)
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

case "$BACKUP_DIR" in
  /*) ;;
  *)
    echo "backup: BACKUP_DIR harus path absolut" >&2
    exit 2
    ;;
esac
if [ -n "$BACKUP_KEEP_DAYS" ] &&! [[ "$BACKUP_KEEP_DAYS" =~ ^[1-9][0-9]*$ ]]; then
  echo "backup: BACKUP_KEEP_DAYS harus bilangan bulat positif" >&2
  exit 2
fi

compose() {
  docker compose --env-file "$ENV_FILE" -f docker-compose.yml "$@"
}

umask 077
stamp="$(date -u +%Y%m%dT%H%M%SZ)"
name="inventaris-$stamp"
target="$BACKUP_DIR/$name"
work="$BACKUP_DIR/.$name.partial"
user="$(id -u):$(id -g)"

if [ -e "$target" ]; then
  echo "backup: $target sudah ada" >&2
  exit 1
fi
mkdir -p "$work/files"
trap 'rm -rf "$work"' EXIT

echo "backup: dump PostgreSQL"
compose run --rm --no-deps -T --user "$user" -v "$work:/backup" pgtools \
  pg_dump --format=custom --file=/backup/database.dump
compose run --rm --no-deps -T --user "$user" -v "$work:/backup:ro" pgtools \
  pg_restore --list /backup/database.dump >/dev/null

echo "backup: salin bucket S3"
compose run --rm --no-deps -T --user "$user" -v "$work:/backup" rclone \
  copy bucket: /backup/files
compose run --rm --no-deps -T --user "$user" -v "$work:/backup:ro" rclone \
  check bucket: /backup/files --one-way

objects="$(find "$work/files" -type f | wc -l | tr -d ' ')"
bytes="$(du -sb "$work/files" | cut -f1)"
{
  echo "created_at=$(date -u +%Y-%m-%dT%H:%M:%SZ)"
  echo "database_sha256=$(sha256sum "$work/database.dump" | cut -d' ' -f1)"
  echo "database_bytes=$(wc -c <"$work/database.dump" | tr -d ' ')"
  echo "file_objects=$objects"
  echo "file_bytes=$bytes"
} >"$work/manifest.txt"

mv "$work" "$target"
trap - EXIT
echo "backup: selesai -> $target"
cat "$target/manifest.txt"

if [ -n "$BACKUP_KEEP_DAYS" ]; then
  find "$BACKUP_DIR" -mindepth 1 -maxdepth 1 -type d -name 'inventaris-*' -mtime +"$BACKUP_KEEP_DAYS" -print \
    -exec rm -rf {} +
fi
