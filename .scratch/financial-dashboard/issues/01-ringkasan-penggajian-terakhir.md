# 01: Ringkasan penggajian periode terakhir di Beranda

**What to build:** Admin dan HR membuka Beranda dan melihat bagian "Biaya penggajian" untuk periode terakhir: total kotor, potongan, total bersih, dan jumlah karyawan, beserta bulan, status, dan perubahan total kotor terhadap periode sebelumnya. Kepala divisi dan staff tidak melihatnya.

**Blocked by:** None (can start immediately)

**Status:** ready-for-agent

- [ ] HRIS-12: Hanya admin dan HR yang melihat bagian ini, dan Beranda peran lain tidak memanggil endpoint penggajian.
- [ ] HRIS-13: Ringkasan memakai periode dengan bulan terbaru, menampilkan status draf atau final, dan menyebut bulan pembandingnya.
- [ ] Tanpa periode pembanding, perubahan tidak ditampilkan.
- [ ] Tanpa periode sama sekali, tampil pesan bahwa belum ada periode.
- [ ] Saat gagal dimuat, tampil pesan dan tombol coba lagi, bukan angka nol.
- [ ] Ada tombol untuk membuka HRIS.
- [ ] Dokumen HRIS diperbarui.
