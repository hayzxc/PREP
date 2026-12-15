#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/.."

part="${1:-all}"
target="${2:-./...}"

forbidden='eslint-disable|@ts-ignore|@ts-expect-error|@ts-nocheck|//[[:space:]]*nolint|//[[:space:]]*lint:ignore|#nosec|#!?\[(allow|expect)\(|\bTODO\b|\bFIXME\b|\b(it|test|describe)\.(skip|only)\(|\bt\.Skip'

check_forbidden() {
  local dir found=0
  for dir in cmd internal web/src desktop/src-tauri/src desktop/src-tauri/build.rs deploy; do
    [ -e "$dir" ] || continue
    if grep -rnE --exclude='.env*' "$forbidden" "$dir"; then
      found=1
    fi
  done
  if [ "$found" -ne 0 ]; then
    echo "check: ditemukan pola terlarang (lihat AGENTS.md)" >&2
    exit 1
  fi
}

check_go() {
  go vet "$target"
  golangci-lint run "$target"
  go test "$target"
}

check_web() {
  (
    cd web
    npx --no-install eslint . --max-warnings 0
    npx --no-install tsc -b
    npx --no-install vitest run
    npm run build
  )
}

check_desktop() {
  (
    cd desktop/src-tauri
    cargo fmt --check
    cargo clippy --all-targets -- -D warnings -D clippy::allow_attributes
    cargo test
  )
}

check_forbidden

case "$part" in
  go) check_go ;;
  web) check_web ;;
  desktop) check_desktop ;;
  all)
    if [ -f go.mod ]; then check_go; fi
    if [ -f web/package.json ]; then check_web; fi
    if [ -f desktop/src-tauri/Cargo.toml ]; then check_desktop; fi
    ;;
  *)
    echo "pakai: scripts/check.sh [all|go|web|desktop] [paket-go]" >&2
    exit 2
    ;;
esac
