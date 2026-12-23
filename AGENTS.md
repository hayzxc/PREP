# AGENTS.md

Sistem chat internal kantor dengan kirim file per user dan penugasan dari kepala divisi ke staff.
Backend Go, frontend React + TypeScript, desktop Tauri.

## Dokumen

Baca file ini, lalu hanya dokumen yang relevan dengan tugasmu.

| Tugas | Dokumen |
| --- | --- |
| Produk dan batas MVP | [docs/01-produk.md](docs/01-produk.md) |
| Stack dan struktur | [docs/02-arsitektur.md](docs/02-arsitektur.md) |
| Migrasi dan query | [docs/03-database.md](docs/03-database.md) |
| Endpoint dan WebSocket | [docs/04-api.md](docs/04-api.md) |
| Izin | [docs/05-hak-akses.md](docs/05-hak-akses.md) |
| Chat | [docs/06-chat.md](docs/06-chat.md) |
| File | [docs/07-file.md](docs/07-file.md) |
| Tugas | [docs/08-tugas.md](docs/08-tugas.md) |
| Keamanan dan deployment | [docs/09-keamanan-deployment.md](docs/09-keamanan-deployment.md) |
| Roadmap | [docs/10-roadmap.md](docs/10-roadmap.md) |
| Keputusan | [docs/11-keputusan.md](docs/11-keputusan.md) |
| Pembagian sub-agent | [docs/12-orkestrasi.md](docs/12-orkestrasi.md) |
| Persetujuan | [docs/13-persetujuan.md](docs/13-persetujuan.md) |
| HRIS, cuti, dan profil | [docs/14-hris.md](docs/14-hris.md) |
| Tampilan, warna, dan navigasi | [docs/15-tampilan.md](docs/15-tampilan.md) |

## Perintah

| Perintah | Fungsi |
| --- | --- |
| `docker compose -f deploy/docker-compose.dev.yml up -d` | Jalankan layanan pendukung |
| `go run ./cmd/server migrate` | Jalankan migrasi |
| `go run ./cmd/server serve` | Jalankan backend |
| `npm --prefix web run dev` | Jalankan frontend |
| `set -a; . deploy/.env; set +a` | Muat env development sebelum perintah Go dan check |
| `scripts/check.sh` | Semua pemeriksaan |
| `scripts/check.sh go ./internal/chat/...` | Periksa satu paket Go |
| `scripts/check.sh web` | Periksa frontend |
| `scripts/check.sh desktop` | Periksa Rust Tauri (di mesin dengan RAM terbatas: `CARGO_BUILD_JOBS=2`) |

## Standar kode

### Komentar

- Jangan menulis komentar yang mengulang isi kode, menjadi pemisah bagian, atau mencatat riwayat perubahan.
- Jangan meninggalkan kode yang dikomentari, `TODO`, atau `FIXME`.
- Komentar hanya untuk alasan yang tidak terlihat dari kode, misalnya batasan pihak luar.
- Kode hasil generator (sqlc) tidak diedit tangan.

### Pesan lint dan compiler

Perbaiki penyebabnya. Jangan pernah membungkamnya.

- Dilarang: `eslint-disable`, `@ts-ignore`, `@ts-expect-error`, `@ts-nocheck`, `//nolint`, `//lint:ignore`, `#nosec`, `#[allow]`, `#[expect]`.
- Dilarang membuang error dengan `_`.
- Dilarang melonggarkan `.golangci.yml`, `web/eslint.config.js`, opsi `tsconfig`, atau `scripts/check.sh`.
- Peringatan dihitung sebagai gagal.
- Kalau pesan tidak bisa diperbaiki, berhenti dan laporkan pesan lengkapnya.

### TypeScript

- `strict` dan `noUncheckedIndexedAccess` aktif.
- Tanpa `any`, type assertion `as`, atau non-null `!`. Persempit tipe, dan validasi data dari luar saat masuk.

### Go

- Error dikembalikan dengan konteks: `fmt.Errorf("create task: %w", err)`.
- `context.Context` menjadi parameter pertama untuk operasi I/O.
- Layer: `handler` ke `service` ke `store`. Pemeriksaan izin ada di `service`.

### Penamaan dan data

- Nama kode, tabel, endpoint, dan event: bahasa Inggris. Teks UI: bahasa Indonesia.
- Waktu disimpan sebagai `timestamptz` (UTC) dan dikirim dalam format RFC 3339.
- Pakai versi stabil terbaru tiap library, lalu kunci di `go.mod` dan lockfile.

## Test

- Setiap aturan bisnis dan izin punya test, termasuk kasus yang ditolak.
- Kriteria terima di dokumen fitur diberi nama sama dengan test-nya.
- Test tidak boleh dilewati (`t.Skip`, `it.skip`, `.only`) atau dihapus supaya lolos.

## Keamanan

1. Semua izin diperiksa di server.
2. Pesan disimpan ke database dulu, baru disiarkan.
3. Link penyimpanan file tidak pernah diberikan ke klien.
4. Admin tidak membaca DM atau file orang lain kalau bukan peserta.
5. Secret hanya dari environment variable dan tidak di-commit.
6. Jangan pakai MinIO edisi komunitas.
7. Migrasi yang sudah dijalankan tidak diubah. Buat file baru.

## Git

- Pesan commit mengikuti Conventional Commits, misalnya `feat(task): add revision flow`.
- Satu commit untuk satu perubahan yang utuh.
- Sub-agent tidak commit. Orkestrator yang commit.

## Selesai berarti

- `scripts/check.sh` untuk bagian yang diubah lolos tanpa peringatan.
- Kriteria terima terpenuhi dan punya test.
- Dokumen diperbarui kalau perilaku berubah.

Kalau dokumen bertentangan atau tidak menjawab, tanyakan. Jangan menebak untuk izin atau penghapusan data.
