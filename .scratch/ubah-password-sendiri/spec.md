# Ubah password sendiri

**Status:** ready-for-agent

## Problem Statement

Password awal dibuat oleh admin dan tidak bisa diganti oleh siapa pun setelah itu. Admin yang membuat akun tetap tahu password orang tersebut, dan pengguna yang merasa passwordnya bocor tidak bisa berbuat apa-apa. Ini harus beres sebelum uji coba dengan divisi sungguhan.

## Solution

Setiap pengguna bisa mengganti passwordnya sendiri dari halaman Profil dengan memasukkan password saat ini dan password baru. Perangkat yang dipakai mengganti tetap masuk, sedangkan semua perangkat lain langsung dikeluarkan dan harus login dengan password baru.

## User Stories

1. Sebagai staff, saya ingin mengganti password awal dari admin, supaya hanya saya yang mengetahuinya.
2. Sebagai kepala divisi, HR, atau admin, saya ingin mengganti password saya dengan cara yang sama, supaya akun dengan akses lebih luas juga terlindungi.
3. Sebagai pengguna, saya ingin diminta password saat ini, supaya orang yang memakai komputer saya yang terbuka tidak bisa mengambil alih akun.
4. Sebagai pengguna, saya ingin mengetik password baru dua kali, supaya salah ketik tidak mengunci saya dari akun sendiri.
5. Sebagai pengguna, saya ingin tahu syarat panjang password sebelum mengirim, supaya tidak perlu menebak.
6. Sebagai pengguna, saya ingin pesan yang jelas saat password saat ini salah, dan tetap berada di halaman Profil, supaya bisa mencoba lagi.
7. Sebagai pengguna, saya ingin password baru yang sama dengan yang lama ditolak, supaya saya tidak mengira sudah menggantinya.
8. Sebagai pengguna, saya ingin tetap masuk di perangkat yang saya pakai setelah mengganti password, supaya pekerjaan tidak terputus.
9. Sebagai pengguna yang curiga akunnya dipakai orang lain, saya ingin semua perangkat lain langsung dikeluarkan, supaya penyusup kehilangan akses.
10. Sebagai pengguna, saya ingin chat di perangkat lain ikut terputus saat itu juga, supaya pesan baru tidak terus masuk ke sana.
11. Sebagai pengguna, saya ingin password lama tidak bisa dipakai login lagi, supaya penggantian benar-benar berlaku.
12. Sebagai pengguna, saya ingin login dengan password lama yang sedang diproses saat password diganti ikut gagal, supaya tidak ada sesi yang lolos.
13. Sebagai pengguna, saya ingin pengelola password browser mengenali form ini, supaya password baru bisa dibuat dan disimpan otomatis.
14. Sebagai pengguna, saya ingin konfirmasi bahwa password sudah diganti dan perangkat lain sudah dikeluarkan.
15. Sebagai pengguna, saya ingin isian password dikosongkan setelah berhasil, supaya tidak tertinggal di layar.
16. Sebagai pengguna, saya ingin password saya tidak berubah kalau ada langkah yang gagal, supaya tidak terjebak di antara password lama dan baru.
17. Sebagai pemilik sistem, saya ingin percobaan menebak password saat ini dibatasi, supaya sesi yang dicuri tidak bisa dipakai menebak password.
18. Sebagai pemilik sistem, saya ingin batas itu tidak ikut mengunci login pengguna, supaya penyalahgunaan sesi tidak menghalangi pemilik akun.
19. Sebagai admin, saya ingin penggantian password dan percobaan yang gagal tercatat di audit log tanpa isi password, supaya kejadian mencurigakan bisa ditelusuri.
20. Sebagai admin, saya tidak bisa mengganti password orang lain lewat fitur ini.

## Implementation Decisions

- **Modul:** modul auth memiliki fitur ini, karena ia pemilik verifikasi password, sesi, dan pembatas percobaan.
- **Kontrak API:** `POST /me/password` dengan `current_password` dan `new_password`, menjawab 204. Pengguna diambil dari sesi; tidak ada ID di permintaan.
- **Password saat ini salah dijawab 400 `validation_error`, bukan 401.** Klien memperlakukan 401 sebagai sesi berakhir dan akan mengeluarkan pengguna.
- **Aturan password baru** memakai validasi yang sudah ada (8 sampai 128 karakter) dan harus berbeda dari password saat ini. Tidak ada aturan kerumitan. Spasi tidak dipotong.
- **Pembatas percobaan:** 5 kali gagal per 15 menit per pengguna, dengan penghitung terpisah dari login. Yang berhasil tidak dihitung. Lewat batas dijawab 429 `rate_limited`.
- **Satu transaksi:** kunci baris user, simpan hash baru, cabut semua sesi lain, dan tulis audit. Hash baru hanya disimpan jika hash yang tersimpan masih sama dengan yang diverifikasi, supaya dua penggantian bersamaan tidak saling menimpa. Penggantian yang kalah diperlakukan seperti password saat ini salah.
- **Hash dihitung di luar transaksi**, karena Argon2id lambat dan tidak boleh menahan kunci baris.
- **Sesi yang dipakai tetap berlaku.** WebSocket sesi yang dicabut ditutup setelah commit, per sesi, sehingga perangkat yang dipakai tidak terputus.
- **Balapan dengan login:** pembuatan sesi hanya berhasil jika hash password user masih sama dengan yang baru diverifikasi. Jika sudah berubah, login dijawab sama seperti password salah.
- **Audit:** aksi baru untuk password diganti dan untuk percobaan yang gagal, dengan pengguna itu sebagai pelaku dan target. Password dan hash tidak pernah masuk audit atau log.
- **UI:** kartu "Password" di tab Profil saya, berisi password saat ini, password baru, dan ulangi password baru. Kecocokan ulangan hanya diperiksa di klien. Isian memakai atribut autofill yang sesuai.
- **Tanpa migrasi database.**
- **Dokumen ikut diperbarui:** produk (pindah dari "Nanti" ke MVP), API, hak akses, keamanan, HRIS dan profil, serta panduan auth untuk agen. Kriteria terima baru:
  - PROF-05: User mengganti passwordnya sendiri dengan password saat ini; password lama tidak berlaku lagi.
  - PROF-06: Percobaan dengan password saat ini yang salah ditolak, dibatasi, dan dicatat, tanpa mengeluarkan user.
  - PROF-07: Mengganti password mengeluarkan semua perangkat lain, termasuk login lama yang sedang diproses, dan tidak mengeluarkan perangkat yang dipakai.

## Testing Decisions

- Test memeriksa perilaku dari luar: status dan isi respons, bisa tidaknya login, berlaku tidaknya sesi, dan yang tampil di layar.
- **Titik uji sama seperti fitur sebelumnya, tanpa titik baru:**
  1. HTTP API modul auth dengan PostgreSQL sungguhan. Contoh yang ada: test login, batas percobaan, logout yang hanya memutus sesinya sendiri, dan login yang berbalapan dengan penonaktifan.
  2. Tampilan React dengan transport API tiruan. Contoh yang ada: test kartu foto profil.
- Kasus API: berhasil, password saat ini salah, password baru terlalu pendek, terlalu panjang, atau sama; tanpa sesi; `Origin` salah; batas percobaan dan login yang tetap bisa; sesi lain dicabut dan WebSocket-nya diputus sedangkan sesi sendiri tidak; login lama yang berbalapan; dua penggantian bersamaan; audit tanpa isi password.
- Kasus tampilan: mengirim data yang benar, ulangan yang tidak cocok tidak mengirim permintaan, pesan salah tampil tanpa keluar dari halaman, dan isian kosong setelah berhasil.

## Out of Scope

- Reset password oleh admin untuk pengguna yang lupa password.
- Lupa password lewat email; belum ada pengiriman email.
- Kewajiban mengganti password saat login pertama, atau password yang kedaluwarsa.
- Daftar perangkat yang sedang masuk dan mengeluarkan perangkat satu per satu.
- Autentikasi dua langkah dan pemeriksaan password bocor.

## Further Notes

- Sampai ada reset oleh admin, pengguna yang lupa password tidak bisa ditolong lewat aplikasi, dan perubahan ini membuat kasus itu lebih mungkin terjadi.
- Pembatas percobaan disimpan di memori seperti pembatas login, jadi hanya berlaku untuk satu instance.
