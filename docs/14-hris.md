# Fitur: HRIS dan profil

Terkait: [05-hak-akses.md](05-hak-akses.md), [04-api.md](04-api.md), [13-persetujuan.md](13-persetujuan.md)

## Tempat di aplikasi

| Menu | Isi | Untuk |
| --- | --- | --- |
| Beranda | Ringkasan sesuai peran | Semua |
| Cuti & Izin | Ajukan cuti atau izin, status pengajuan, absensi sendiri | Staff, kepala divisi, HR |
| HRIS | Data karyawan, absensi, cuti dan izin, penggajian | Admin dan HR; kepala divisi hanya data karyawan dan absensi divisinya |
| Profil | Foto profil, data kepegawaian sendiri, slip gaji | Semua |

Isi Beranda:

- Staff: pesan belum dibaca, cuti atau izin terakhir, tugas berjalan, tombol ajukan cuti dan izin.
- Kepala divisi: seperti staff, ditambah pengajuan yang menunggu keputusannya.
- HR: pesan belum dibaca, cuti atau izin terakhir, siapa yang tidak masuk hari ini, jumlah karyawan aktif.
- Admin: pengajuan yang menunggu keputusannya, siapa yang tidak masuk hari ini, jumlah karyawan aktif, semua tugas berjalan dan yang lewat tenggat.

## Cuti dan izin tidak masuk

- Jenis: `annual` (cuti), `sick` (izin sakit), `other` (izin keperluan lain).
- Isi: tanggal mulai, tanggal selesai, dan alasan. Durasi dihitung dalam hari kalender, maksimal 365 hari. Tanggal yang sudah lewat boleh, supaya izin sakit bisa diajukan setelahnya.
- Pengajuan memakai alur di [13-persetujuan.md](13-persetujuan.md) dengan `subject_type: leave_request`. Staff dan HR memilih penyetuju. Pengajuan kepala divisi diputuskan admin. Admin tidak mengajukan.
- Keputusan dan pembatalan dilakukan lewat endpoint persetujuan. Status cuti berubah di transaksi yang sama.
- Tanggal yang bertabrakan dengan pengajuan sendiri yang masih menunggu atau sudah disetujui ditolak.
- Belum ada jatah cuti tahunan dan lampiran surat dokter. Tabel `leave_balances` dari migrasi 3 belum dipakai.

## Absensi

- Absen masuk dan absen pulang masing-masing sekali per hari kerja.
- Hari kerja mengikuti zona waktu kantor (`OFFICE_TIMEZONE`), bukan UTC.
- Status selalu `present`. Jam kerja belum diatur, jadi keterlambatan belum dihitung.

## Data karyawan dan penggajian

- Data kepegawaian diubah oleh admin dan HR. Perubahan divisi atau jabatan dicatat sebagai mutasi, dan perpindahan divisi ikut memindahkan keanggotaan channel divisi.
- Kepala divisi melihat karyawan divisinya tanpa email, rekening, gaji, dan tunjangan.
- Satu periode penggajian per bulan. Draf dibuat dari gaji pokok dan tunjangan karyawan aktif, lalu bisa diubah per orang.
- Setelah difinalisasi, periode tidak bisa diubah dan slip gaji muncul di halaman Profil masing-masing.

## Foto profil

- Setiap user mengganti dan menghapus fotonya sendiri. Tidak ada yang bisa mengubah foto orang lain. Nama, email, dan divisi tetap diubah admin.
- Format JPG atau PNG. Browser memotong foto menjadi persegi dan mengecilkannya dulu; server menerima maksimal 2 MB dan 16 megapiksel.
- Server memindai foto dengan ClamAV, lalu menyimpannya ulang sebagai JPEG 256x256 sehingga metadata seperti lokasi GPS hilang.
- Foto terlihat oleh semua user yang login. Link penyimpanan tidak pernah diberikan ke klien.

## Kriteria terima

- [ ] HRIS-01: Hanya admin dan HR yang mengubah data karyawan; kepala melihat divisinya tanpa data gaji; mutasi dicatat.
- [ ] HRIS-02: Absen masuk dan pulang hanya sekali per hari, dan absensi orang lain hanya terlihat oleh yang berhak.
- [ ] HRIS-03: Cuti dan izin diputuskan lewat persetujuan, dan status cuti ikut berubah.
- [ ] HRIS-04: Periode penggajian yang final tidak bisa diubah, dan slip gaji hanya terlihat oleh pemiliknya.
- [ ] HRIS-05: Hari kerja mengikuti zona waktu kantor.
- [ ] HRIS-06: Cuti kepala divisi diputuskan admin.
- [ ] HRIS-07: Tanggal yang bertabrakan ditolak, juga saat dua pengajuan dikirim bersamaan.
- [ ] HRIS-08: Hanya admin dan HR yang melihat semua cuti dan ringkasan HRIS.
- [ ] PROF-01: User mengganti foto profilnya sendiri dan foto lama dihapus dari penyimpanan.
- [ ] PROF-02: User menghapus foto profilnya sendiri.
- [ ] PROF-03: Foto yang bukan gambar, terlalu besar, atau terdeteksi virus ditolak.
- [ ] PROF-04: Foto hanya bisa dibuka setelah login.
