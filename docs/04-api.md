# API

Prefix: `/api/v1`. Format JSON, kecuali upload file (`multipart/form-data`).
Semua endpoint butuh sesi, kecuali login. Izin: lihat [05-hak-akses.md](05-hak-akses.md).

## Sesi

Login membuat cookie `HttpOnly`, `Secure`, `SameSite=Lax`. Masa berlaku awal 7 hari.

## Format error

```json
{ "error": { "code": "invalid_transition", "message": "Status tidak bisa diubah" } }
```

| HTTP | code | Kapan |
| --- | --- | --- |
| 400 | `validation_error` | Input salah |
| 401 | `unauthenticated` | Tidak ada sesi |
| 403 | `forbidden` | Boleh melihat, tidak boleh melakukan aksi; juga `Origin` tidak sah |
| 404 | `not_found` | Tidak ada, atau tidak boleh dilihat |
| 409 | `invalid_transition` | Perubahan status tidak sah |
| 413 | `file_too_large` | Melebihi batas |
| 422 | `file_rejected` | Tipe ditolak atau terdeteksi virus |
| 429 | `rate_limited` | Terlalu banyak percobaan |
| 405 | `method_not_allowed` | Method tidak didukung endpoint |
| 500 | `internal_error` | Kesalahan server; detail tidak dikirim ke klien |
| 503 | `scanner_unavailable` | ClamAV tidak bisa dihubungi |

Data yang bentrok dengan data lain (email atau nama divisi yang sudah dipakai) dijawab 400 `validation_error`.

## Format daftar

Endpoint daftar mengembalikan `{ "items": [ ... ] }`. Endpoint dengan `before` menambah `next_before`: nilai untuk halaman berikutnya, atau `null` jika habis.

## Endpoint

| Method dan path | Body atau query | Fungsi |
| --- | --- | --- |
| `POST /auth/login` | `email`, `password` | Masuk |
| `POST /auth/logout` | | Cabut sesi |
| `GET /me` | | Profil sendiri |
| `GET /users` | `division_id?` | Direktori: `id`, `name`, `role`, `division_id`, `is_active`; admin juga mendapat `email`, `created_at` |
| `POST /users` | `name`, `email`, `password`, `role`, `division_id` | Buat akun |
| `PATCH /users/{id}` | `name?`, `role?`, `division_id?`, `is_active?` | Ubah akun |
| `GET /divisions` | | Daftar divisi |
| `POST /divisions` | `name` | Buat divisi |
| `PATCH /divisions/{id}` | `name` | Ubah divisi |
| `GET /conversations` | `scope?=all` | Daftar dan jumlah belum dibaca. `scope=all` hanya untuk admin: semua channel non-DM, metadata saja |
| `POST /conversations` | `type`, `user_id` (dm) atau `name`, `member_ids`, `division_id?` (division, wajib untuk admin) | Buat percakapan |
| `PUT /conversations/{id}/members/{userId}` | | Tambah anggota |
| `DELETE /conversations/{id}/members/{userId}` | | Keluarkan anggota |
| `GET /conversations/{id}/messages` | `before?`, `after?`, `limit` (maks 50) | Riwayat |
| `POST /conversations/{id}/messages` | `client_msg_id`, `body`, `reply_to?` | Kirim pesan |
| `POST /conversations/{id}/read` | `last_read_message_id` | Tandai dibaca |
| `POST /files` | multipart, lihat [07-file.md](07-file.md) | Unggah dan kirim |
| `GET /files/{id}` | | Metadata; pemilik juga melihat status unduh |
| `GET /files/{id}/download` | | Unduh |
| `DELETE /files/{id}/recipients/{userId}` | | Cabut akses satu penerima |
| `DELETE /files/{id}` | | Cabut akses semua selain pemilik |
| `GET /tasks` | `scope=mine` atau `division` | Daftar tugas |
| `POST /tasks` | `title`, `description?`, `priority?`, `due_at?`, `assignee_ids` | Buat tugas |
| `GET /tasks/{id}` | | Detail, komentar, riwayat, lampiran |
| `PATCH /tasks/{id}` | `title?`, `description?`, `priority?`, `due_at?` | Ubah tugas |
| `PATCH /tasks/{id}/assignees/{userId}` | `status`, `note?` | Ubah status |
| `POST /tasks/{id}/comments` | `body` | Komentar |
| `GET /notifications` | `before?` | Daftar notifikasi |
| `POST /notifications/read` | `ids` | Tandai dibaca |
| `GET /audit-logs` | `before?` | Audit log |
| `GET /ws` | | Upgrade ke WebSocket. Request tanpa header upgrade ditolak 400 |

## WebSocket

Autentikasi memakai cookie saat upgrade. Server memeriksa `Origin`. Logout menutup WebSocket milik sesi itu; menonaktifkan user menutup semua WebSocket-nya.
Amplop pesan:

```json
{ "type": "message.new", "data": { } }
```

| Event | Arah | `data` |
| --- | --- | --- |
| `message.new` | server ke klien | objek pesan |
| `message.read` | server ke klien | `conversation_id`, `user_id`, `last_read_message_id` |
| `typing` | dua arah | `conversation_id` (server menambah `user_id`) |
| `presence` | server ke klien | `user_id`, `online`. Dikirim ke semua user yang online; saat tersambung klien menerima daftar user yang sedang online |
| `conversation.updated` | server ke klien | `conversation_id`. Dikirim ke anggota saat percakapan dibuat, diganti nama, atau anggotanya berubah, termasuk ke anggota yang dikeluarkan dan termasuk perubahan oleh sistem (user baru, pindah divisi, ganti nama divisi) |
| `file.received` | server ke klien | `file_id`, `sender_id`, `original_name` |
| `task.assigned` | server ke klien | `task_id` |
| `task.updated` | server ke klien | `task_id`, `user_id`, `status` |

Mengirim pesan dilakukan lewat REST, bukan WebSocket.

## Notifikasi

`Notifier.NotifyTx` menyimpan baris `notifications` dalam transaksi perubahan yang memicunya. Event realtime dikirim terpisah setelah commit oleh modul pemilik lewat `Publisher`.

| `type` | `payload` | Dibuat oleh |
| --- | --- | --- |
| `mention` | `conversation_id`, `message_id`, `sender_id` | chat |
| `file.received` | `file_id`, `sender_id`, `original_name` | file, hanya untuk penerima langsung (`recipient_ids`) |
| `task.assigned` | `task_id` | tugas |
| `task.updated` | `task_id`, `user_id`, `status` | tugas |

Objek pesan:

```json
{
  "id": 1024,
  "conversation_id": "uuid",
  "sender_id": "uuid",
  "body": "teks",
  "reply_to": null,
  "client_msg_id": "uuid",
  "files": [{ "id": "uuid", "original_name": "laporan.pdf", "size_bytes": 12345 }],
  "created_at": "2026-12-14T04:56:00Z"
}
```

## Sambung ulang

Setelah koneksi putus, klien:

1. Menyambung ulang dengan jeda yang membesar.
2. Mengambil pesan terlewat dengan `after=<id terakhir>` per percakapan.
3. Memuat ulang daftar percakapan, tugas, dan notifikasi.
