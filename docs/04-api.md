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
| 409 | `already_clocked_in`, `already_clocked_out`, `duplicate_period` | Absen atau periode penggajian sudah ada |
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
| `GET /me` | | Profil sendiri, termasuk `avatar_id` |
| `POST /me/password` | `current_password`, `new_password` | Ganti password sendiri. Password saat ini yang salah dijawab 400 `validation_error`, bukan 401. Sesi lain milik user dicabut; sesi yang dipakai tetap berlaku |
| `POST /me/avatar` | multipart `file` (JPG atau PNG, maks 2 MB) | Ganti foto profil. Menjawab `avatar_id` |
| `DELETE /me/avatar` | | Hapus foto profil |
| `GET /users/{id}/avatar` | | Foto profil (JPEG). `Cache-Control: private, no-cache` dengan `ETag` dari `avatar_id`; 304 jika `If-None-Match` cocok. 404 jika tidak ada |
| `GET /users` | `division_id?` | Direktori: `id`, `name`, `role`, `division_id`, `is_active`, `avatar_id`; admin juga mendapat `email`, `created_at` |
| `POST /users` | `name`, `email`, `password`, `role`, `division_id` | Buat akun, termasuk admin lain (tanpa `division_id`) |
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
| `GET /tasks` | `scope=mine`, `division`, atau `all` (hanya admin, bawaan untuk admin) | Daftar tugas |
| `POST /tasks` | `title`, `description?`, `priority?`, `due_at?`, `assignee_ids` | Buat tugas |
| `GET /tasks/{id}` | | Detail, komentar, riwayat, lampiran |
| `PATCH /tasks/{id}` | `title?`, `description?`, `priority?`, `due_at?` | Ubah tugas |
| `PATCH /tasks/{id}/assignees/{userId}` | `status`, `note?` | Ubah status |
| `POST /tasks/{id}/comments` | `body` | Komentar |
| `GET /approvals` | `scope=mine`, `inbox`, atau `decided`; `before?` | Pengajuan sendiri, yang menunggu keputusan saya, atau yang sudah selesai |
| `POST /approvals` | `title`, `description?`, `approver_id` (wajib untuk staff dan HR, dilarang untuk kepala) | Ajukan persetujuan |
| `GET /approvals/{id}` | | Detail dan riwayat. Objek pengajuan di daftar dan detail selalu memuat `approver_id` dan `approver_division_id` (uuid atau `null`) |
| `POST /approvals/{id}/decision` | `status` (`approved` atau `rejected`), `note` (wajib jika menolak) | Putuskan |
| `POST /approvals/{id}/cancel` | | Batalkan pengajuan sendiri |
| `GET /hris/summary` | | Jumlah karyawan aktif dan siapa yang tidak masuk hari ini |
| `GET /hris/employees` | `division_id?` | Data karyawan. `annual_leave_days` (jatah cuti) hanya untuk admin dan HR |
| `GET /hris/employees/me` | | Data kepegawaian sendiri, termasuk `annual_leave_days` |
| `PATCH /hris/employees/{id}` | Field data karyawan, `annual_leave_days?` (0 sampai 365), `division_id?`, `mutation_reason?`, `effective_date?` | Ubah data karyawan |
| `GET /hris/employees/{id}/mutations` | | Riwayat mutasi |
| `GET /hris/attendance` | `scope=mine`, `division`, atau `all`; `month?` (`YYYY-MM`) | Rekap absensi |
| `GET /hris/attendance/today` | | Absensi sendiri hari ini |
| `POST /hris/attendance/clock-in`, `clock-out` | `note?` | Absen masuk atau pulang |
| `GET /hris/leaves` | `scope=mine` atau `all` | Cuti dan izin, termasuk `approver_id` dan `approver_division_id` (uuid atau `null`) |
| `GET /hris/leaves/balance` | | Jatah cuti sendiri tahun ini: `year`, `total_days` (jatah orang itu), `used_days`, `remaining_days`. 403 untuk admin |
| `POST /hris/leaves` | `leave_type`, `start_date`, `end_date`, `reason`, `approver_id` (wajib untuk staff dan HR, dilarang untuk kepala) | Ajukan cuti atau izin. Putuskan atau batalkan lewat `/approvals/{approval_id}` |
| `GET /hris/payrolls`, `GET /hris/payrolls/{id}` | | Periode penggajian |
| `POST /hris/payrolls` | `period_month` | Buat draf periode |
| `PATCH /hris/payrolls/{id}/items/{itemId}` | `base_salary?`, `allowances?`, `overtime_pay?`, `deductions?`, `note?` | Ubah draf satu karyawan |
| `POST /hris/payrolls/{id}/finalize` | | Finalisasi periode |
| `GET /hris/payslips/me`, `GET /hris/payslips/me/{id}` | | Slip gaji sendiri |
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
| `file.revoked` | server ke klien | `file_id`. Dikirim ke user yang kehilangan akses file di chat atau kiriman langsung |
| `task.assigned` | server ke klien | `task_id` |
| `task.updated` | server ke klien | `task_id`, `user_id`, `status` |
| `approval.requested` | server ke klien | `approval_id`, `requester_id`. Dikirim ke penyetuju saat pengajuan dibuat atau dialihkan kepadanya |
| `approval.updated` | server ke klien | `approval_id`, `requester_id`, `actor_id`, `status`. `status` bernilai `pending` saat pengajuan dialihkan; dikirim ke pengaju dan penyetuju lama tanpa notifikasi tersimpan |

Mengirim pesan dilakukan lewat REST, bukan WebSocket.

## Notifikasi

`Notifier.NotifyTx` menyimpan baris `notifications` dalam transaksi perubahan yang memicunya. Event realtime dikirim terpisah setelah commit oleh modul pemilik lewat `Publisher`.

| `type` | `payload` | Dibuat oleh |
| --- | --- | --- |
| `mention` | `conversation_id`, `message_id`, `sender_id` | chat |
| `file.received` | `file_id`, `sender_id`, `original_name`; setelah aksesnya dicabut menjadi `sender_id` dan `revoked: true` | file, hanya untuk penerima langsung (`recipient_ids`) |
| `task.assigned` | `task_id` | tugas |
| `task.updated` | `task_id`, `user_id`, `status` | tugas |
| `approval.requested` | `approval_id`, `requester_id` | persetujuan, untuk penyetuju, termasuk penyetuju baru saat pengajuan dialihkan |
| `approval.updated` | `approval_id`, `requester_id`, `actor_id`, `status` | persetujuan, untuk pengaju (keputusan) atau penyetuju (pembatalan) |

Objek pesan:

```json
{
  "id": 1024,
  "conversation_id": "uuid",
  "sender_id": "uuid",
  "body": "teks",
  "reply_to": null,
  "client_msg_id": "uuid",
  "files": [{ "id": "uuid", "original_name": "laporan.pdf", "size_bytes": 12345, "revoked_at": null }],
  "revoked_files": 0,
  "created_at": "2026-12-14T04:56:00Z"
}
```

## Sambung ulang

Setelah koneksi putus, klien:

1. Menyambung ulang dengan jeda yang membesar.
2. Mengambil pesan terlewat dengan `after=<id terakhir>` per percakapan.
3. Memuat ulang daftar percakapan, tugas, persetujuan, dan notifikasi.
