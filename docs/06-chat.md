# Fitur: chat

Terkait: [03-database.md](03-database.md), [04-api.md](04-api.md), [05-hak-akses.md](05-hak-akses.md)

## Perilaku

- Tiap divisi otomatis punya satu channel divisi. User baru otomatis menjadi anggotanya. Pindah divisi memindahkan keanggotaan channel divisi.
- Antara dua user hanya ada satu DM (`dm_key`).
- Panjang pesan maksimum 4000 karakter. Pesan kosong hanya boleh kalau ada file.
- `client_msg_id` dibuat klien. Kirim ulang dengan ID yang sama mengembalikan pesan lama.
- Balasan (`reply_to`) harus menunjuk pesan di percakapan yang sama.
- Mention ditulis di `body` sebagai `<@USER_ID>` (UUID user). Klien menampilkannya sebagai nama. Mention hanya berlaku untuk anggota percakapan dan membuat notifikasi `mention`.
- Isi pesan dirender sebagai teks, bukan HTML.
- Klik kanan pada pesan (atau tombol opsi pesan) membuka menu: balas, salin teks, dan untuk tiap file unduh serta info. Pengirim file juga bisa melihat status unduh dan mencabut semua akses. File yang aksesnya sudah dicabut seluruhnya tetap tampil untuk pengirimnya dengan tanda "Akses dicabut". Penerima melihat "File ini telah dicabut" di pesan dan notifikasinya, langsung tanpa memuat ulang.
- Panel File di percakapan menampilkan file dari pesan yang sudah dimuat. File di pesan lebih lama muncul setelah pesan itu dimuat.
- Pesan tampil sebagai bubble: pesan sendiri di kanan, pesan orang lain di kiri. Nama pengirim hanya tampil di pesan pertama dari rangkaian pesan orang yang sama, bersama foto profilnya.
- Status dibaca memakai `last_read_message_id` per anggota.

## Kriteria terima

- [ ] CHAT-01: Pesan muncul di penerima yang online tanpa muat ulang halaman.
- [ ] CHAT-02: Setelah koneksi putus lalu tersambung, tidak ada pesan hilang atau ganda.
- [ ] CHAT-03: Kirim ulang dengan `client_msg_id` sama tidak membuat duplikat.
- [ ] CHAT-04: Jumlah belum dibaca benar di dua perangkat milik user yang sama.
- [ ] CHAT-05: Bukan anggota tidak bisa membaca atau menerima event percakapan.
- [ ] CHAT-06: Klik kanan pada pesan membuka menu balas, salin, dan kelola file.
- [ ] CHAT-07: Panel File menampilkan file dari pesan percakapan yang sudah dimuat.
- [ ] CHAT-08: Pesan sendiri tampil di bubble kanan dan pesan orang lain di bubble kiri.
