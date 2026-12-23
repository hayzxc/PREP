# Redesign UI PRERP

**Status:** done, kecuali pemeriksaan desktop

## Problem Statement

Tampilan aplikasi terlalu polos: hampir seluruhnya hitam-putih, tanpa identitas, dan menunya hanya sebaris tombol teks. Pengguna sulit melihat status dan hal yang menunggu mereka. Mode gelap tidak bisa dinyalakan. Di HP, panel samping Chat dan Tugas tidak muat. Nama aplikasi juga tidak seragam ("CLERP" di README, "Kantor" di aplikasi).

## Solution

Aplikasi bernama PRERP dengan gaya SAP Fiori modern (tema Horizon) berwarna teal: latar abu muda, permukaan putih bersudut bulat, ikon berwarna, dan status yang memakai ikon dan teks. Menu utama pindah ke samping, dan menjadi bar bawah di HP. Chat menjadi halaman pertama. Semua halaman bisa dipakai di HP, dalam mode terang maupun gelap. Fitur dan izin tidak berubah.

## User Stories

1. Sebagai pengguna, saya ingin melihat nama dan logo PRERP di login, di aplikasi, di tab browser, dan di aplikasi desktop, supaya tahu saya berada di aplikasi yang benar.
2. Sebagai pengguna, saya ingin tampilan yang berwarna dan rapi, supaya mudah membedakan bagian halaman.
3. Sebagai pengguna, saya ingin mode gelap mengikuti pengaturan perangkat, supaya nyaman tanpa mengatur apa pun.
4. Sebagai pengguna, saya ingin memilih mode Terang atau Gelap sendiri dan pilihan itu diingat di perangkat ini.
5. Sebagai pengguna, saya ingin kembali ke pilihan Sistem kapan saja.
6. Sebagai pengguna, saya ingin halaman tidak berkedip putih saat dibuka dalam mode gelap.
7. Sebagai pengguna dengan penglihatan terbatas, saya ingin teks mudah dibaca di kedua mode, dan status tidak dibedakan dengan warna saja.
8. Sebagai pengguna keyboard, saya ingin selalu melihat elemen yang sedang fokus.
9. Sebagai pengguna, saya ingin menu di samping dengan ikon dan nama, supaya cepat menemukan modul.
10. Sebagai pengguna, saya ingin melihat jumlah pesan belum dibaca di menu Chat dari halaman mana pun.
11. Sebagai admin atau kepala divisi, saya ingin melihat jumlah pengajuan yang menunggu keputusan saya di menu Persetujuan.
12. Sebagai pengguna laptop kecil, saya ingin menciutkan menu menjadi ikon saja, supaya ruang kerja lebih luas.
13. Sebagai pengguna HP, saya ingin menu di bawah layar yang terjangkau jempol.
14. Sebagai admin dengan banyak menu, saya ingin menu sisanya ada di "Lainnya" di HP.
15. Sebagai pengguna, saya ingin profil, mode tampilan, dan Keluar berada di satu menu akun.
16. Sebagai pengguna, saya ingin mencari menu, orang, atau channel dari atas halaman, lalu langsung membukanya.
17. Sebagai pengguna, saya hanya ingin menemukan menu yang boleh saya buka dan channel yang saya ikuti.
18. Sebagai pengguna, saya ingin aplikasi langsung terbuka di Chat, karena itu yang paling sering saya pakai.
19. Sebagai pengguna chat, saya ingin channel dan orang punya warna yang tetap, supaya mudah dikenali.
20. Sebagai pengguna chat, saya ingin pesan saya berbeda warna dan posisi dari pesan orang lain.
21. Sebagai pengguna chat, saya ingin membuka file dan anggota percakapan lewat tombol, seperti sebelumnya.
22. Sebagai pengguna HP, saya ingin daftar percakapan memenuhi layar, lalu berganti ke isi percakapan saat dibuka, dengan tombol kembali.
23. Sebagai pengguna, saya ingin halaman kosong menjelaskan apa yang bisa saya lakukan.
24. Sebagai pengguna, saya ingin kartu di Beranda punya ikon dan keterangan singkat, supaya cepat dibaca.
25. Sebagai penerima tugas, saya ingin melihat status dan keterlambatan dengan jelas di daftar tugas.
26. Sebagai pengguna HP, saya ingin membuka detail tugas dan persetujuan sebagai satu layar penuh dan bisa kembali ke daftar.
27. Sebagai HR, saya ingin mencari karyawan berdasarkan nama atau NIK di tabel.
28. Sebagai HR atau admin, saya ingin aksi tabel terkumpul di satu menu per baris, supaya tabel tidak penuh tombol.
29. Sebagai pengguna HP, saya ingin tabel berubah menjadi kartu berlabel, supaya tidak perlu menggeser ke samping.
30. Sebagai HR, saya ingin slip gaji tetap tercetak hitam di atas putih, walaupun saya memakai mode gelap.
31. Sebagai pemilik produk, saya ingin warna merek diatur dari satu tempat, supaya bisa diganti tanpa membongkar halaman.

## Implementation Decisions

- **Komponen tetap** (React, Tailwind, shadcn). Nilai SAP Horizon hanya dipakai sebagai acuan; tidak ada paket atau font SAP yang dipasang. Font tetap Geist.
- **Satu sumber warna.** Semua warna adalah token di stylesheet utama, masing-masing dengan nilai terang dan gelap lewat `light-dark()`. Komponen tidak boleh memakai warna langsung dari palet Tailwind. Selain token dasar shadcn, ada token untuk status (baik, peringatan, buruk, info), gelembung pesan, dan delapan warna identitas untuk orang dan channel.
- **Warna utama** teal `#046c7a`.
- **Mode tampilan** punya tiga pilihan: Sistem (bawaan), Terang, Gelap. Disimpan di `localStorage` per perangkat dan diterapkan sebelum halaman digambar. Skripnya berupa file terpisah, bukan inline, supaya tetap cocok dengan kebijakan keamanan konten. Ini bukan data akun; tidak ada perubahan database.
- **Warna identitas** ditentukan dari ID orang atau channel, jadi sama di semua layar dan semua perangkat.
- **Navigasi** memakai satu daftar menu per peran yang sudah ada, dengan Chat di urutan pertama. Isi menu per peran tidak berubah, kecuali Profil yang pindah ke menu akun. Di layar sempit, empat menu pertama tampil di bar bawah dan sisanya di "Lainnya". Kalau menunya hanya empat, "Lainnya" tidak ada.
- **Angka di menu** memakai data yang sudah diambil aplikasi: jumlah pesan belum dibaca, dan pengajuan yang menunggu untuk peran yang boleh memutuskan.
- **Pencarian** berjalan di klien atas data yang sudah boleh dilihat pengguna. Memilih orang membuka percakapan langsung dengannya. Isi pesan tidak dicari.
- **Halaman pertama** adalah Chat. Halaman yang tidak boleh dibuka tetap dialihkan ke Beranda.
- **Daftar dan detail** (Chat, Tugas, Persetujuan) tampil berdampingan di layar lebar dan bergantian di layar sempit.
- **Kepadatan campuran:** kontrol 36px, tabel lebih rapat, dan area sentuh minimal 44px di perangkat sentuh.
- **Keterangan kecil di Beranda** hanya dibuat kalau datanya sudah tersedia di aplikasi.
- **Nama PRERP** dipakai di web, aplikasi desktop, installer, dan README. Nama repo, database, folder server, identifier aplikasi desktop, dan variabel environment tidak berubah.
- **Izin tidak berubah** dan tetap diperiksa di server.
- **Dokumen baru** untuk tampilan, dengan kriteria terima UI-01 sampai UI-11:
  - UI-01: Komponen hanya memakai token warna.
  - UI-02: Kontras teks minimal 4,5:1 dan batas isian minimal 3:1, di mode terang dan gelap.
  - UI-03: Mode Sistem, Terang, dan Gelap bisa dipilih dan diingat di perangkat.
  - UI-04: Nama dan logo PRERP tampil di login, aplikasi, dan judul tab.
  - UI-05: Menu mengikuti peran, menandai halaman aktif, dan menampilkan jumlah yang menunggu.
  - UI-06: Di layar sempit, paling banyak empat menu tampil di bawah; sisanya di "Lainnya".
  - UI-07: Pencarian hanya menampilkan menu yang boleh dibuka, orang aktif, dan channel yang diikuti.
  - UI-08: Aplikasi dibuka di Chat.
  - UI-09: Di layar sempit, daftar dan detail bergantian dengan tombol kembali.
  - UI-10: Status ditampilkan dengan ikon dan teks.
  - UI-11: Di layar sempit, tabel menjadi kartu dengan label tiap kolom.

## Testing Decisions

- Test memeriksa yang dilihat dan dilakukan pengguna: nama tombol, isi menu, halaman yang terbuka, dan permintaan yang dikirim. Nama kelas CSS tidak diuji.
- **Titik uji:**
  1. Tampilan React dengan transport API tiruan, seperti test yang sudah ada.
  2. Stylesheet dan sumber komponen dibaca sebagai teks, untuk kontras (UI-02) dan warna langsung (UI-01).
- Test lama tetap berlaku. Yang diubah hanya yang memang berubah: letak dan urutan menu, halaman pertama, dan tombol yang pindah ke menu.
- Hal yang tidak bisa diuji jsdom (lebar layar, kontras yang tampak, halaman melebar) diperiksa di Chrome pada tiap tiket, dengan database sementara yang dihapus setelahnya.

## Out of Scope

- Fitur dan alur kerja baru, termasuk reset password oleh admin.
- Pencarian isi pesan, dan pratinjau pesan terakhir di daftar percakapan (butuh perubahan API).
- PWA yang bisa dipasang dan push mobile.
- Menyimpan mode tampilan di akun.
- Mengganti nama repo, database, folder server, dan variabel environment.

## Further Notes

- Contoh yang disetujui ada di `prototype.html`, dengan susunan chat A. File itu bukan kode produksi.
- Karena nama produk desktop berubah, Windows bisa menganggapnya aplikasi baru; instalasi "Kantor" yang lama mungkin perlu dihapus manual.
