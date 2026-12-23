# Keamanan dan deployment

## Keamanan

- Password di-hash dengan Argon2id. Panjang 8 sampai 128 karakter.
- Login dibatasi: awal 5 kali gagal per 15 menit per akun dan per IP. Penghitung disimpan di memori, jadi hanya berlaku untuk satu instance.
- Ganti password meminta password saat ini dan dibatasi 5 kali gagal per 15 menit per user. Penghitungnya terpisah dari login, juga di memori. Semua sesi lain milik user itu dicabut dan WebSocket-nya diputus. Login dengan password lama yang sedang diproses ikut ditolak.
- Token sesi acak; database hanya menyimpan hash-nya.
- HTTPS wajib.
- WebSocket dan request yang mengubah data memeriksa `Origin` (perlindungan CSRF).
- Audit log untuk: login gagal, ganti password (berhasil dan gagal, tanpa isi password), perubahan akun dan peran, perubahan anggota channel, pencabutan file, perubahan data karyawan, cuti dan izin, dan penggajian. Perubahan item penggajian mencatat gaji bersih yang baru; audit log hanya bisa dibaca admin.

## Akun admin pertama

Dibuat lewat perintah `server create-admin -name <nama> -email <email>`. Password dibaca dari `ADMIN_PASSWORD` atau satu baris dari stdin. Perintah ditolak jika sudah ada admin aktif. Tidak ada endpoint pendaftaran publik dan tidak ada password bawaan.

## Deployment

Docker Compose di satu server: `caddy`, `app`, `postgres`, `storage` (SeaweedFS), `clamav`, ditambah `migrate` yang berjalan sekali sebelum `app`. Langkah lengkap ada di `deploy/README.md`.

- `APP_DOMAIN` menentukan nama host; `APP_ORIGIN` dibentuk menjadi `https://APP_DOMAIN`. `CADDY_TLS` berisi `internal` (CA lokal Caddy, root CA harus dipasang di tiap PC) atau email untuk Let's Encrypt.
- Peringatan `TRUST_PROXY` di log app memang muncul di compose produksi, karena app mendengar di jaringan internal Docker yang port-nya tidak dipublikasikan.
- Hanya Caddy yang membuka port ke jaringan.
- Jaringan dipisah per kebutuhan: Caddy hanya mencapai app; hanya app yang mencapai PostgreSQL, penyimpanan, dan ClamAV; ClamAV tidak bisa mencapai database maupun penyimpanan. Filer dan master SeaweedFS hanya mendengar di loopback, sehingga dari luar container hanya S3 (dengan kunci) yang terbuka.
- Semua layanan berjalan sebagai user non-root, tanpa Linux capability, dengan `no-new-privileges` dan root filesystem read-only.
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
| `OFFICE_TIMEZONE` | Zona waktu kantor untuk absensi dan cuti, nama IANA. Default `Asia/Jakarta` |
| `ADMIN_PASSWORD` | Opsional, hanya untuk `create-admin` |
| `TEST_DATABASE_URL` | Database untuk test; tiap package test memakai schema sendiri |

Untuk development, salin `.env.example` ke `deploy/.env`. Docker Compose membaca file itu dari folder `deploy`.

## Backup

- Harian: PostgreSQL dan isi penyimpanan file, disalin ke mesin lain. Skrip `deploy/backup.sh` menulis ke `BACKUP_DIR`; penyalinan ke mesin lain diatur pemilik server.
- Backup memakai kunci supaya tidak ada dua backup bersamaan, dan setiap langkah punya batas waktu. Backup yang gagal tidak meninggalkan folder yang terlihat seperti backup jadi.
- Pemulihan dengan `deploy/restore.sh <folder>`. Tanpa `--yes` skrip hanya menampilkan apa yang akan ditimpa dan tidak mengubah apa pun.
- Sebelum menyentuh data aktif, pemulihan memeriksa checksum dan jumlah objek terhadap manifest, lalu memulihkan ke database sementara. Database aktif baru ditukar setelah itu berhasil; database lama disimpan sebagai `<db>_pre_restore_<waktu>` dan dihapus manual oleh operator.
- Setelah pemulihan semua sesi dihapus, jadi semua orang login ulang. Penonaktifan user dan perubahan peran yang terjadi setelah waktu backup harus diulang admin.
- Root CA Caddy (`CADDY_TLS=internal`) tidak masuk backup harian dan dicadangkan terpisah secara terenkripsi. Kalau hilang, semua PC harus memasang root CA baru.
- Uji pemulihan secara berkala, minimal sekali sebelum uji coba.
