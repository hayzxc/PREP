# Produk

## Tujuan

Satu tempat untuk komunikasi antar divisi, pengiriman file yang terkontrol, dan penugasan yang bisa dilacak.

## Asumsi

- Satu perusahaan (bukan multi-tenant).
- 50 sampai 500 pengguna.
- Server dikelola sendiri.
- Dikerjakan 1 sampai 2 developer.

## Istilah

| Istilah | Arti | Nilai di kode |
| --- | --- | --- |
| Admin | Pengelola akun dan divisi, dengan akses ke semua modul | `admin` |
| HR | Pengelola data karyawan dan penggajian | `hr` |
| Kepala divisi | Pemberi dan peninjau tugas di divisinya | `head` |
| Staff | Pelaksana tugas | `staff` |
| DM | Chat dua orang | `dm` |
| Channel divisi | Ruang chat milik satu divisi | `division` |
| Channel antar divisi | Ruang chat lintas divisi | `cross` |

## Lingkup

| Modul | MVP (kerjakan) | Nanti (jangan dikerjakan dulu) |
| --- | --- | --- |
| Organisasi | Divisi, akun, peran | SSO Google atau Microsoft |
| Chat | DM, channel divisi dan antar divisi, mention, balasan | Reaksi, thread, pencarian lanjutan |
| File | Kirim ke user, channel, atau tugas; status unduh; cabut akses | Folder, versi, masa berlaku |
| Tugas | Buat, tenggat, prioritas, status, lampiran, komentar | Tugas berulang, laporan kinerja |
| Persetujuan | Ajukan, setujui atau tolak dengan catatan, riwayat, dipakai ulang modul lain | Persetujuan bertahap, delegasi, lampiran |
| HRIS | Data karyawan dan mutasi, absensi, cuti (jatah per karyawan, bawaan 12 hari per tahun) dan izin, penggajian, slip gaji | Jam kerja dan keterlambatan, lampiran surat dokter |
| Profil | Foto profil, ubah password sendiri, data kepegawaian sendiri | Lupa password lewat email |
| Notifikasi | Di aplikasi dan notifikasi browser saat aplikasi terbuka | Email, push mobile |
| Suara dan video | Tidak ada | Rapat dengan LiveKit |
