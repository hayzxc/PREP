#!/usr/bin/env bash
set -euo pipefail

usage() {
  cat <<'EOF'
pakai: deploy/restore.sh [--yes] <folder-backup>

Tanpa --yes hanya mencetak apa yang akan ditimpa, tanpa mengubah apa pun.
Dengan --yes:
  1. menghentikan caddy dan app,
  2. menghapus database lalu memulihkannya dari database.dump,
  3. menyamakan isi bucket S3 dengan files/ (objek yang tidak ada di backup dihapus),
  4. menyalakan lagi seluruh stack (migrasi yang lebih baru dari backup ikut dijalankan).

Environment:
  ENV_FILE  file env produksi, relatif ke folder deploy (default .env.production)
EOF
}

confirm=0
src=""
for arg in "$@"; do
  case "$arg" in
    --yes) confirm=1 ;;
    -h | --help)
      usage
      exit 0
      ;;
    -*)
      usage >&2
      exit 2
      ;;
    *)
      if [ -n "$src" ]; then
        usage >&2
        exit 2
      fi
      src="$arg"
      ;;
  esac
done
if [ -z "$src" ]; then
  usage >&2
  exit 2
fi

case "$src" in
  /*) ;;
  *) src="$PWD/$src" ;;
esac
src="${src%/}"
for need in database.dump files manifest.txt; do
  if [ ! -e "$src/$need" ]; then
    echo "restore: $src bukan folder backup (tidak ada $need)" >&2
    exit 1
  fi
done

cd "$(dirname "${BASH_SOURCE[0]}")"
ENV_FILE="${ENV_FILE:-.env.production}"

compose() {
  docker compose --env-file "$ENV_FILE" -f docker-compose.yml "$@"
}

current_counts() {
  compose run --rm --no-deps -T pgtools psql -X -v ON_ERROR_STOP=1 -tA -F ' ' -c "
    select 'divisi', count(*) from divisions
    union all select 'user', count(*) from users
    union all select 'pesan', count(*) from messages
    union all select 'file', count(*) from files
    union all select 'tugas', count(*) from tasks" 2>&1 || true
}

compose --progress quiet up -d --wait postgres storage

echo "Sumber backup: $src"
sed 's/^/  /' "$src/manifest.txt"
echo
echo "Yang akan DIHAPUS lalu DITIMPA:"
echo "- Database \"$(compose run --rm --no-deps -T pgtools sh -c 'printf %s "$PGDATABASE"')\" di layanan postgres, saat ini berisi:"
current_counts | sed 's/^/    /'
echo "- Bucket S3 di layanan storage, saat ini berisi:"
compose run --rm --no-deps -T rclone size bucket: 2>&1 | sed 's/^/    /' || true
echo "- Objek di bucket yang tidak ada di backup akan dihapus."
echo

if [ "$confirm" -ne 1 ]; then
  echo "Tidak ada yang diubah. Jalankan ulang dengan --yes untuk memulihkan."
  exit 3
fi

echo "restore: hentikan caddy dan app"
compose stop caddy app

echo "restore: pulihkan database"
compose run --rm --no-deps -T -v "$src:/backup:ro" pgtools sh -ec '
  dropdb --maintenance-db=postgres --if-exists --force "$PGDATABASE"
  createdb --maintenance-db=postgres "$PGDATABASE"
  pg_restore --exit-on-error --single-transaction --no-owner --dbname="$PGDATABASE" /backup/database.dump'

echo "restore: pulihkan isi bucket"
compose run --rm --no-deps -T -v "$src:/backup:ro" rclone sync /backup/files bucket:
compose run --rm --no-deps -T -v "$src:/backup:ro" rclone check /backup/files bucket:

echo "restore: nyalakan stack"
compose --progress quiet up -d --wait

echo "restore: selesai. Isi database sekarang:"
current_counts | sed 's/^/    /'
