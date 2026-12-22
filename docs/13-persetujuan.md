# Fitur: persetujuan

Terkait: [05-hak-akses.md](05-hak-akses.md), [04-api.md](04-api.md)

Satu alur persetujuan untuk semua modul. Pengajuan umum dibuat dari halaman Persetujuan. Modul lain membuat pengajuan lewat interface `contract.Approvals`. Cuti dan izin di [14-hris.md](14-hris.md) sudah memakainya.

## Perilaku

- Staff dan HR memilih satu penyetuju: kepala divisi (divisi mana pun) atau admin yang aktif. Modul lain bisa membatasinya ke satu divisi lewat `ApproverInOwnDivision`; cuti dan izin hanya menerima kepala divisi pengaju atau admin.
- Pengajuan kepala divisi diputuskan oleh admin. `approver_id` kosong, dan admin aktif mana pun bisa memutuskan. Cukup satu keputusan.
- Admin tidak membuat pengajuan.
- Menu Persetujuan hanya tampil untuk admin dan kepala divisi. Staff dan HR mengajukan cuti dan izin dari halaman Cuti & Izin.
- Tidak ada yang bisa memutuskan pengajuannya sendiri.
- Pengajuan umum tetap pada penyetuju yang dipilih. Jika perannya berubah menjadi staff atau HR, atau akunnya dinonaktifkan, ia tidak bisa lagi memutuskan; pengaju bisa membatalkan lalu mengajukan ulang.
- Pengajuan dengan `ApproverInOwnDivision` dari staff dan HR menyimpan divisi pengaju di `approver_division_id`. Jika penyetujunya pindah divisi, turun menjadi staff atau HR, atau dinonaktifkan, pengajuan yang masih menunggu dialihkan di transaksi yang sama: `approver_id` dikosongkan, lalu admin aktif mana pun atau kepala aktif divisi itu bisa memutuskan, termasuk kepala yang diangkat kemudian. Penyetuju yang naik menjadi admin tetap memegang pengajuannya.
- Kepala yang diangkat setelah pengalihan melihat pengajuan itu di kotak masuknya, tetapi tidak mendapat notifikasi.
- Pengalihan dicatat di riwayat sebagai `pending` ke `pending` dengan pelaku pengubah akun, dan para pemutus baru mendapat notifikasi. Pengajuan yang sudah final tidak berubah.
- Setiap perubahan ditulis ke `approval_history` dan membuat notifikasi.

## Status

| Dari | Ke | Oleh | Catatan |
| --- | --- | --- | --- |
| (baru) | `pending` | Pengaju | |
| `pending` | `approved` | Penyetuju | `note` opsional |
| `pending` | `rejected` | Penyetuju | `note` wajib |
| `pending` | `cancelled` | Pengaju | |
| `pending` | `pending` | Pengubah akun penyetuju | Pengalihan otomatis, `note` diisi sistem |

Selain `pending`, semua status bersifat final. Perubahan lain ditolak dengan 409.

## Batas input

Judul 200, keterangan 10.000, catatan 2.000 karakter.

## Dipakai modul lain

1. Saat merangkai service di `cmd/server/router.go`, daftarkan satu handler per jenis data: `approvals.Handle("asset_loan", handler)`.
2. Di dalam transaksi modul, panggil `RequestTx` dengan `SubjectType` dan `SubjectID`.
3. Setelah commit, panggil `Announce` supaya penyetuju menerima event realtime.
4. Saat pengajuan disetujui, ditolak, atau dibatalkan, handler dipanggil di transaksi yang sama. Jika handler mengembalikan error, keputusan ikut dibatalkan.

Satu data hanya boleh punya satu pengajuan `pending`. `POST /approvals` hanya membuat pengajuan umum (`subject_type: general`), sehingga klien tidak bisa membuat pengajuan atas nama modul lain.

## Kriteria terima

- [ ] APPR-01: Staff hanya bisa memilih kepala divisi atau admin yang aktif.
- [ ] APPR-02: Pengajuan kepala divisi masuk ke semua admin aktif.
- [ ] APPR-03: Penolakan tanpa catatan ditolak.
- [ ] APPR-04: Hanya penyetuju yang bisa memutuskan, dan tidak untuk pengajuannya sendiri.
- [ ] APPR-05: Selain pengaju dan penyetuju mendapat 404, termasuk admin lain.
- [ ] APPR-06: Keputusan bersifat final, juga saat dua admin memutuskan bersamaan.
- [ ] APPR-07: Riwayat menampilkan pelaku, waktu, status lama, status baru, dan catatan.
- [ ] APPR-08: Penyetuju mendapat notifikasi pengajuan, pengaju mendapat notifikasi keputusan.
- [ ] APPR-09: Pengaju bisa membatalkan pengajuan yang masih menunggu.
- [ ] APPR-10: Modul lain bisa memakai persetujuan dan menjalankan efeknya dalam transaksi yang sama.
- [ ] APPR-11: Pengajuan berdivisi yang masih menunggu dialihkan ke kepala divisi itu atau admin saat penyetujunya pindah divisi, diturunkan, atau dinonaktifkan.
