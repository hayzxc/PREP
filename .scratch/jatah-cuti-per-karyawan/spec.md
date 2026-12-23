# Jatah cuti per karyawan

**Status:** ready-for-agent

## Problem Statement

Semua orang mendapat jatah cuti yang sama: 12 hari kalender per tahun. Angka itu tertanam di kode. Kantor tidak bisa memberi jatah lebih kepada karyawan senior, jatah lebih sedikit kepada karyawan yang baru bergabung, atau nol kepada yang belum berhak. Karyawan dengan jatah berbeda ditolak sistem padahal haknya masih ada, atau diterima padahal haknya sudah habis.

## Solution

Admin dan HR mengatur jatah cuti tiap karyawan dari data karyawan di HRIS. Karyawan yang tidak diatur tetap mendapat 12 hari. Pengajuan cuti, sisa cuti di Beranda, dan sisa cuti di halaman Cuti & Izin langsung mengikuti jatah orang itu.

## User Stories

1. Sebagai HR, saya ingin mengatur jatah cuti seorang karyawan, supaya haknya sesuai kesepakatan kerja.
2. Sebagai admin, saya ingin mengatur jatah cuti seorang karyawan, supaya saya bisa melakukannya tanpa menunggu HR.
3. Sebagai HR, saya ingin mengatur jatah kepala divisi dan sesama HR, supaya semua yang mengajukan cuti punya jatah yang benar.
4. Sebagai HR, saya ingin melihat jatah tiap karyawan di daftar data karyawan, supaya tahu siapa yang jatahnya berbeda.
5. Sebagai HR, saya ingin karyawan baru otomatis mendapat 12 hari, supaya tidak perlu mengisi satu per satu.
6. Sebagai HR, saya ingin jatah semua karyawan yang sudah ada tetap 12 hari setelah pembaruan, supaya tidak ada hak yang berubah tanpa sengaja.
7. Sebagai HR, saya ingin mengisi jatah 0, supaya karyawan yang belum berhak tidak bisa mengajukan cuti.
8. Sebagai HR, saya ingin nilai negatif, pecahan, kosong, atau lebih dari 365 ditolak dengan pesan yang jelas, supaya salah ketik tidak tersimpan.
9. Sebagai HR, saya ingin mengubah jatah tanpa mengubah field lain, supaya perubahan rekan saya di field lain tidak tertimpa.
10. Sebagai HR, saya ingin menurunkan jatah di bawah jumlah yang sudah terpakai, supaya koreksi tetap bisa dilakukan tanpa membatalkan cuti yang sudah ada.
11. Sebagai staff, saya ingin melihat sisa cuti dari jatah saya sendiri di Beranda, supaya bisa merencanakan cuti.
12. Sebagai staff, saya ingin melihat sisa cuti dari jatah saya di halaman Cuti & Izin dan saat mengisi pengajuan, supaya tahu berapa hari yang bisa diajukan.
13. Sebagai karyawan dengan jatah lebih dari 12 hari, saya ingin pengajuan sampai jatah saya diterima, supaya hak saya bisa dipakai.
14. Sebagai karyawan dengan jatah kurang dari 12 hari, saya ingin pengajuan yang melebihi jatah saya ditolak dengan menyebut sisa saya, supaya paham alasannya.
15. Sebagai karyawan yang jatahnya diturunkan di bawah pemakaian, saya ingin sisa cuti tampil 0, bukan angka negatif.
16. Sebagai karyawan yang jatahnya diturunkan, saya ingin cuti yang sudah menunggu atau disetujui tetap berlaku.
17. Sebagai staff, saya ingin izin sakit dan izin keperluan lain tetap tidak mengurangi jatah.
18. Sebagai kepala divisi, saya ingin jatah saya sendiri dihitung dengan cara yang sama saat mengajukan cuti ke admin.
19. Sebagai karyawan, saya ingin cuti yang melewati pergantian tahun tetap dihitung ke tahunnya masing-masing, dengan jatah saya di kedua tahun.
20. Sebagai staff, saya tidak ingin rekan kerja bisa melihat atau mengubah jatah saya.
21. Sebagai kepala divisi, saya tidak bisa mengubah jatah karyawan divisi saya, karena itu wewenang admin dan HR.
22. Sebagai admin, saya ingin perubahan jatah tercatat di audit log, supaya bisa ditelusuri siapa yang mengubah.
23. Sebagai admin, saya ingin jatah yang diubah tepat saat karyawan mengajukan cuti tetap konsisten, supaya tidak ada pengajuan yang lolos melebihi jatah baru.

## Implementation Decisions

- **Satu angka per karyawan, berlaku setiap tahun.** Jatah tidak disimpan per tahun. Perubahan langsung berlaku untuk perhitungan tahun mana pun, termasuk pengajuan mundur ke tahun lalu.
- **Disimpan di profil karyawan**, sebagai bilangan bulat tidak kosong, bawaan 12, dibatasi 0 sampai 365 di database dan di service. Perlu migrasi baru; migrasi lama tidak diubah. Karyawan tanpa baris profil dianggap berjatah 12.
- **Tabel `leave_balances` tetap tidak dipakai.** Jumlah terpakai tetap dihitung dari pengajuan cuti, supaya tidak ada dua sumber kebenaran.
- **Kontrak API:** objek karyawan mendapat field `annual_leave_days`, dan `PATCH /hris/employees/{id}` menerima field yang sama. Tidak dikirim berarti tidak berubah. `null`, nilai negatif, pecahan, atau di atas 365 dijawab 400. Tidak ada endpoint baru.
- **`GET /hris/leaves/balance` tidak berubah bentuk;** `total_days` berisi jatah orang itu, dan `remaining_days` minimal 0.
- **Izin:** hanya admin dan HR yang mengubah, sama seperti data karyawan lain. Karyawan melihat jatahnya sendiri. Kepala divisi tidak menerima field ini untuk karyawan divisinya, mengikuti aturan "default: tolak".
- **Akun admin** tidak mengajukan cuti, jadi jatahnya tidak ditampilkan di daftar maupun dialog ubah data.
- **Konkurensi:** pengajuan cuti membaca jatah setelah mengunci baris user pengaju, dengan statement terpisah. Perubahan data karyawan mengunci baris yang sama, sehingga keduanya berurutan. Urutan kunci yang ada tidak berubah.
- **Audit:** `annual_leave_days` masuk ke daftar nama field yang berubah, tanpa nilainya, mengikuti aturan audit data karyawan. Mengirim nilai yang sama tidak dicatat.
- **UI:** kolom jatah di tabel data karyawan dan input angka di dialog ubah data. Dialog tetap mengirim hanya field yang berubah. Setelah menyimpan, data sisa cuti ikut dimuat ulang karena HR bisa mengubah jatahnya sendiri.
- **Dokumen ikut diperbarui:** produk (pindah dari "Nanti" ke MVP), database, API, hak akses, dan HRIS. HRIS-09 diubah dari "12 hari" menjadi "jatah karyawan, bawaan 12 hari". Kriteria baru:
  - HRIS-13: Admin dan HR mengatur jatah cuti tiap karyawan; peran lain ditolak dan kepala divisi tidak melihatnya.
  - HRIS-14: Pengajuan dan sisa cuti memakai jatah masing-masing karyawan, juga saat jatah diubah bersamaan dengan pengajuan.

## Testing Decisions

- Test memeriksa perilaku yang terlihat dari luar (status, isi respons, data yang tampil), bukan fungsi internal.
- **Titik uji, sudah disetujui pemilik produk:**
  1. HTTP API modul HRIS dengan PostgreSQL sungguhan. Contoh yang ada: test HRIS-01 (izin data karyawan), HRIS-09 (jatah cuti), dan test pengajuan bersamaan.
  2. Tampilan React dengan transport API tiruan. Contoh yang ada: test dialog data karyawan dan halaman Cuti & Izin.
- Nama test mengikuti kode kriteria terima. Test HRIS-09 yang ada harus tetap lolos tanpa diubah, sebagai bukti bahwa bawaan 12 hari terjaga.
- Kasus API: jatah di atas dan di bawah 12, jatah 0, jatah diturunkan di bawah pemakaian, cuti lintas tahun, izin sakit tetap tidak mengurangi, nilai tidak valid, kepala dan staff ditolak, field tidak dikirim ke kepala divisi, audit hanya berisi nama field, dan perubahan jatah yang bersamaan dengan pengajuan.
- Kasus tampilan: kolom jatah, menyimpan hanya field jatah, dan jatah tidak tampil untuk kepala divisi maupun akun admin.

## Out of Scope

- Jatah berbeda per tahun, prorata otomatis menurut tanggal bergabung, atau kenaikan otomatis menurut masa kerja.
- Sisa cuti yang dibawa ke tahun berikutnya.
- Jatah untuk izin sakit dan izin keperluan lain.
- Mengubah jatah banyak karyawan sekaligus.
- Rekap terpakai dan sisa cuti semua karyawan untuk HR.
- Menghitung cuti dalam hari kerja; tetap hari kalender.
- Notifikasi ke karyawan saat jatahnya berubah.

## Further Notes

- HR bisa mengubah jatahnya sendiri, sama seperti HR sekarang bisa mengubah data kepegawaiannya sendiri termasuk gaji. Perubahannya tercatat di audit log.
- Karena jatah tidak disimpan per tahun, menaikkan jatah di pertengahan tahun langsung berlaku penuh untuk tahun itu.
