# Keamanan dan deployment

## Keamanan

- Password di-hash dengan Argon2id.
- Login dibatasi: awal 5 kali gagal per 15 menit per akun dan per IP.
- Token sesi acak; database hanya menyimpan hash-nya.
- HTTPS wajib.
- WebSocket dan request yang mengubah data memeriksa `Origin` (perlindungan CSRF).
- Audit log untuk: login gagal, perubahan akun dan peran, perubahan anggota channel, pencabutan file.

## Akun admin pertama

Dibuat lewat perintah `server create-admin`. Tidak ada endpoint pendaftaran publik dan tidak ada password bawaan.

## Deployment

Docker Compose di satu server: `caddy`, `app`, `postgres`, `storage` (SeaweedFS atau Garage), `clamav`.

- Hanya Caddy yang membuka port ke jaringan.
- Batas ukuran di ClamAV (`StreamMaxLength`, `MaxFileSize`, `MaxScanSize`) harus sama atau lebih besar dari batas upload.
- ClamAV butuh RAM beberapa GB; perhitungkan saat memilih server.

## Environment variable

| Nama | Isi |
| --- | --- |
| `DATABASE_URL` | Koneksi PostgreSQL |
| `APP_ORIGIN` | Alamat aplikasi, untuk cek `Origin` |
| `S3_ENDPOINT`, `S3_BUCKET`, `S3_ACCESS_KEY`, `S3_SECRET_KEY` | Penyimpanan file |
| `CLAMAV_ADDR` | Alamat ClamAV |
| `MAX_UPLOAD_MB` | Awal 100 |

## Backup

- Harian: PostgreSQL dan isi penyimpanan file, disalin ke mesin lain.
- Uji pemulihan secara berkala, minimal sekali sebelum uji coba.
