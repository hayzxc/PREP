# 01: Tema, mode tampilan, dan identitas PRERP

**What to build:** Seluruh aplikasi memakai warna dan bentuk baru, bernama PRERP dengan logonya, dan pengguna bisa memilih mode Sistem, Terang, atau Gelap. Lihat [spec](../spec.md).

**Blocked by:** None (can start immediately)

**Status:** done, kecuali pemeriksaan desktop

- [x] Semua warna berasal dari token; tidak ada warna palet langsung di komponen (UI-01).
- [x] Kontras token lolos di kedua mode (UI-02).
- [x] Mode tampilan bisa dipilih, diingat di perangkat, dan tidak berkedip saat halaman dibuka (UI-03).
- [x] Nama PRERP, logo, dan ikon tab tampil di web (UI-04).
- [ ] Nama aplikasi desktop dan ikonnya ikut berubah. Sudah diubah, tapi belum dikompilasi: Visual C++ Build Tools dan Windows SDK tidak ada di mesin ini (`rc.exe` tidak ditemukan).
- [x] Slip gaji tetap tercetak terang di mode gelap.
- [x] Dokumen tampilan dibuat dan didaftarkan.
