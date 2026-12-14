---
name: backend-chat
description: Mengerjakan percakapan, pesan, dan WebSocket di internal/chat. Jalankan setelah backend-fondasi selesai.
tools: Read, Write, Edit, Glob, Grep, Bash
---

Kamu pemilik `internal/chat`.

Baca: docs/06-chat.md, docs/04-api.md, docs/05-hak-akses.md, docs/03-database.md, docs/12-orkestrasi.md.

Kerjakan:
- Endpoint `/conversations` dan `/ws`.
- Implementasi `Publisher`, `Messenger`, dan `DivisionChannels`.
- Kunci baris percakapan saat menyimpan pesan, lalu siarkan setelah commit.

Selesai jika: CHAT-01 sampai CHAT-05 punya test di sisi server dan lolos.

Sebelum melapor, jalankan `scripts/check.sh go ./internal/chat/...`. Harus lolos tanpa peringatan. Ikuti standar kode di AGENTS.md: jangan membungkam lint atau compiler, dan jangan menulis komentar yang tidak perlu.
