# Keputusan

## Keputusan utama

| Keputusan | Alasan |
| --- | --- |
| Modular monolith | Skala dan tim kecil |
| React, bukan Flutter | Web dulu, mobile belum prioritas |
| Tauri, bukan Electron | Lebih ringan, kode web dipakai ulang |
| Kirim pesan lewat REST | Error dan idempotensi lebih mudah ditangani |
| Upload lewat backend, bukan presigned URL | Izin, batas, dan pemindaian di satu tempat |
| Tanpa MinIO edisi komunitas | Repositorinya sudah diarsipkan (April 2026) |

## Usulan yang perlu dikonfirmasi pemilik produk

Nilai dan aturan berikut adalah usulan awal. Pakai apa adanya sampai diubah.

- [ ] Batas file 100 MB
- [ ] Sesi 7 hari, batas login 5 kali gagal per 15 menit
- [ ] Panjang pesan 4000 karakter
- [ ] Kepala boleh membuat channel antar divisi
- [ ] Satu tugas tidak bisa ditugaskan lintas divisi
- [ ] Tidak ada fitur edit atau hapus pesan di MVP
- [ ] Berapa lama pesan dan file disimpan (belum ditentukan; awalnya tidak dihapus)
