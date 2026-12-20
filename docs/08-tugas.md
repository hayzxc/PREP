# Fitur: penugasan

Terkait: [05-hak-akses.md](05-hak-akses.md), [04-api.md](04-api.md)

## Perilaku

- Kepala membuat tugas untuk divisinya. `division_id` diambil dari sesi kepala, bukan dari input klien.
- Admin membuat tugas untuk divisi mana pun dan mengelola semua tugas seperti kepala. `division_id` diambil dari divisi penerima, dan semua penerima harus satu divisi.
- Penerima tugas: staff aktif di divisi yang sama, minimal satu.
- Tiap penerima punya status sendiri di `task_assignees`.
- Setiap perubahan status ditulis ke `task_history` dan membuat notifikasi.

## Status

```mermaid
stateDiagram-v2
  [*] --> assigned
  assigned --> in_progress
  in_progress --> review
  review --> done
  review --> in_progress: revisi
  assigned --> cancelled
  in_progress --> cancelled
  review --> cancelled
  done --> [*]
  cancelled --> [*]
```

| Dari | Ke | Oleh | Catatan |
| --- | --- | --- | --- |
| `assigned` | `in_progress` | Staff penerima | |
| `in_progress` | `review` | Staff penerima | Menyerahkan hasil |
| `review` | `done` | Kepala atau admin | |
| `review` | `in_progress` | Kepala atau admin | `note` wajib |
| `assigned`, `in_progress`, `review` | `cancelled` | Kepala atau admin | |

Perubahan lain ditolak dengan 409, termasuk transisi yang ada di tabel tetapi dilakukan peran yang salah. `done` dan `cancelled` bersifat final.

## Batas input

Judul 200, deskripsi 10.000, catatan 2.000, komentar 5.000 karakter. Maksimal 100 penerima per tugas.

## Terlambat

Dihitung saat dibaca, tidak disimpan: `due_at < now()` dan status bukan `done` atau `cancelled`.

## Kriteria terima

- [ ] TASK-01: Staff melihat tugas baru tanpa muat ulang halaman.
- [ ] TASK-02: Revisi tanpa catatan ditolak.
- [ ] TASK-03: Staff tidak bisa menandai tugasnya `done`.
- [ ] TASK-04: Status satu penerima tidak mengubah status penerima lain.
- [ ] TASK-05: Riwayat menampilkan pelaku, waktu, status lama, dan status baru.
- [ ] TASK-06: Admin mengelola tugas semua divisi.
