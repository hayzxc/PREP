# Aplikasi desktop

Jendela Tauri v2 yang memuat aplikasi web dari server. Tidak ada salinan web di dalam aplikasi, jadi cookie sesi dan pemeriksaan `Origin` sama dengan versi browser.

## Alamat server

Alamat diambil saat build dari environment variable `INVENTARIS_SERVER_URL`. Build release (`tauri build`, `cargo build --release`) gagal kalau variabel itu tidak di-set. Build debug dan `cargo test` memakai `INVENTARIS_DEV_SERVER_URL` dari `src-tauri/.cargo/config.toml` (`https://localhost`) kalau `INVENTARIS_SERVER_URL` kosong. Nilainya harus berupa origin saja (`https://host[:port]`) dan sama dengan `APP_ORIGIN` server. `http` hanya diterima untuk `localhost` atau `127.0.0.1`. Nilai yang tidak valid menggagalkan build.

## Keamanan

- Halaman server hanya mendapat dua perintah Tauri: `notification:allow-notify` dan `notification:allow-request-permission`. Capability-nya dibuat saat start untuk origin server saja (`local: false`), tanpa izin `core`.
- Navigasi ke origin lain diblokir, dan `window.open` ditolak.
- Plugin notifikasi menimpa `window.Notification`, sehingga `new Notification(...)` di web tampil sebagai notifikasi Windows tanpa perubahan kode web.

## Build installer Windows

Butuh Rust (toolchain MSVC), Visual Studio Build Tools (C++), Node.js, dan WebView2 (sudah ada di Windows 11).

```sh
cd desktop
npm ci
INVENTARIS_SERVER_URL=https://chat.kantor.example npx tauri build
```

Hasilnya:

- `src-tauri/target/release/bundle/nsis/Kantor_<versi>_x64-setup.exe`
- `src-tauri/target/release/bundle/msi/Kantor_<versi>_x64_id-ID.msi`

Kalau RAM terbatas, batasi kompilasi paralel dengan `CARGO_BUILD_JOBS=2`.

Server yang memakai `CADDY_TLS=internal` harus root CA Caddy-nya dipercaya di tiap PC (lihat `deploy/README.md`). Kalau tidak, WebView2 menolak sertifikatnya dan jendela tidak bisa memuat aplikasi.

## Pemeriksaan

```sh
scripts/check.sh desktop
```
