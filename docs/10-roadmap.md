# Roadmap

Perkiraan sekitar 12 minggu untuk 1 sampai 2 developer. Kerjakan berurutan. Satu fase selesai jika semua butirnya lolos.

## Fase 1: fondasi (minggu 1-2)

- [x] Struktur proyek, konfigurasi, Docker Compose untuk development
- [x] Migrasi pertama dari [03-database.md](03-database.md)
- [x] `create-admin`, login, logout, sesi
- [x] Kelola divisi dan user (API dan UI)

Selesai jika: admin bisa membuat akun dan divisi.

## Fase 2: chat (minggu 3-5)

- [x] Percakapan dan pesan (REST)
- [x] Hub WebSocket dan sambung ulang
- [x] UI chat: daftar, riwayat, kirim, balas, mention

Selesai jika: CHAT-01 sampai CHAT-05 di [06-chat.md](06-chat.md) lolos.

## Fase 3: file (minggu 6-7)

- [x] Interface `Storage` dan implementasi S3
- [x] Upload, pemindaian, unduh, cabut akses
- [x] UI pilih penerima dan status unduh

Selesai jika: FILE-01, 02, 03, 04, 05, 06 di [07-file.md](07-file.md) lolos.

## Fase 4: tugas dan notifikasi (minggu 8-9)

- [x] Tugas, status, komentar, riwayat, lampiran
- [x] Notifikasi di aplikasi dan browser
- [x] UI kepala (daftar divisi) dan UI staff (tugas saya)

Selesai jika: TASK-01 sampai TASK-05 di [08-tugas.md](08-tugas.md) lolos.

## Fase 5: desktop (minggu 10)

- [x] Bungkus dengan Tauri, installer Windows
- [ ] Pastikan notifikasi berfungsi di aplikasi desktop

Selesai jika: installer terpasang di PC kantor.

## Fase 6: uji coba (minggu 11-12)

- [x] Gladi deploy produksi, backup, dan pemulihan di komputer lokal (22 Desember 2026), termasuk ke server kosong
- [ ] Deploy produksi, backup, uji pemulihan di server kantor
- [x] Audit log bisa dilihat admin
- [ ] Uji coba satu atau dua divisi

Selesai jika: bug utama beres dan pemulihan backup berhasil.
