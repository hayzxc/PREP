# Hak akses

Default: tolak. Akses hanya diberikan oleh aturan di file ini.

## Matriks

| Aksi | Admin | Kepala divisi | Staff |
| --- | --- | --- | --- |
| Kelola akun dan divisi | Ya | Tidak | Tidak |
| Buat channel divisi | Ya | Divisinya | Tidak |
| Buat channel antar divisi | Ya | Ya, ikut sebagai anggota | Tidak |
| Kelola anggota channel | Ya | Channel divisinya | Tidak |
| Mulai DM | Ya | Ya | Ya |
| Baca dan kirim di percakapan | Jika anggota | Jika anggota | Jika anggota |
| Buat tugas | Tidak | Untuk staff divisinya | Tidak |
| Lihat tugas | Tidak | Semua di divisinya | Yang ditugaskan kepadanya |
| Ubah status tugas | Tidak | `done`, revisi, `cancelled` | `in_progress`, `review` |
| Lihat audit log | Ya | Tidak | Tidak |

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

- User nonaktif tidak bisa login. Semua sesinya dicabut dan WebSocket-nya diputus.
- Admin tidak bisa mengubah perannya sendiri atau menonaktifkan akunnya sendiri, sehingga selalu ada admin aktif.
- Mengubah peran user menjadi `admin` wajib mengirim `division_id: null` secara eksplisit.
- Kepala berarti setiap user ber-`role = 'head'` di divisi itu, bukan hanya pembuat tugas.
- Channel divisi otomatis (`is_default`) dibuat saat divisi dibuat dan anggotanya diatur sistem: semua user divisi itu. Anggotanya tidak bisa diubah lewat API.
- Channel divisi tambahan dibuat admin (dengan `division_id`) atau kepala divisi itu. Kepala pembuatnya otomatis menjadi anggota. Anggota lain dipilih manual dari user divisi itu; admin hanya masuk jika ditambahkan.
- Admin bisa melihat daftar semua channel non-DM (`scope=all`) tanpa isi pesan, untuk mengelola anggota tanpa menjadi anggota.
- Pindah divisi atau menjadi admin mengeluarkan user dari semua channel divisi lamanya.
- Lampiran tugas boleh ditambahkan oleh kepala divisi tugas itu dan oleh staff penerimanya selama status penerima itu belum `done` atau `cancelled`.
- Pencabutan file hanya oleh pemiliknya. Pencabutan tidak menghapus objek di penyimpanan.
- Penerima yang aksesnya dicabut tidak lagi melihat file itu (nama, ukuran, ID) di pesan DM-nya. Pengirim tetap melihatnya.
- Unduhan dan upgrade WebSocket yang datang dari situs lain (`Sec-Fetch-Site: cross-site`) ditolak.
- Staff hanya melihat baris penugasan dan riwayat miliknya sendiri pada tugas yang sama; komentar dan lampiran terlihat semua penerima.
- Tugas yang semua penerimanya sudah `done` atau `cancelled` tidak bisa diubah lagi dan tidak bisa diberi lampiran baru (403). Komentar tetap boleh.
- Admin mendapat 404 untuk tugas tertentu (`/tasks/{id}` dan turunannya), dan 403 untuk daftar serta pembuatan tugas.
- Harus selalu ada minimal satu admin aktif. Perubahan yang membuat jumlah admin aktif menjadi nol ditolak.
- Admin mengelola channel tanpa otomatis menjadi anggotanya, sehingga tidak bisa membaca isinya kecuali ditambahkan. Penambahan dicatat di audit log.
- Bantuan lintas divisi: kepala meminta lewat DM atau channel antar divisi, lalu kepala divisi tujuan yang membuat tugas. Tidak ada fitur permintaan khusus di MVP.

## Test wajib

- Staff tidak bisa membuat tugas.
- Kepala tidak bisa menugaskan staff divisi lain.
- Bukan anggota mendapat 404 saat membaca pesan.
- Bukan penerima mendapat 404 saat mengunduh.
- Admin mendapat 404 saat membuka DM orang lain.
