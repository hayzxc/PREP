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
- Status dibaca memakai `last_read_message_id` per anggota.

## Kriteria terima

- [ ] CHAT-01: Pesan muncul di penerima yang online tanpa muat ulang halaman.
- [ ] CHAT-02: Setelah koneksi putus lalu tersambung, tidak ada pesan hilang atau ganda.
- [ ] CHAT-03: Kirim ulang dengan `client_msg_id` sama tidak membuat duplikat.
- [ ] CHAT-04: Jumlah belum dibaca benar di dua perangkat milik user yang sama.
- [ ] CHAT-05: Bukan anggota tidak bisa membaca atau menerima event percakapan.
