# Hak akses

Default: tolak. Akses hanya diberikan oleh aturan di file ini.

## Matriks

| Aksi | Admin | HR | Kepala divisi | Staff |
| --- | --- | --- | --- | --- |
| Kelola akun dan divisi | Ya | Tidak | Tidak | Tidak |
| Buat channel divisi | Ya | Tidak | Divisinya | Tidak |
| Buat channel antar divisi | Ya | Tidak | Ya, ikut sebagai anggota | Tidak |
| Kelola anggota channel | Ya | Tidak | Channel divisinya | Tidak |
| Mulai DM | Ya | Ya | Ya | Ya |
| Baca dan kirim di percakapan | Jika anggota | Jika anggota | Jika anggota | Jika anggota |
| Buat tugas | Untuk staff di satu divisi | Tidak | Untuk staff divisinya | Tidak |
| Lihat tugas | Semua divisi | Tidak | Semua di divisinya | Yang ditugaskan kepadanya |
| Ubah status tugas | `done`, revisi, `cancelled` | Tidak | `done`, revisi, `cancelled` | `in_progress`, `review` |
| Buat pengajuan, termasuk cuti dan izin | Tidak | Ya, memilih penyetuju* | Ya, diputuskan admin | Ya, memilih penyetuju* |
| Putuskan pengajuan | Dari kepala divisi, jika dipilih pengaju, atau jika dialihkan | Tidak | Jika dipilih pengaju, atau jika dialihkan ke divisinya | Tidak |
| Lihat pengajuan | Jika pengaju atau penyetuju | Jika pengaju | Jika pengaju atau penyetuju | Jika pengaju |
| Lihat semua cuti dan izin | Ya | Ya | Tidak | Tidak |
| Lihat data karyawan | Semua, termasuk gaji | Semua, termasuk gaji | Divisinya, tanpa gaji, rekening, email, dan jatah cuti | Miliknya sendiri |
| Ubah data karyawan | Ya | Ya | Tidak | Tidak |
| Lihat absensi | Semua | Semua | Divisinya | Miliknya sendiri |
| Kelola penggajian | Ya | Ya | Tidak | Tidak |
| Lihat slip gaji | Miliknya sendiri | Miliknya sendiri | Miliknya sendiri | Miliknya sendiri |
| Ganti atau hapus foto profil | Miliknya sendiri | Miliknya sendiri | Miliknya sendiri | Miliknya sendiri |
| Ganti password | Miliknya sendiri | Miliknya sendiri | Miliknya sendiri | Miliknya sendiri |
| Lihat audit log | Ya | Tidak | Tidak | Tidak |

\* Untuk cuti dan izin, penyetujunya hanya kepala divisi sendiri atau admin.

## Aturan unduh file

```text
boleh_unduh(user, file) =
     file.owner_id == user
  OR (file.revoked_at kosong AND (
        ada file_recipients(file, user) dengan revoked_at kosong
     OR user anggota percakapan non-DM yang pesannya memuat file
     OR file terlampir di tugas yang boleh dilihat user
  ))
```

## Aturan tambahan

- Pengajuan hanya terlihat oleh pengaju dan penyetujunya. Orang lain mendapat 404, termasuk admin yang bukan penyetuju. Tidak ada yang bisa memutuskan pengajuannya sendiri. Hanya pengaju yang bisa membatalkan. Orang yang sudah memutuskan tetap bisa melihat pengajuan itu meski perannya berubah. Lihat [13-persetujuan.md](13-persetujuan.md).
- Kepala divisi yang pindah divisi, diturunkan perannya, atau dinonaktifkan tidak bisa lagi memutuskan cuti dan izin divisi lamanya. Pengajuan yang masih menunggu dialihkan ke kepala divisi itu (termasuk yang diangkat kemudian) atau admin. Pengajuan umum tidak dialihkan.
- Admin dan HR melihat data cuti dan izin semua orang dari HRIS, tetapi pengajuan umum orang lain tetap tertutup. Lihat [14-hris.md](14-hris.md).
- Membuka semua modul untuk admin tidak membuka DM dan file pribadi. Lampiran tugas bisa dibuka admin karena admin melihat tugasnya.
- Jatah cuti diatur admin dan HR. HR boleh mengubah jatahnya sendiri. Karyawan hanya melihat jatahnya sendiri, dan kepala divisi tidak melihat jatah karyawan divisinya.
- User nonaktif tidak bisa login, termasuk saat dinonaktifkan ketika login sedang diproses. Semua sesinya dicabut dan WebSocket-nya diputus.
- Admin bisa membuat akun admin lain atau menjadikan user lain admin. Peran lain tidak bisa.
- Admin tidak bisa mengubah perannya sendiri atau menonaktifkan akunnya sendiri, sehingga selalu ada admin aktif.
- Mengubah peran user menjadi `admin` wajib mengirim `division_id: null` secara eksplisit.
- Kepala berarti setiap user ber-`role = 'head'` di divisi itu, bukan hanya pembuat tugas.
- Channel divisi otomatis (`is_default`) dibuat saat divisi dibuat dan anggotanya diatur sistem: semua user divisi itu. Anggotanya tidak bisa diubah lewat API.
- Channel divisi tambahan dibuat admin (dengan `division_id`) atau kepala divisi itu. Kepala pembuatnya otomatis menjadi anggota. Anggota lain dipilih manual dari user divisi itu; admin hanya masuk jika ditambahkan.
- Admin bisa melihat daftar semua channel non-DM (`scope=all`) tanpa isi pesan, untuk mengelola anggota tanpa menjadi anggota.
- Pindah divisi atau menjadi admin mengeluarkan user dari semua channel divisi lamanya.
- Lampiran tugas boleh ditambahkan oleh admin, kepala divisi tugas itu, dan staff penerimanya selama status penerima itu belum `done` atau `cancelled`.
- Pencabutan file hanya oleh pemiliknya. Pencabutan tidak menghapus objek di penyimpanan.
- Penerima yang aksesnya dicabut tidak lagi melihat file itu (nama, ukuran, ID) di pesan maupun notifikasi. Sebagai gantinya tampil tulisan "File ini telah dicabut"; server hanya mengirim jumlahnya (`revoked_files`). Pengirim tetap melihatnya. File yang dicabut seluruhnya hanya dikirim ke pemiliknya, dengan `revoked_at` terisi.
- Unduhan dan upgrade WebSocket yang datang dari situs lain (`Sec-Fetch-Site: cross-site`) ditolak.
- Staff hanya melihat baris penugasan dan riwayat miliknya sendiri pada tugas yang sama; komentar dan lampiran terlihat semua penerima.
- Tugas yang semua penerimanya sudah `done` atau `cancelled` tidak bisa diubah lagi dan tidak bisa diberi lampiran baru (403). Komentar tetap boleh.
- HR mendapat 403 untuk daftar dan pembuatan tugas, dan 404 untuk tugas tertentu.
- Harus selalu ada minimal satu admin aktif. Perubahan yang membuat jumlah admin aktif menjadi nol ditolak.
- Admin mengelola channel tanpa otomatis menjadi anggotanya, sehingga tidak bisa membaca isinya kecuali ditambahkan. Penambahan dicatat di audit log.
- Bantuan lintas divisi: kepala meminta lewat DM atau channel antar divisi, lalu kepala divisi tujuan yang membuat tugas. Tidak ada fitur permintaan khusus di MVP.

## Test wajib

- Staff tidak bisa membuat tugas.
- Kepala tidak bisa menugaskan staff divisi lain.
- Bukan anggota mendapat 404 saat membaca pesan.
- Bukan penerima mendapat 404 saat mengunduh.
- Admin mendapat 404 saat membuka DM orang lain.
- Kepala tidak melihat gaji karyawan dan tidak bisa membuka penggajian.
- Kepala yang pindah divisi mendapat 404 untuk cuti dan izin divisi lamanya yang masih menunggu.
- Staff tidak bisa melihat data karyawan, absensi, atau cuti orang lain.
