# Fitur: file

Terkait: [05-hak-akses.md](05-hak-akses.md) (aturan unduh)

## Tempat di aplikasi

Tidak ada halaman File terpisah. File dikirim dan dikelola dari halaman Chat: lampiran di kolom pesan, tombol kirim ke beberapa orang, menu klik kanan pada pesan, dan panel File (lihat [06-chat.md](06-chat.md)). Lampiran tugas ditambahkan dari detail tugas.

## Field `POST /files`

| Field | Keterangan |
| --- | --- |
| `file` | Satu file |
| `recipient_ids` | Kirim ke satu atau beberapa user |
| `conversation_id` | Kirim ke channel |
| `task_id` | Lampirkan ke tugas |
| `body` | Teks pendamping, opsional |
| `client_msg_id` | Wajib untuk kiriman ke user atau channel |

Isi tepat satu dari `recipient_ids`, `conversation_id`, atau `task_id`. Field tujuan dikirim sebelum `file` supaya izin bisa diperiksa sebelum isi file dibaca.

## Alur upload

1. Periksa sesi dan izin atas tujuan.
2. Alirkan file ke lokasi sementara. Hentikan jika melewati batas (awal 100 MB, bisa dikonfigurasi).
3. Tentukan tipe dari isi file, bukan dari ekstensi atau header klien.
4. Pindai dengan ClamAV. Jika ClamAV tidak bisa dihubungi, tolak.
5. Simpan ke penyimpanan S3 dengan nama UUID.
6. Dalam satu transaksi:
   - ke user: buat `file_recipients`, lalu satu pesan DM per penerima beserta `message_files`
   - ke channel: buat satu pesan beserta `message_files`
   - ke tugas: buat `task_files`
7. Kirim event dan notifikasi.
8. Jika gagal di tengah, hapus file sementara. Objek yang sudah tersimpan dihapus hanya bila terbukti tidak dirujuk database; bila tidak bisa dipastikan, objek dipertahankan dan dicatat di log.

Tipe file tidak diblokir di MVP. Tipe hasil deteksi disimpan di `mime_type`. Perlindungan ada di pemindaian dan cara unduh.

## Unduh

- Backend memeriksa izin, mencatat `file_downloads`, lalu mengalirkan isi file.
- Selalu kirim `Content-Disposition: attachment`, `X-Content-Type-Options: nosniff`, dan `Content-Security-Policy: default-src 'none'; sandbox`.

## Kriteria terima

- [ ] FILE-01: Kirim ke tiga user membuat satu objek file dan tiga pesan DM.
- [ ] FILE-02: User di luar penerima tidak bisa mengunduh meski tahu ID file.
- [ ] FILE-03: Setelah akses dicabut, penerima tidak bisa mengunduh dan melihat tulisan "File ini telah dicabut" tanpa nama filenya.
- [ ] FILE-04: File di atas batas ditolak dengan 413.
- [ ] FILE-05: File uji EICAR ditolak dengan 422.
- [ ] FILE-06: Pengirim bisa melihat siapa yang sudah mengunduh.
- [ ] FILE-07: Satu file bisa dikirim ke beberapa orang dari halaman Chat.
