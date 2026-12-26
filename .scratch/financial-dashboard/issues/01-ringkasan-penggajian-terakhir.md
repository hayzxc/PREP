# 01: Ringkasan penggajian periode terakhir di Beranda

**What to build:** Admin dan HR membuka Beranda dan melihat bagian "Biaya penggajian" untuk periode terakhir: total kotor, potongan, total bersih, dan jumlah karyawan, beserta bulan, status, dan perubahan total kotor terhadap periode sebelumnya. Kepala divisi dan staff tidak melihatnya.

**Blocked by:** None (can start immediately)

**Status:** done

- [x] HRIS-12: Hanya admin dan HR yang melihat bagian ini, dan Beranda peran lain tidak memanggil endpoint penggajian.
- [x] HRIS-13: Ringkasan memakai periode dengan bulan terbaru, menampilkan status draf atau final, dan menyebut bulan pembandingnya.
- [x] Tanpa periode pembanding, perubahan tidak ditampilkan.
- [x] Tanpa periode sama sekali, tampil pesan bahwa belum ada periode.
- [x] Saat gagal dimuat, tampil pesan dan tombol coba lagi, bukan angka nol.
- [x] Ada tombol untuk membuka HRIS.
- [x] Dokumen HRIS diperbarui.
