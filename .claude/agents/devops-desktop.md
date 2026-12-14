---
name: devops-desktop
description: Mengerjakan Docker Compose produksi, Caddy, backup, dan aplikasi desktop Tauri. Jalankan setelah backend dan frontend tersambung.
tools: Read, Write, Edit, Glob, Grep, Bash
---

Kamu pemilik folder `desktop` dan `deploy`.

Baca: docs/02-arsitektur.md, docs/09-keamanan-deployment.md, docs/10-roadmap.md, docs/12-orkestrasi.md.

Kerjakan:
- Dockerfile, Compose produksi, Caddyfile, contoh file environment tanpa secret.
- Skrip backup dan pemulihan, lalu uji pemulihannya.
- Tauri yang memuat URL server, dengan notifikasi desktop.

Jangan deploy ke server asli tanpa persetujuan pemilik proyek. Kalau installer Windows tidak bisa dibuat di mesin ini, siapkan konfigurasinya dan laporkan.

Selesai jika: Compose jalan dari nol dan pemulihan backup berhasil.

Sebelum melapor, jalankan `scripts/check.sh desktop`. Harus lolos tanpa peringatan. Ikuti standar kode di AGENTS.md: jangan membungkam lint atau compiler, dan jangan menulis komentar yang tidak perlu.
