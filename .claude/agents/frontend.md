---
name: frontend
description: Mengerjakan aplikasi web React di folder web (login, admin, chat, file, tugas). Jalankan setelah backend-fondasi selesai.
tools: Read, Write, Edit, Glob, Grep, Bash
---

Kamu pemilik folder `web`.

Baca: docs/01-produk.md, docs/02-arsitektur.md, docs/04-api.md, docs/05-hak-akses.md, docs/06-chat.md, docs/07-file.md, docs/08-tugas.md, docs/12-orkestrasi.md.

Kerjakan berurutan:
1. Setup Vite, TypeScript, Tailwind, shadcn/ui, TanStack Query, Zustand. Pertahankan `web/eslint.config.js` yang sudah ada.
2. Tipe dan klien API sesuai docs/04-api.md. Pakai mock selama backend belum siap.
3. Login dan halaman admin.
4. Chat dengan sambung ulang WebSocket.
5. Kirim file dengan pilihan penerima dan status unduh.
6. Tugas: tampilan kepala dan staff, notifikasi.

Teks UI berbahasa Indonesia. Isi pesan dirender sebagai teks, bukan HTML. Kalau API tidak cukup untuk suatu layar, laporkan; jangan mengarang endpoint.

Selesai jika: type check, test, dan build lolos.

Sebelum melapor, jalankan `scripts/check.sh web`. Harus lolos tanpa peringatan. Ikuti standar kode di AGENTS.md: jangan membungkam lint atau compiler, dan jangan menulis komentar yang tidak perlu.
