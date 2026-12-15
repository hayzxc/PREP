# Deploy produksi

Satu server Linux dengan Docker Engine dan plugin Compose. Layanan: `caddy`, `app`, `postgres`, `storage` (SeaweedFS), `clamav`. Hanya Caddy yang membuka port (80, 443 TCP, 443 UDP). Layanan lain berada di jaringan `backend` yang tidak punya akses keluar; ClamAV mendapat jaringan tambahan untuk mengunduh signature.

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

## Menjalankan

```sh
dc up -d --build --wait
dc ps
```

Urutan start: `postgres` dan `storage` sehat, `migrate` menjalankan migrasi lalu berhenti, `app` start, lalu `caddy`. Peringatan `TRUST_PROXY=true while listening on a non-loopback address` di log app memang muncul: app mendengar di jaringan `backend` dan port-nya tidak dipublikasikan ke host, jadi hanya Caddy yang bisa mencapainya. Jangan menambah `ports:` ke layanan `app`.

Memperbarui aplikasi: `git pull`, lalu `dc up -d --build --wait`. Migrasi baru berjalan otomatis lewat layanan `migrate`.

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

Pasang ke "Trusted Root Certification Authorities" di tiap PC kantor (misalnya lewat Group Policy). Root CA ada di volume `caddy-data`; kalau volume itu hilang, CA baru dibuat dan semua PC harus memasang ulang.

## Backup

```sh
BACKUP_DIR=/var/backups/inventaris-kantor BACKUP_KEEP_DAYS=14 deploy/backup.sh
```

Hasilnya folder `inventaris-<waktu UTC>` berisi `database.dump` (format custom PostgreSQL), `files/` (isi bucket), dan `manifest.txt`. Database di-dump lebih dulu, baru bucket disalin, sehingga semua file yang dirujuk database ikut tersalin. Folder dibuat dengan izin `700` karena berisi data pengguna.

Contoh cron harian pukul 01.30:

```cron
30 1 * * * cd /srv/inventaris-kantor && BACKUP_DIR=/var/backups/inventaris-kantor BACKUP_KEEP_DAYS=14 deploy/backup.sh >>/var/log/inventaris-backup.log 2>&1
```

Salin `BACKUP_DIR` ke mesin lain (misalnya `rsync` atau `restic`). Simpan juga salinan `deploy/.env.production` di tempat aman yang terpisah; tanpa itu backup tetap bisa dipulihkan, tetapi secret harus dibuat ulang.

## Pemulihan

```sh
deploy/restore.sh /var/backups/inventaris-kantor/inventaris-20261214T013000Z
```

Tanpa `--yes`, skrip hanya mencetak isi backup dan isi database serta bucket yang akan ditimpa. Untuk benar-benar memulihkan:

```sh
deploy/restore.sh --yes /var/backups/inventaris-kantor/inventaris-20261214T013000Z
```

Skrip menghentikan `caddy` dan `app`, menghapus dan membuat ulang database dari dump, menyamakan bucket dengan `files/` (objek yang tidak ada di backup dihapus), lalu menyalakan seluruh stack. Migrasi yang lebih baru dari backup dijalankan otomatis. Sesi login di backup ikut pulih.

Pemulihan juga bisa dijalankan di server baru yang volumenya masih kosong: siapkan `deploy/.env.production`, lalu jalankan perintah di atas.

Uji pemulihan minimal sekali sebelum uji coba dan secara berkala sesudahnya.
