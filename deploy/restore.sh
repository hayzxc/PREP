#!/usr/bin/env bash
set -euo pipefail

usage() {
  cat <<'EOF'
pakai: deploy/restore.sh [--yes] <folder-backup>

Selalu memeriksa backup dulu: checksum dump, jumlah dan ukuran objek terhadap manifest.txt,
dan pg_restore --list. Backup yang rusak ditolak sebelum apa pun diubah.

Tanpa --yes hanya mencetak hasil pemeriksaan dan isi yang akan ditimpa. Tidak ada layanan
yang dinyalakan, dihentikan, atau dibuat.

Dengan --yes:
  1. memulihkan dump ke database sementara dan menghapus semua sesi login di sana,
  2. menyalin objek dari files/ ke bucket (tanpa menghapus apa pun),
  3. menghentikan caddy dan app, lalu menukar database sementara dengan database aktif;
     database lama disimpan dengan akhiran _pre_restore_<waktu>,
  4. menghapus objek bucket yang tidak ada di backup,
  5. menyalakan lagi seluruh stack (migrasi yang lebih baru dari backup ikut dijalankan).
Kalau ada langkah yang gagal, database aktif tidak diubah dan stack dinyalakan lagi.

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
user="$(id -u):$(id -g)"

compose() {
  docker compose --env-file "$ENV_FILE" -f docker-compose.yml "$@"
}

manifest_value() {
  sed -n "s/^$1=//p" "$src/manifest.txt"
}

fail() {
  echo "restore: $*" >&2
  exit 1
}

expected_sha="$(manifest_value database_sha256)"
expected_objects="$(manifest_value file_objects)"
expected_bytes="$(manifest_value file_bytes)"
[ -n "$expected_sha" ] && [ -n "$expected_objects" ] && [ -n "$expected_bytes" ] ||
  fail "manifest.txt tidak lengkap"
actual_sha="$(sha256sum "$src/database.dump" | cut -d' ' -f1)"
[ "$actual_sha" = "$expected_sha" ] ||
  fail "checksum database.dump tidak cocok dengan manifest (manifest $expected_sha, file $actual_sha)"
actual_objects="$(find "$src/files" -type f | wc -l | tr -d ' ')"
actual_bytes="$(find "$src/files" -type f -printf '%s\n' | awk '{s += $1} END {print s + 0}')"
[ "$actual_objects" = "$expected_objects" ] && [ "$actual_bytes" = "$expected_bytes" ] ||
  fail "isi files/ tidak cocok dengan manifest (manifest $expected_objects objek/$expected_bytes byte, folder $actual_objects objek/$actual_bytes byte)"
compose run --rm --no-deps -T --user "$user" -v "$src:/backup:ro" pgverify \
  pg_restore --list /backup/database.dump >/dev/null ||
  fail "database.dump tidak bisa dibaca pg_restore"

echo "Sumber backup: $src (checksum dan isi cocok dengan manifest)"
sed 's/^/  /' "$src/manifest.txt"
echo

running="$(compose ps --status running --services)"
is_running() {
  grep -qx "$1" <<<"$running"
}

db_counts() {
  compose run --rm --no-deps -T pgtools psql -X -v ON_ERROR_STOP=1 -tA -F ' ' -c "
    select 'divisi', count(*) from divisions
    union all select 'user', count(*) from users
    union all select 'pesan', count(*) from messages
    union all select 'file', count(*) from files
    union all select 'tugas', count(*) from tasks
    union all select 'sesi', count(*) from sessions" 2>&1 | sed 's/^/    /'
}

echo "Yang akan ditimpa:"
if is_running postgres; then
  echo "- Database aktif, saat ini berisi:"
  db_counts || true
else
  echo "- Layanan postgres tidak berjalan; isi database saat ini tidak bisa ditampilkan."
fi
if is_running storage; then
  echo "- Bucket S3, saat ini berisi (objek yang tidak ada di backup akan dihapus):"
  compose run --rm --no-deps -T --user "$user" rclone size bucket: 2>&1 | sed 's/^/    /' || true
else
  echo "- Layanan storage tidak berjalan; isi bucket saat ini tidak bisa ditampilkan."
fi
echo "- Semua sesi login dihapus; setiap orang harus login ulang."
echo

if [ "$confirm" -ne 1 ]; then
  echo "Tidak ada yang diubah. Jalankan ulang dengan --yes untuk memulihkan."
  exit 3
fi

stamp="$(date -u +%Y%m%d%H%M%S)"
db="$(compose run --rm --no-deps -T pgtools sh -c 'printf %s "$PGDATABASE"')"
staging="${db}_restore_${stamp}"
previous="${db}_pre_restore_${stamp}"
stopped=0
swapped=0

on_exit() {
  local rc=$?
  if [ "$rc" -ne 0 ]; then
    echo "restore: gagal (kode $rc)" >&2
    if [ "$swapped" -eq 0 ]; then
      compose run --rm --no-deps -T pgtools dropdb --maintenance-db=postgres --if-exists --force "$staging" ||
        echo "restore: database sementara $staging gagal dihapus" >&2
      echo "restore: database aktif tidak diubah" >&2
    fi
    if [ "$stopped" -eq 1 ]; then
      echo "restore: menyalakan lagi stack" >&2
      compose --progress quiet up -d --wait || echo "restore: stack gagal dinyalakan, periksa dengan docker compose ps" >&2
    fi
  fi
  exit "$rc"
}
trap on_exit EXIT

if ! is_running postgres || ! is_running storage; then
  echo "restore: nyalakan postgres dan storage"
  compose --progress quiet up -d --wait postgres storage
fi

echo "restore: pulihkan dump ke database sementara $staging"
compose run --rm --no-deps -T --user "$user" -v "$src:/backup:ro" pgtools sh -ec '
  createdb --maintenance-db=postgres "$1"
  pg_restore --exit-on-error --single-transaction --no-owner --dbname="$1" /backup/database.dump
  psql -X -v ON_ERROR_STOP=1 -q -d "$1" -c "delete from sessions"' sh "$staging"

echo "restore: salin objek ke bucket"
compose run --rm --no-deps -T --user "$user" -v "$src:/backup:ro" rclone copy /backup/files bucket:

echo "restore: hentikan caddy dan app"
stopped=1
compose stop caddy app

echo "restore: tukar database ($db -> $previous, $staging -> $db)"
compose run --rm --no-deps -T pgtools psql -X -v ON_ERROR_STOP=1 -q -d postgres \
  -v db="$db" -v staging="$staging" -v previous="$previous" <<'SQL'
\o /dev/null
select pg_terminate_backend(pid) from pg_stat_activity where datname = :'db' and pid <> pg_backend_pid();
\o
begin;
alter database :"db" rename to :"previous";
alter database :"staging" rename to :"db";
commit;
SQL
swapped=1

echo "restore: hapus objek bucket yang tidak ada di backup"
compose run --rm --no-deps -T --user "$user" -v "$src:/backup:ro" rclone sync /backup/files bucket:
compose run --rm --no-deps -T --user "$user" -v "$src:/backup:ro" rclone check /backup/files bucket:

echo "restore: nyalakan stack"
compose --progress quiet up -d --wait
stopped=0

echo "restore: selesai. Isi database sekarang:"
db_counts
echo "Database sebelum pemulihan disimpan sebagai $previous. Setelah yakin, hapus dengan:"
echo "  docker compose --env-file deploy/$ENV_FILE -f deploy/docker-compose.yml run --rm pgtools dropdb --maintenance-db=postgres $previous"
