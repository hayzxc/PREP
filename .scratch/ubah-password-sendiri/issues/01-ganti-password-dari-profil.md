# 01: Ganti password dari halaman Profil

**What to build:** Setiap pengguna mengganti passwordnya sendiri dari halaman Profil dengan memasukkan password saat ini dan password baru. Setelah berhasil, hanya password baru yang bisa dipakai login, dan pengguna tetap masuk. Lihat [spec](../spec.md).

**Blocked by:** None (can start immediately)

**Status:** done

- [x] Semua peran bisa mengganti passwordnya sendiri; password lama ditolak saat login dan password baru diterima.
- [x] Password saat ini yang salah ditolak dengan 400, password tidak berubah, dan pengguna tidak dikeluarkan.
- [x] Password baru yang kurang dari 8, lebih dari 128 karakter, atau sama dengan yang lama ditolak.
- [x] Permintaan tanpa sesi atau dengan `Origin` salah ditolak.
- [x] Lebih dari 5 kali gagal dalam 15 menit dijawab 429, dan login pengguna itu tetap bisa.
- [x] Dua penggantian bersamaan dengan password lama yang sama: hanya satu yang berhasil.
- [x] Audit log mencatat penggantian dan percobaan gagal tanpa isi password maupun hash.
- [x] Form memeriksa ulangan password sebelum mengirim, menampilkan pesan salah di tempat, dan mengosongkan isian setelah berhasil.
- [x] Dokumen diperbarui, termasuk kriteria PROF-05 dan PROF-06.
