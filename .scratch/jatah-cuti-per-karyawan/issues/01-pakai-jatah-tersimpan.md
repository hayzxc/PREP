# 01: Pengajuan dan sisa cuti memakai jatah tersimpan

**What to build:** Jatah cuti dibaca dari data masing-masing karyawan, bukan angka tetap. Pengajuan cuti, sisa cuti di Beranda, dan sisa cuti di halaman Cuti & Izin mengikuti jatah orang itu. Karyawan yang belum diatur, termasuk yang belum punya profil, tetap mendapat 12 hari. Lihat [spec](../spec.md).

**Blocked by:** None (can start immediately)

**Status:** done

- [x] Karyawan berjatah lebih dari 12 bisa mengajukan sampai jatahnya, dan kelebihannya ditolak dengan menyebut sisa.
- [x] Karyawan berjatah kurang dari 12, termasuk 0, ditolak saat melebihi jatahnya.
- [x] Sisa cuti menampilkan jatah orang itu, dan 0 (bukan negatif) jika pemakaian melebihi jatah. Cuti yang sudah ada tetap berlaku.
- [x] Cuti lintas tahun memakai jatah orang itu di kedua tahun.
- [x] Izin sakit dan izin keperluan lain tetap tidak mengurangi jatah.
- [x] Database menolak jatah di luar 0 sampai 365.
- [x] Test HRIS-09 yang ada lolos tanpa diubah.
