# Tampilan

Terkait: [02-arsitektur.md](02-arsitektur.md), [05-hak-akses.md](05-hak-akses.md)

Nama produk yang dilihat pengguna adalah **PRERP**: di web, judul tab, aplikasi desktop, dan installer. Nama repo, database, folder server, identifier aplikasi desktop, dan environment variable tetap `inventaris-kantor` atau `INVENTARIS_*`.

## Warna

- Semua warna adalah token di `web/src/index.css`. Tiap token punya nilai terang dan gelap lewat `light-dark()`. Untuk mengganti warna merek, ubah `--primary`, `--primary-hover`, `--brand`, `--accent`, `--accent-foreground`, dan `--ring`.
- Komponen tidak memakai warna palet Tailwind (`bg-red-500`), nilai hex, atau varian `dark:`.

| Token | Dipakai untuk |
| --- | --- |
| `primary` | Latar tombol utama. Selalu berpasangan dengan `primary-foreground` |
| `brand` | Teks dan ikon berwarna merek |
| `accent` | Latar pilihan yang aktif |
| `border` | Garis hiasan antar bagian |
| `control`, `input` | Batas tombol dan isian |
| `success`, `warning`, `info`, `destructive` | Teks status. Latarnya memakai akhiran `-soft` |
| `alert` | Angka pemberitahuan |
| `bubble-own`, `bubble-other` | Gelembung pesan |
| `identity-1` sampai `identity-8` | Warna orang dan channel, ditentukan dari ID supaya sama di semua perangkat |

## Mode tampilan

- Pilihannya Sistem (bawaan), Terang, dan Gelap. Disimpan di `localStorage` perangkat, bukan di akun.
- `web/public/theme.js` menerapkan pilihan itu sebelum halaman digambar, supaya tidak berkedip. Skripnya berupa file karena CSP produksi (`script-src 'self'`) menolak skrip inline.
- Halaman yang dicetak selalu memakai mode terang.

## Navigasi

- Urutan menu ada di `web/src/features/shell/nav.ts`: Chat, Beranda, lalu menu lain sesuai peran (lihat [05-hak-akses.md](05-hak-akses.md)).
- Di layar lebar, menu ada di samping dan bisa diciutkan menjadi ikon. Di bawah 768px, empat menu pertama tampil di bar bawah dan sisanya di "Lainnya".
- Profil, mode tampilan, dan Keluar ada di menu akun (foto di kanan atas).
- Angka di menu Chat adalah jumlah pesan belum dibaca. Angka di Persetujuan adalah pengajuan yang menunggu keputusan pengguna; hanya diminta untuk kepala divisi dan admin.
- Pencarian di atas halaman mencari menu, orang, dan channel dari data yang sudah dikirim server untuk pengguna itu. Isi pesan tidak dicari. Memilih orang membuka percakapan langsung.

## Halaman daftar dan isi

- Aplikasi dibuka di Chat.
- Daftar dan isinya tampil berdampingan di layar lebar. Di bawah 768px keduanya bergantian: isi memenuhi layar dan punya tombol kembali.
- Daftar atau isi yang kosong memakai `EmptyState`, dengan kalimat yang menjelaskan langkah berikutnya.

## Tabel

- Semua tabel memakai `DataTable`. Kalau ruang tabel kurang dari 36rem, tiap baris menjadi kartu dengan label tiap kolom. Ukurannya mengikuti ruang tabel, bukan lebar layar.
- Aksi di tabel HRIS dan Administrasi ada di tombol "⋯" tiap baris (`RowActions`). Satu aksi pada data sendiri, seperti membatalkan cuti atau mencabut akses file, tetap berupa tombol.

## Status

- Status selalu ditulis dengan ikon dan teks lewat `StatusBadges`, tidak pernah hanya dengan warna.

## Isian nominal

- Isian uang memakai `RupiahInput`: "Rp" tampil di depan dan titik ribuan muncul saat mengetik. Nilai yang dikirim ke server tetap bilangan bulat.
- Selain angka diabaikan. Desimal pada teks yang ditempel dibuang, jadi "Rp7.500.000,00" menjadi 7.500.000.

## Kriteria terima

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
- UI-12: Isian nominal menampilkan "Rp" dan titik ribuan saat mengetik, dan mengirim angka ke server.
