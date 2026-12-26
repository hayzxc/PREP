# Dasbor biaya penggajian di Beranda

Status: ready-for-agent

## Problem Statement

Admin dan HR tidak bisa melihat biaya penggajian perusahaan dari Beranda. Untuk tahu berapa biaya bulan ini, apakah naik dari bulan sebelumnya, dan divisi mana yang paling besar, mereka harus membuka HRIS, masuk ke tab Penggajian, memilih periode satu per satu, lalu menjumlahkan sendiri per divisi.

## Solution

Beranda admin dan HR mendapat bagian **Biaya penggajian** yang menampilkan:

- ringkasan periode terakhir: total kotor, potongan, total bersih, dan jumlah karyawan, dengan perubahan total kotor terhadap periode sebelumnya;
- tren total kotor per bulan, maksimal 12 bulan terakhir;
- total kotor per divisi untuk periode terakhir, dari yang terbesar.

Kepala divisi dan staff tidak melihat bagian ini.

## User Stories

1. Sebagai admin, saya ingin melihat total kotor penggajian periode terakhir di Beranda, supaya tahu biaya perusahaan tanpa membuka HRIS.
2. Sebagai HR, saya ingin melihat total bersih periode terakhir, supaya tahu dana yang harus dibayarkan ke karyawan.
3. Sebagai HR, saya ingin melihat total potongan periode terakhir, supaya selisih kotor dan bersih bisa dijelaskan.
4. Sebagai HR, saya ingin melihat jumlah karyawan di periode itu, supaya bisa memastikan tidak ada yang terlewat.
5. Sebagai admin, saya ingin melihat bulan periode yang ditampilkan, supaya tidak salah membaca angka bulan lain.
6. Sebagai HR, saya ingin melihat apakah periode itu masih draf atau sudah final, supaya tidak menganggap angka sementara sebagai angka pasti.
7. Sebagai admin, saya ingin melihat perubahan total kotor terhadap periode sebelumnya dalam persen, supaya kenaikan biaya cepat terlihat.
8. Sebagai admin, saya ingin nama periode pembandingnya disebut, supaya jelas saat ada bulan yang dilewati.
9. Sebagai HR yang baru membuat periode pertama, saya ingin perubahan tidak ditampilkan saat belum ada pembanding, supaya tidak muncul angka yang menyesatkan.
10. Sebagai admin, saya ingin melihat tren total kotor per bulan, supaya arah biaya terlihat.
11. Sebagai admin, saya ingin bulan tanpa periode tetap terlihat kosong di tren, supaya jeda tidak terbaca sebagai bulan yang berurutan.
12. Sebagai HR, saya ingin bulan yang masih draf dibedakan di tren, supaya angka sementara mudah dikenali.
13. Sebagai admin, saya ingin melihat nilai lengkap tiap bulan saat menunjuk atau memfokuskan kolomnya, supaya tidak menebak dari sumbu.
14. Sebagai pengguna keyboard atau pembaca layar, saya ingin tren yang sama tersedia sebagai tabel, supaya data tidak bergantung pada gambar atau hover.
15. Sebagai admin, saya ingin melihat biaya per divisi dari yang terbesar, supaya tahu divisi yang paling banyak menyerap biaya.
16. Sebagai HR, saya ingin melihat jumlah karyawan tiap divisi di samping biayanya, supaya perbandingannya adil.
17. Sebagai HR, saya ingin karyawan tanpa divisi dikelompokkan sebagai "Tanpa divisi", supaya jumlah per divisi sama dengan total kotor.
18. Sebagai HR, saya ingin membuka HRIS dari bagian ini, supaya bisa memeriksa rinciannya.
19. Sebagai HR di kantor yang belum memakai penggajian, saya ingin pesan bahwa belum ada periode, supaya tidak mengira aplikasinya rusak.
20. Sebagai admin, saya ingin pesan gagal dan tombol coba lagi saat data tidak termuat, supaya nol tidak disalahartikan sebagai data asli.
21. Sebagai admin, saya ingin bagian lain di Beranda tetap berfungsi saat data penggajian gagal dimuat.
22. Sebagai staff atau kepala divisi, saya tidak melihat biaya penggajian, supaya gaji tetap rahasia.
23. Sebagai pengguna layar kecil, saya ingin bagian ini tetap terbaca tanpa geser ke samping.

## Implementation Decisions

- Hanya perubahan UI. Endpoint daftar periode dan detail periode yang sudah ada dipakai apa adanya. Tidak ada migrasi, endpoint, atau aturan izin baru.
- Izin mengikuti baris "Kelola penggajian" di dokumen hak akses: admin dan HR. Server tetap yang menolak peran lain; UI tidak memanggil endpoint penggajian untuk kepala divisi dan staff.
- Bagian ini menjadi modul sendiri yang dipasang di Beranda. Beranda hanya memutuskan apakah bagian ini tampil.
- "Periode terakhir" adalah periode dengan bulan paling baru, draf maupun final, sama dengan periode yang terpilih otomatis di tab Penggajian. Statusnya selalu ditampilkan.
- "Biaya" berarti total kotor (gaji pokok, tunjangan, lembur). Potongan dihitung dari total kotor dikurangi total bersih, karena daftar periode tidak mengirim potongan.
- Perubahan dihitung terhadap periode terdekat sebelumnya, dan nama bulannya disebut. Tidak ditampilkan kalau tidak ada pembanding atau pembandingnya nol. Warnanya netral, karena kenaikan biaya penggajian tidak selalu buruk.
- Tren memakai kolom satu warna. Rentangnya paling banyak 12 bulan kalender yang berakhir di periode terakhir, dan mulai dari periode pertama di rentang itu. Draf memakai pola garis dengan legenda, supaya tidak dibedakan oleh warna saja.
- Nominal di kartu, tooltip, tabel, dan daftar divisi ditulis lengkap. Hanya sumbu yang memakai bentuk ringkas.
- Biaya per divisi dihitung di klien dari detail periode terakhir, dikelompokkan menurut nama divisi, yang unik di database. Semua divisi ditampilkan.
- Grafik dibuat dengan HTML dan CSS. Tidak ada library grafik baru.
- Warna grafik memakai token `chart-1`. Total kotor menjadi kartu utama.

## Testing Decisions

- Satu seam, sudah disetujui pemilik produk: halaman Beranda dirender per peran dengan API tiruan. Test memeriksa apa yang dilihat pengguna dan endpoint apa yang dipanggil, bukan fungsi hitung di dalamnya.
- Contoh yang diikuti: test Beranda yang sudah ada.
- Nilai yang diharapkan ditulis langsung sebagai angka, tidak dihitung ulang dengan rumus yang sama.
- Test memakai ID HRIS-12 sampai HRIS-15, dijalankan sampai lolos, lalu dihapus atas permintaan pemilik produk. Isinya ada di riwayat git.
- Seam ini tidak menangkap masalah tata letak. Tampilan diperiksa di browser sebelum selesai.
- Penolakan peran lain di server sudah diuji di test penggajian yang ada.

## Out of Scope

- Pendapatan, pengeluaran, anggaran, dan faktur. PREP belum punya datanya.
- Pilihan periode atau filter tanggal di Beranda.
- Biaya divisi untuk kepala divisi.
- Ekspor data.
- Membuka HRIS langsung di tab Penggajian. Navigasi saat ini belum mendukung tujuan tab.
- Riwayat divisi per periode.

## Further Notes

- Biaya per divisi memakai divisi karyawan saat ini, karena baris penggajian tidak menyimpan divisi saat periode dibuat. Setelah mutasi, biaya periode lama ikut pindah ke divisi baru. Tab Penggajian sudah berperilaku sama.
