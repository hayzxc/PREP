# Fitur: HRIS dan profil

Terkait: [05-hak-akses.md](05-hak-akses.md), [04-api.md](04-api.md), [13-persetujuan.md](13-persetujuan.md)

## Tempat di aplikasi

| Menu | Isi | Untuk |
| --- | --- | --- |
| Beranda | Ringkasan sesuai peran | Semua |
| Cuti & Izin | Ajukan cuti atau izin, status pengajuan, absensi sendiri | Staff, kepala divisi, HR |
| HRIS | Data karyawan, absensi, cuti dan izin, penggajian | Admin dan HR; kepala divisi hanya data karyawan dan absensi divisinya |
| Profil (di menu akun) | Foto profil, password, data kepegawaian sendiri, slip gaji | Semua |

Isi Beranda:

- Staff: pesan belum dibaca, cuti atau izin terakhir, sisa cuti, tugas berjalan, tombol ajukan cuti dan izin.
- Kepala divisi: seperti staff, ditambah pengajuan yang menunggu keputusannya.
- HR: pesan belum dibaca, cuti atau izin terakhir, sisa cuti, siapa yang tidak masuk hari ini, jumlah karyawan aktif.
- Admin: pengajuan yang menunggu keputusannya, siapa yang tidak masuk hari ini, jumlah karyawan aktif, semua tugas berjalan dan yang lewat tenggat.

## Cuti dan izin tidak masuk

- Jenis: `annual` (cuti), `sick` (izin sakit), `other` (izin keperluan lain).
- Isi: tanggal mulai, tanggal selesai, dan alasan. Durasi dihitung dalam hari kalender, maksimal 365 hari. Tanggal yang sudah lewat boleh, supaya izin sakit bisa diajukan setelahnya. Batasnya 1 tahun ke belakang dan 1 tahun ke depan.
- Pengajuan memakai alur di [13-persetujuan.md](13-persetujuan.md) dengan `subject_type: leave_request`. Staff dan HR memilih kepala divisinya sendiri atau admin yang aktif. Pengajuan kepala divisi diputuskan admin. Admin tidak mengajukan.
- Kepala divisi yang pindah divisi, diturunkan, atau dinonaktifkan tidak bisa lagi memutuskan cuti dan izin divisi lamanya. Pengajuan yang masih menunggu dialihkan ke kepala divisi itu atau admin, baik perubahannya lewat `PATCH /users/{id}` maupun `PATCH /hris/employees/{id}`.
- Keputusan dan pembatalan dilakukan lewat endpoint persetujuan. Status cuti berubah di transaksi yang sama.
- Tanggal yang bertabrakan dengan pengajuan sendiri yang masih menunggu atau sudah disetujui ditolak.
- Jatah cuti dihitung dalam hari kalender per tahun (1 Januari sampai 31 Desember). Bawaannya 12 hari, dan admin atau HR bisa mengubahnya per karyawan (0 sampai 365) dari data karyawan. Satu angka berlaku untuk semua tahun. Hanya `annual` yang mengurangi jatah; izin sakit dan izin keperluan lain tidak.
- Pengajuan yang menunggu dan disetujui mengurangi jatah; yang ditolak atau dibatalkan mengembalikannya. Cuti yang melewati pergantian tahun dihitung ke tahunnya masing-masing. Pengajuan yang melebihi sisa ditolak.
- Jatah boleh diturunkan di bawah pemakaian. Cuti yang sudah menunggu atau disetujui tetap berlaku, dan sisa cuti tampil 0.
- Akun admin tidak mengajukan cuti, jadi jatahnya tidak ditampilkan.
- Sisa jatah tidak dibawa ke tahun berikutnya. Pemakaian dihitung dari `leave_requests`, sehingga tabel `leave_balances` dari migrasi 3 tidak dipakai.
- Belum ada lampiran surat dokter.

## Absensi

- Absen masuk dan absen pulang masing-masing sekali per hari kerja.
- Hari kerja mengikuti zona waktu kantor (`OFFICE_TIMEZONE`), bukan UTC.
- Status selalu `present`. Jam kerja belum diatur, jadi keterlambatan belum dihitung.

## Data karyawan dan penggajian

- Data kepegawaian diubah oleh admin dan HR. Perubahan divisi atau jabatan dicatat sebagai mutasi, dan perpindahan divisi ikut memindahkan keanggotaan channel divisi. Perpindahan divisi lewat `PATCH /users/{id}` juga dicatat sebagai mutasi, berlaku pada tanggal hari itu menurut zona waktu kantor.
- Kepala divisi melihat karyawan divisinya tanpa email, rekening, gaji, tunjangan, dan jatah cuti.
- Data karyawan bisa dicari berdasarkan nama atau NIK. Pencarian berjalan di klien atas data yang sudah dikirim server.
- Satu periode penggajian per bulan. Draf dibuat dari gaji pokok dan tunjangan karyawan aktif, lalu bisa diubah per orang.
- Gaji pokok, tunjangan, lembur, dan potongan masing-masing maksimal Rp1.000.000.000.000, baik di data karyawan maupun di item penggajian.
- Setelah difinalisasi, periode tidak bisa diubah dan slip gaji muncul di halaman Profil masing-masing.
- Finalisasi menyalin nama, kode karyawan, jabatan, divisi, dan rekening. Slip gaji dan daftar item periode final memakai salinan itu, sedangkan draf memakai data terkini. Data yang kosong saat finalisasi tetap kosong. Periode yang sudah final sebelum migrasi 6 memakai data saat migrasi dijalankan.
- Audit perubahan data karyawan mencatat nama field yang berubah tanpa nilainya. Permintaan yang tidak mengubah apa pun tidak dicatat.

## Foto profil

- Setiap user mengganti dan menghapus fotonya sendiri. Tidak ada yang bisa mengubah foto orang lain. Nama, email, dan divisi tetap diubah admin.
- Format JPG atau PNG. Browser memotong foto menjadi persegi dan mengecilkannya dulu; server menerima maksimal 2 MB dan 16 megapiksel.
- Server memindai foto dengan ClamAV, lalu menyimpannya ulang sebagai JPEG 256x256 sehingga metadata seperti lokasi GPS hilang.
- Foto terlihat oleh semua user yang login. Link penyimpanan tidak pernah diberikan ke klien.

## Password

- Setiap user mengganti passwordnya sendiri di halaman Profil dengan memasukkan password saat ini. Tidak ada yang bisa mengganti password orang lain.
- Password baru 8 sampai 128 karakter dan harus berbeda dari password saat ini.
- Setelah berhasil, user tetap masuk di perangkat yang dipakai dan semua perangkat lainnya dikeluarkan.
- Percobaan gagal dibatasi. Lihat [09-keamanan-deployment.md](09-keamanan-deployment.md).

## Kriteria terima

- [ ] HRIS-01: Hanya admin dan HR yang mengubah data karyawan; kepala melihat divisinya tanpa data gaji; mutasi dicatat.
- [ ] HRIS-02: Absen masuk dan pulang hanya sekali per hari, dan absensi orang lain hanya terlihat oleh yang berhak.
- [ ] HRIS-03: Cuti dan izin diputuskan lewat persetujuan, dan status cuti ikut berubah.
- [ ] HRIS-04: Periode penggajian yang final tidak bisa diubah, dan slip gaji hanya terlihat oleh pemiliknya.
- [ ] HRIS-05: Hari kerja mengikuti zona waktu kantor.
- [ ] HRIS-06: Cuti kepala divisi diputuskan admin.
- [ ] HRIS-07: Tanggal yang bertabrakan ditolak, juga saat dua pengajuan dikirim bersamaan.
- [ ] HRIS-08: Hanya admin dan HR yang melihat semua cuti dan ringkasan HRIS.
- [ ] HRIS-09: Cuti tahunan dibatasi jatah karyawan per tahun, bawaan 12 hari, dan jatah kembali saat pengajuan ditolak atau dibatalkan.
- [ ] HRIS-10: Penyetuju cuti dan izin hanya kepala divisi pengaju atau admin.
- [ ] HRIS-11: Peran, divisi, dan status akun diperiksa ulang saat pengajuan disimpan.
- [ ] HRIS-12: Cuti dan izin yang masih menunggu dialihkan ke kepala divisi pengaju atau admin saat penyetujunya pindah divisi.
- [ ] HRIS-13: Admin dan HR mengatur jatah cuti tiap karyawan; peran lain ditolak dan kepala divisi tidak melihatnya.
- [ ] HRIS-14: Pengajuan dan sisa cuti memakai jatah masing-masing karyawan, juga saat jatah diubah bersamaan dengan pengajuan.
- [ ] PROF-01: User mengganti foto profilnya sendiri dan foto lama dihapus dari penyimpanan.
- [ ] PROF-02: User menghapus foto profilnya sendiri.
- [ ] PROF-03: Foto yang bukan gambar, terlalu besar, atau terdeteksi virus ditolak.
- [ ] PROF-04: Foto hanya bisa dibuka setelah login.
- [ ] PROF-05: User mengganti passwordnya sendiri; password lama tidak berlaku lagi, dan dua penggantian bersamaan hanya menyimpan satu.
- [ ] PROF-06: Password saat ini yang salah ditolak tanpa mengeluarkan user, dibatasi, dan dicatat di audit log tanpa isi password.
- [ ] PROF-07: Mengganti password mengeluarkan semua perangkat lain, dan login dengan password lama yang sedang diproses ditolak.
