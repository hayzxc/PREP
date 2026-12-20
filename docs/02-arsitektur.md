# Arsitektur

## Stack

| Lapisan | Pilihan |
| --- | --- |
| UI | React, TypeScript, Vite |
| Tampilan | Tailwind CSS, shadcn/ui |
| Data di klien | TanStack Query (data server), Zustand (state realtime) |
| Desktop | Tauri |
| Mobile | PWA |
| Backend | Go, chi, coder/websocket |
| Database | PostgreSQL, pgx, sqlc |
| Migrasi | goose |
| Penyimpanan file | S3 compatible: SeaweedFS atau Garage |
| Pemindai virus | ClamAV |
| Reverse proxy | Caddy |
| Redis | Hanya kalau instance Go lebih dari satu |

Bentuk backend: modular monolith (satu binary), bukan microservices.

## Komponen

```mermaid
flowchart TD
  C[React: browser dan Tauri] <--> P[Caddy HTTPS]
  P <--> A[Go: REST API dan WebSocket hub]
  A --> DB[(PostgreSQL)]
  A --> S[(Penyimpanan S3)]
  A --> V[ClamAV]
  A -.opsional.-> R[(Redis)]
```

## Struktur proyek

```text
/cmd/server/main.go      perintah: serve, migrate, create-admin
/internal/auth           login, sesi
/internal/org            divisi, user
/internal/chat           percakapan, pesan, hub WebSocket
/internal/file           upload, izin, storage
/internal/task           tugas, komentar, riwayat
/internal/approval       persetujuan untuk semua modul
/internal/hris           karyawan, absensi, cuti, penggajian
/internal/avatar         foto profil
/internal/notify         notifikasi
/internal/audit          audit log
/internal/contract       interface antar modul
/internal/platform       db, config, middleware
/migrations
/web                     React
/desktop                 Tauri
/deploy                  docker-compose.yml, Caddyfile
```

## Antarmuka internal

- Modul lain mengakses penyimpanan hanya lewat interface `Storage` (`Put`, `Get`, `Delete`).
- Modul lain mengirim event realtime hanya lewat interface `Publisher`. Implementasi awal di memori; Redis bisa menggantikannya tanpa mengubah modul fitur.

## Desktop

Jendela Tauri memuat URL server yang sama dengan versi web. Dengan begitu cookie sesi dan pemeriksaan `Origin` tetap berlaku. Alamat server diatur saat build lewat `INVENTARIS_SERVER_URL` (harus https kecuali loopback). Build release gagal kalau variabel ini tidak di-set; build debug dan test memakai `INVENTARIS_DEV_SERVER_URL` (`https://localhost`).

- Navigasi hanya ke origin server; jendela baru selalu ditolak.
- Notifikasi memakai plugin notifikasi Tauri, yang menggantikan `window.Notification` sehingga kode web tidak berubah. Halaman remote hanya mendapat dua izin: `notification:allow-notify` dan `notification:allow-request-permission`.
- Installer Windows: NSIS dan MSI dari `npx tauri build` di `desktop/`. Lihat `desktop/README.md`.
