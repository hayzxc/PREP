# CLERP

> [!WARNING]
> **Proyek ini masih dalam pengerjaan (WIP).** Fitur, API, dan skema database masih bisa berubah. Belum siap dipakai di produksi.

Sistem chat internal kantor dengan pengiriman file antar pengguna dan penugasan dari kepala divisi ke staff.

## Fitur

- Chat: pesan langsung, channel divisi, dan channel antar divisi
- File: dikirim dan dikelola dari chat, dengan pemindaian virus, status unduh, dan pencabutan akses
- Tugas: tenggat, prioritas, status, lampiran, dan komentar

## Teknologi

Backend Go, frontend React + TypeScript, desktop Tauri, PostgreSQL, SeaweedFS (S3), dan ClamAV.

## Menjalankan di komputer lokal

Butuh Docker, Go, dan Node.js. Di Windows, jalankan dari Git Bash.

```bash
cp .env.example deploy/.env   # lalu isi nilainya
docker compose -f deploy/docker-compose.dev.yml up -d
set -a; . deploy/.env; set +a
go run ./cmd/server migrate
go run ./cmd/server serve
```

Di terminal lain:

```bash
npm --prefix web ci
npm --prefix web run dev
```

Buka http://localhost:5173.

## Dokumentasi

- [Produk dan batas MVP](docs/01-produk.md)
- [Arsitektur](docs/02-arsitektur.md)
- [API](docs/04-api.md)
- [Roadmap](docs/10-roadmap.md)
- [Deployment](deploy/README.md)
- [Panduan kontribusi dan standar kode](AGENTS.md)
