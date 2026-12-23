# 02: Mengganti password mengeluarkan perangkat lain

**What to build:** Saat password diganti, semua perangkat lain milik pengguna itu langsung dikeluarkan dan chat-nya terputus. Perangkat yang dipakai mengganti tetap masuk. Lihat [spec](../spec.md).

**Blocked by:** 01 (Ganti password dari halaman Profil)

**Status:** ready-for-agent

- [ ] Sesi lain milik pengguna itu tidak berlaku lagi; sesi yang dipakai dan sesi pengguna lain tetap berlaku.
- [ ] WebSocket sesi yang dicabut ditutup; WebSocket sesi yang dipakai tidak.
- [ ] Penggantian yang gagal tidak mencabut sesi mana pun.
- [ ] Login dengan password lama yang sedang diproses saat password diganti ditolak dan tidak membuat sesi.
- [ ] Pengguna diberi tahu bahwa perangkat lain sudah dikeluarkan.
- [ ] Dokumen diperbarui, termasuk kriteria PROF-07.
