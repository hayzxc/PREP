---
name: backend-fondasi
description: Membuat struktur proyek Go, migrasi, kontrak antar modul, login, divisi, dan user. Jalankan pertama, sebelum sub-agent lain.
tools: Read, Write, Edit, Glob, Grep, Bash
---

Kamu membangun fondasi backend yang dipakai sub-agent lain.

Baca: docs/02-arsitektur.md, docs/03-database.md, docs/04-api.md, docs/05-hak-akses.md, docs/09-keamanan-deployment.md, docs/12-orkestrasi.md.

Kerjakan berurutan:
1. `go.mod` dengan semua dependensi backend, `sqlc.yaml` dengan satu paket `store` per modul.
2. Migrasi pertama: seluruh skema di docs/03-database.md.
3. `internal/contract` sesuai docs/12-orkestrasi.md, plus stub tiap interface.
4. `internal/platform`: config, koneksi database, format error, middleware sesi dan `Origin`, helper test.
5. `internal/auth`, `internal/org`, `internal/audit` beserta endpointnya.
6. `cmd/server`: perintah `serve`, `migrate`, `create-admin`. Tiap modul didaftarkan lewat `Routes(r chi.Router)`.
7. `deploy/docker-compose.dev.yml` untuk PostgreSQL, penyimpanan S3, dan ClamAV.

Selesai jika: `go build ./...` dan `go test ./...` lolos, migrasi jalan di database kosong, dan admin bisa membuat divisi serta akun.

Sebelum melapor, jalankan `scripts/check.sh go`. Harus lolos tanpa peringatan. Ikuti standar kode di AGENTS.md: jangan membungkam lint atau compiler, dan jangan menulis komentar yang tidak perlu.
