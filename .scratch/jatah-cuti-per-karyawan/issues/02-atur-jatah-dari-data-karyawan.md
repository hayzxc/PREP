# 02: Admin dan HR mengatur jatah dari data karyawan

**What to build:** Admin dan HR melihat jatah cuti tiap karyawan di data karyawan dan mengubahnya dari dialog ubah data. Sisa cuti karyawan langsung mengikuti. HR boleh mengubah jatahnya sendiri. Kepala divisi tidak melihat jatah karyawan divisinya. Lihat [spec](../spec.md).

**Blocked by:** 01 (Pengajuan dan sisa cuti memakai jatah tersimpan)

**Status:** ready-for-agent

- [ ] Admin dan HR bisa mengubah jatah; kepala divisi dan staff ditolak.
- [ ] Kepala divisi tidak menerima jatah karyawan divisinya; karyawan menerima jatahnya sendiri.
- [ ] Nilai `null`, negatif, pecahan, atau di atas 365 ditolak dengan 400 dan tidak menyimpan apa pun.
- [ ] Field yang tidak dikirim tidak berubah, termasuk jatah saat field lain diubah.
- [ ] Audit log memuat nama field tanpa nilainya; nilai yang sama tidak dicatat.
- [ ] Perubahan jatah yang bersamaan dengan pengajuan tidak meloloskan cuti yang melebihi jatah baru.
- [ ] Tabel data karyawan menampilkan jatah untuk admin dan HR, kecuali baris akun admin.
- [ ] Dialog mengirim hanya field yang berubah, dan sisa cuti dimuat ulang setelah menyimpan.
- [ ] Dokumen produk, database, API, hak akses, dan HRIS diperbarui, termasuk kriteria HRIS-13 dan HRIS-14.
