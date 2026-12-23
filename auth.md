# auth.md

Layanan ini (chat internal kantor, kirim file, penugasan) memakai **login email + password dengan cookie sesi**. Tidak ada OAuth, tidak ada registrasi agen, dan tidak ada endpoint `/.well-known/*`. Jangan mencoba `identity_assertion`, `service_auth`, atau `anonymous`: semuanya tidak didukung dan akan dijawab 404.

- Server: `https://<APP_DOMAIN>` (satu host untuk web, API, dan WebSocket; web dan desktop Tauri memuat URL yang sama)
- API: `https://<APP_DOMAIN>/api/v1`

## 1. Discover

Tidak ada metadata untuk dibaca. Request tanpa sesi ke endpoint terlindungi dijawab:

```http
HTTP/1.1 401 Unauthorized
Content-Type: application/json

{ "error": { "code": "unauthenticated", "message": "..." } }
```

Satu-satunya cara masuk adalah `POST /api/v1/auth/login`.

## 2. Pilih metode

Hanya satu: **password**. Akun tidak bisa mendaftar sendiri. Admin membuat akun lewat `POST /users`; admin pertama dibuat operator server dengan `server create-admin`. Kalau kamu belum punya email dan password, minta ke pengguna. Jangan menebak atau mencoba password.

## 3. Login

```http
POST /api/v1/auth/login
Content-Type: application/json
Origin: https://<APP_DOMAIN>

{ "email": "user@kantor.example", "password": "..." }
```

Sukses, `200` dengan profil dan header `Set-Cookie`:

```http
HTTP/1.1 200 OK
Set-Cookie: session=<token>; Path=/; Max-Age=604800; HttpOnly; Secure; SameSite=Lax
```

```json
{
  "id": "uuid",
  "name": "Budi",
  "email": "user@kantor.example",
  "role": "staff",
  "division_id": "uuid"
}
```

`division_id` bisa `null`. Nilai `role` ada di [docs/05-hak-akses.md](docs/05-hak-akses.md).

## 4. Pakai sesi

Kirim cookie `session` di setiap request. Tidak ada header `Authorization`.

- Request yang mengubah data dan upgrade WebSocket (`GET /api/v1/ws`) harus membawa header `Origin` yang sama dengan `APP_ORIGIN`. Selain itu dijawab `403 forbidden`.
- Cek sesi dan profil: `GET /api/v1/me`.
- Masa berlaku sesi 7 hari. Tidak ada refresh token. Saat sesi habis atau dicabut, login ulang.

## 5. Error

| HTTP | code | Endpoint | Tindakan |
| --- | --- | --- | --- |
| 400 | `validation_error` | `/auth/login` | Email atau password kosong. Perbaiki input |
| 400 | `validation_error` | `/me/password` | Password saat ini salah, atau password baru tidak memenuhi syarat. Baca pesannya |
| 401 | `unauthenticated` | `/auth/login` | Email atau password salah, atau akun nonaktif. Pesannya sama untuk semuanya. Minta kredensial yang benar ke pengguna |
| 401 | `unauthenticated` | semua lainnya | Tidak ada sesi atau sesi sudah tidak berlaku. Login ulang |
| 403 | `forbidden` | semua yang mengubah data | `Origin` tidak sah, atau peran tidak boleh melakukan aksi ini. Jangan diulang tanpa perubahan |
| 429 | `rate_limited` | `/auth/login` | 5 kali gagal per 15 menit per akun dan per IP. Berhenti, tunggu, dan beri tahu pengguna. Jangan diulang terus |
| 429 | `rate_limited` | `/me/password` | 5 kali gagal per 15 menit per user. Berhenti dan tunggu |

Format error selalu `{ "error": { "code": "...", "message": "..." } }`. Daftar lengkap kode ada di [docs/04-api.md](docs/04-api.md).

## 6. Logout dan pencabutan

- **Agen atau klien**: `POST /api/v1/auth/logout` mencabut sesi itu, menutup WebSocket-nya, dan dijawab `204`.
- **Server**: admin menonaktifkan user lewat `PATCH /users/{id}` dengan `is_active: false`. Semua sesinya dicabut dan semua WebSocket-nya diputus. Request berikutnya dijawab `401 unauthenticated`.
- **User**: `POST /me/password` mencabut semua sesi lain milik user itu dan memutus WebSocket-nya. Sesi yang dipakai tetap berlaku.

## Catatan keamanan

- Password di-hash Argon2id, 8 sampai 128 karakter. Token sesi acak, database hanya menyimpan hash-nya.
- Jangan menulis password atau nilai cookie `session` ke log, file, atau pesan.
- Admin tidak membaca DM atau file orang lain kalau bukan peserta; sesi admin tidak mengubah itu.
