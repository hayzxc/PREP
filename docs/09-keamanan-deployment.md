# Keamanan dan deployment

## Keamanan

- Password di-hash dengan Argon2id. Panjang 8 sampai 128 karakter.
- Login dibatasi: awal 5 kali gagal per 15 menit per akun dan per IP. Penghitung disimpan di memori, jadi hanya berlaku untuk satu instance.
- Token sesi acak; database hanya menyimpan hash-nya.
- HTTPS wajib.
- WebSocket dan request yang mengubah data memeriksa `Origin` (perlindungan CSRF).
- Audit log untuk: login gagal, perubahan akun dan peran, perubahan anggota channel, pencabutan file.

## Akun admin pertama

Dibuat lewat perintah `server create-admin -name <nama> -email <email>`. Password dibaca dari `ADMIN_PASSWORD` atau satu baris dari stdin. Perintah ditolak jika sudah ada admin aktif. Tidak ada endpoint pendaftaran publik dan tidak ada password bawaan.

## Deployment

Docker Compose di satu server: `caddy`, `app`, `postgres`, `storage` (SeaweedFS), `clamav`, ditambah `migrate` yang berjalan sekali sebelum `app`. Langkah lengkap ada di `deploy/README.md`.

- `APP_DOMAIN` menentukan nama host; `APP_ORIGIN` dibentuk menjadi `https://APP_DOMAIN`. `CADDY_TLS` berisi `internal` (CA lokal Caddy, root CA harus dipasang di tiap PC) atau email untuk Let's Encrypt.
- Peringatan `TRUST_PROXY` di log app memang muncul di compose produksi, karena app mendengar di jaringan internal Docker yang port-nya tidak dipublikasikan.

- Hanya Caddy yang membuka port ke jaringan.
- Di belakang Caddy, `TRUST_PROXY=true` wajib. Tanpanya semua request terlihat dari satu IP, dan 5 kali gagal dari siapa pun mengunci login semua orang. Dengan `TRUST_PROXY=true`, app tidak boleh bisa diakses langsung, karena `X-Forwarded-For` palsu akan melewati batas per IP. Server memberi peringatan saat start jika `TRUST_PROXY=true` dan `LISTEN_ADDR` bukan loopback.
- WebSocket ditutup saat sesinya kedaluwarsa, dicabut, atau user dinonaktifkan.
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
| `LISTEN_ADDR` | Alamat server Go, default `127.0.0.1:8080` |
| `TRUST_PROXY` | `true` jika di belakang reverse proxy: IP klien diambil dari nilai terakhir `X-Forwarded-For`. Default `false` |
| `ADMIN_PASSWORD` | Opsional, hanya untuk `create-admin` |
| `TEST_DATABASE_URL` | Database untuk test; tiap package test memakai schema sendiri |

Untuk development, salin `.env.example` ke `deploy/.env`. Docker Compose membaca file itu dari folder `deploy`.

## Backup

- Harian: PostgreSQL dan isi penyimpanan file, disalin ke mesin lain. Skrip `deploy/backup.sh` menulis ke `BACKUP_DIR`; penyalinan ke mesin lain diatur pemilik server.
- Pemulihan dengan `deploy/restore.sh <folder>`. Tanpa `--yes` skrip hanya menampilkan apa yang akan ditimpa.
- Uji pemulihan secara berkala, minimal sekali sebelum uji coba.
