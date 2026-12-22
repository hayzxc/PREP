# Deploy produksi

Satu server Linux dengan Docker Engine dan plugin Compose. Layanan: `caddy`, `app`, `postgres`, `storage` (SeaweedFS), `clamav`. Hanya Caddy yang membuka port (80, 443 TCP, 443 UDP).

## Isolasi

Tiap jaringan internal hanya menghubungkan layanan yang memang perlu bicara, dan tidak punya akses keluar:

| Jaringan | Anggota |
| --- | --- |
| `edge` | caddy (port publik) |
| `web` | caddy, app |
| `db` | app, migrate, postgres, pgtools |
| `objects` | app, storage, rclone |
| `scan` | app, clamav |
| `clamav-updates` | clamav (unduh signature) |

Caddy tidak bisa mencapai postgres, storage, maupun clamav. ClamAV tidak bisa mencapai storage maupun postgres. Di dalam container storage, master, volume, dan filer SeaweedFS (tanpa autentikasi) hanya mendengar di `127.0.0.1`. Yang mendengar di jaringan `objects` hanya gateway S3 (8333, butuh access key) dan port gRPC-nya (18333, tidak punya opsi bind sendiri).

Semua layanan berjalan sebagai user non-root, tanpa capability Linux (`cap_drop: ALL`), dengan `no-new-privileges` dan root filesystem read-only. Caddy membuka port 80/443 lewat sysctl `net.ipv4.ip_unprivileged_port_start=0`. ClamAV dijalankan langsung sebagai user `clamav`; konfigurasinya dibentuk di `/tmp` saat start dari `MAX_UPLOAD_MB`.

Semua perintah di bawah dijalankan dari root repo. Supaya ringkas:

```sh
alias dc='docker compose --env-file deploy/.env.production -f deploy/docker-compose.yml'
```

## Menyiapkan

1. Salin contoh env lalu isi secret:

   ```sh
   cp deploy/.env.production.example deploy/.env.production
   chmod 600 deploy/.env.production
   ```

   - `APP_DOMAIN`: nama host aplikasi, misalnya `chat.kantor.example`. `APP_ORIGIN` dibentuk otomatis menjadi `https://APP_DOMAIN`.
   - `CADDY_TLS`: `internal` untuk CA lokal Caddy, atau email admin untuk Let's Encrypt (domain harus publik dan port 80/443 terbuka).
   - `POSTGRES_PASSWORD`, `S3_ACCESS_KEY`, `S3_SECRET_KEY`: buat dengan `openssl rand -hex 32`. Password PostgreSQL masuk ke `DATABASE_URL`, jadi pakai huruf dan angka saja.
   - `MAX_UPLOAD_MB`: batas upload. Batas ClamAV dan batas body Caddy ikut nilai ini.

2. Pastikan RAM cukup untuk ClamAV (beberapa GB).

3. Server membutuhkan `flock` (paket `util-linux`) untuk `backup.sh`.

## Menjalankan

```sh
dc up -d --build --wait
dc ps
```

Urutan start: `postgres` dan `storage` sehat, `migrate` menjalankan migrasi lalu berhenti, `app` start, lalu `caddy`. Peringatan `TRUST_PROXY=true while listening on a non-loopback address` di log app memang muncul: app mendengar di jaringan internal dan port-nya tidak dipublikasikan ke host, jadi hanya Caddy yang bisa mencapainya. Jangan menambah `ports:` ke layanan `app`.

Memperbarui aplikasi:

```sh
git pull
dc build
dc stop app
dc up -d --wait
```

Migrasi baru berjalan otomatis lewat layanan `migrate`. `app` harus dihentikan dulu: tanpa itu versi lama tetap melayani selama migrasi dan bisa menulis data yang tidak dikenali versi baru, misalnya cuti tanpa `approver_division_id` yang kemudian tidak ikut dialihkan. Aplikasi tidak bisa dipakai sampai `app` yang baru sehat.

Volume yang dibuat versi sebelumnya (ketika caddy, postgres, storage, dan clamav masih berjalan sebagai root) harus disesuaikan kepemilikannya sekali sebelum versi ini dijalankan, misalnya `caddy-data` dan `caddy-config` ke uid `10002`.

## Admin pertama

```sh
dc run --rm --no-deps app create-admin -name "Nama Admin" -email admin@kantor.example
```

Password diketik satu baris di stdin. Perintah ditolak kalau sudah ada admin aktif.

## Sertifikat dengan `CADDY_TLS=internal`

Browser dan aplikasi desktop hanya mempercayai server kalau root CA Caddy dipasang di PC pengguna. Ambil sertifikatnya:

```sh
docker cp "$(dc ps -q caddy)":/data/caddy/pki/authorities/local/root.crt ./caddy-root.crt
```

Pasang ke "Trusted Root Certification Authorities" di tiap PC kantor (misalnya lewat Group Policy).

### Mencadangkan root CA

Root CA beserta kunci privatnya ada di volume `caddy-data` (`/data/caddy/pki/authorities/local/`). Folder itu sengaja tidak ikut backup harian: siapa pun yang memegang `root.key` bisa menerbitkan sertifikat yang dipercaya semua PC kantor.

Cadangkan sekali setelah CA dibuat, dan simpan terpisah di tempat yang aksesnya dibatasi (misalnya brankas kata sandi atau media offline terenkripsi):

```sh
docker run --rm -v inventaris-kantor_caddy-data:/data:ro alpine:3.25.0 \
  tar -C /data/caddy/pki/authorities -cf - local | gpg --symmetric --output caddy-ca-local.tar.gpg
```

Memulihkan: buat volume `caddy-data`, ekstrak arsip itu ke `/data/caddy/pki/authorities/` dengan pemilik uid `10002`, lalu jalankan stack. Kalau CA hilang dan tidak ada cadangannya, Caddy membuat CA baru. Semua PC kantor menolak server sampai root CA baru dipasang di setiap PC, termasuk untuk aplikasi desktop.

## Backup

```sh
BACKUP_DIR=/var/backups/inventaris-kantor BACKUP_KEEP_DAYS=14 deploy/backup.sh
```

Hasilnya folder `inventaris-<waktu UTC>` berisi `database.dump` (format custom PostgreSQL), `files/` (isi bucket), dan `manifest.txt` (checksum dump, jumlah dan ukuran objek). Database di-dump lebih dulu, baru bucket disalin, sehingga semua file yang dirujuk database ikut tersalin. Folder dibuat dengan izin `700` karena berisi data pengguna.

- Hanya satu backup yang bisa berjalan (kunci `BACKUP_DIR/.backup.lock`). Backup kedua langsung berhenti dengan pesan.
- `pg_dump` dibatasi `BACKUP_DB_TIMEOUT` detik (default 3600) dan penyalinan bucket `BACKUP_FILES_TIMEOUT` detik (default 21600). rclone juga memakai batas koneksi dan retry pendek, sehingga storage yang mati atau macet membuat backup gagal, bukan menggantung.
- Backup ditulis ke `.inventaris-<waktu>.partial` dan baru diganti nama setelah lengkap. Kalau gagal, folder itu dihapus. Sisa `.partial` dari proses yang terputus dibersihkan pada backup berikutnya.
- Rotasi hanya menghapus folder bernama `inventaris-<tanggal>T<jam>Z`.

Contoh cron harian pukul 01.30:

```cron
30 1 * * * cd /srv/inventaris-kantor && BACKUP_DIR=/var/backups/inventaris-kantor BACKUP_KEEP_DAYS=14 deploy/backup.sh >>/var/log/inventaris-backup.log 2>&1
```

Salin `BACKUP_DIR` ke mesin lain (misalnya `rsync` atau `restic`). Simpan juga salinan `deploy/.env.production` di tempat aman yang terpisah; tanpa itu backup tetap bisa dipulihkan, tetapi secret harus dibuat ulang. Jalankan backup dan pemulihan sebagai user yang sama, karena file backup hanya bisa dibaca pemiliknya.

## Pemulihan

```sh
deploy/restore.sh /var/backups/inventaris-kantor/inventaris-20261214T013000Z
```

Skrip selalu memeriksa backup lebih dulu: checksum `database.dump`, jumlah dan ukuran objek di `files/` terhadap `manifest.txt`, lalu `pg_restore --list`. Backup yang rusak ditolak sebelum apa pun diubah. Tanpa `--yes`, skrip hanya mencetak hasil pemeriksaan dan isi database serta bucket yang akan ditimpa. Kalau layanan belum berjalan, skrip menyebutkannya tanpa menyalakan apa pun. Untuk benar-benar memulihkan:

```sh
deploy/restore.sh --yes /var/backups/inventaris-kantor/inventaris-20261214T013000Z
```

Urutan dengan `--yes`:

1. Dump dipulihkan ke database sementara selagi aplikasi masih berjalan. Kalau gagal, database sementara dihapus dan tidak ada yang berubah.
2. Objek dari backup disalin ke bucket tanpa menghapus apa pun.
3. `caddy` dan `app` dihentikan, lalu database sementara ditukar dengan database aktif dalam satu transaksi. Database lama disimpan sebagai `<nama>_pre_restore_<waktu>`; skrip mencetak perintah untuk menghapusnya setelah hasil pemulihan dipastikan benar.
4. Objek bucket yang tidak ada di backup dihapus.
5. Seluruh stack dinyalakan lagi, termasuk migrasi yang lebih baru dari backup. Kalau ada langkah yang gagal setelah aplikasi dihentikan, stack tetap dinyalakan lagi.

Akibat bagi pengguna:

- Semua sesi login dihapus, termasuk sesi yang ada di backup. Setiap orang harus login ulang, sehingga sesi yang sudah dicabut setelah waktu backup tidak hidup lagi.
- Semua perubahan setelah waktu backup hilang. Penonaktifan user, perubahan peran atau divisi, dan pencabutan akses file yang dilakukan setelah waktu backup harus diulang oleh admin. Periksa audit log di database `_pre_restore_` untuk melihat perubahan itu.

Pemulihan juga bisa dijalankan di server baru yang volumenya masih kosong: siapkan `deploy/.env.production`, lalu jalankan perintah di atas.

Uji pemulihan minimal sekali sebelum uji coba dan secara berkala sesudahnya.
