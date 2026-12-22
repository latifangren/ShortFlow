# HANDOFF ShortFlow — status 2026-12-22 08:22 WIB

Pengganti HANDOFF lama (ditulis sebelum opsi 1 OpenCode jalan; isinya sudah
ketinggalan 6+ commit). Dokumen ini disiapkan Skyla AI dari laporan kerja
yang sudah terverifikasi di chat, belum masuk repo — push hanya atas
perintah pemilik.

## Arah yang dipilih pemilik

- Opsi 1 dengan koreksi: Go + Remotion + Scene JSON jalur utama, TAPI
  `approve_gate` tidak dihapus, canvas React Flow dan render2d Pillow
  tidak dibekukan (jalur ringan/fallback terbukti).
- Provider bertingkat, tidak tergantung API: Tier 0 bridge Skyla
  (naskah + TTS per scene), Tier 1 pool Google AI Studio di Magpie
  sebagai akselerator opsional di belakang provider interface + cache +
  batas biaya, Tier 2 lokal PC (Remotion, NVENC, faster-whisper),
  Tier 3 suara sendiri/TTS lokal.
- Renderer berat jalan di PC pemilik, Skyla mengoperasikan saat
  production lewat MCP.
- Push hanya atas perintah eksplisit pemilik, per aksi. Key tidak pernah
  lewat chat; hanya dari environment mesin yang menjalankan.

## Sudah jadi dan ter-push ke main (latifangren/ShortFlow)

1. Fase 0 pipeline + Fase 1 canvas React Flow, Workbench timeline
   shot/caption/voice + inspector, template graph 06/07/08, modular
   packs, MCP, 14 adapter skill dengan credit (`ffc73a0`).
2. OpenCode opsi 1: mutex JSON store, durasi audio ffprobe + fallback
   WAV, workspace Remotion template vertikal `EditorialMotion`
   1080×1920, Workbench Player Live/MP4 (`02c4be0`).
3. Loudnorm hasil Remotion ke −15 LUFS sejajar render2d, fallback
   mempertahankan render asli bila ffmpeg gagal (`d4806f5`). Bukti:
   video ternormalisasi −15,31 LUFS, true peak −0,99 dBTP.
4. Timestamp per kata: scene menyimpan `words`, caption Remotion
   mengikuti timing nyata; worker opsional faster-whisper
   (`SHORTFLOW_WHISPER=1`, cache per scene, gagal = balik interpolasi);
   MCP `set_words` (`161d8cd`).
5. Provider suara bertingkat: bridge → Magpie pool AI Studio →
   Gemini langsung → placeholder senyap; penjaga biaya
   `SHORTFLOW_COST_CAP_USD`, cache per provider, urutan tier
   `SHORTFLOW_VOICE_TIERS` (`0575568`).
6. Visual per scene: `visualPrompt` → gambar Magpie (Nano Banana,
   model via env) dengan cache + penjaga biaya; MCP `upload_image`
   bridge; kartu Remotion berlatarkan gambar (`d1608bf`). Sekalian
   bug `words` yang dibuang `render.mjs` diperbaiki.
7. Skor Hook transparan (MCP `score_hook`, tiap poin ada alasan) +
   renderer threejs blocky 3D: kota, karakter lompat pose per emosi,
   koin berputar, kamera punch-in, caption highlight per kata,
   loudnorm −15,37 LUFS (`38b0ade`). Bukti 2 scene 10,1 detik.

Tiga renderer hidup: render2d ringan, Remotion editorial, threejs 3D.
E2E Tier 0 (suara Skyla) → Remotion terbukti: 8 scene, 38,5 detik.

## Belum terbukti / belum dikerjakan

- Magpie asli (TTS + gambar): menunggu key di environment PC/Ubuntu
  pemilik. Jalur bridge terbukti penuh; kontrak tier teruji dengan
  server tiruan.
- faster-whisper asli: belum terpasang di VM; kontrak teruji, model
  belum. Di PC: `pip install faster-whisper`.
- NVENC + Chrome di PC Windows pemilik belum diuji.
- Suara tidak robot: TTS bawaan Skyla masih robot di telinga pemilik;
  Gemini TTS via Tier 1 adalah jalur uji berikutnya, atau rekaman
  suara pemilik sendiri.
- Capture threejs per frame lambat di VM (4 menit / 10 detik video);
  di GPU asli jauh lebih cepat, tapi jalur capture belum seefisien
  Remotion. Optimasi berikutnya kalau gaya 3D jadi andalan.
- Musik/SFX ducking otomatis (Fase 2 roadmap) belum ada.
- Kriteria keluar Fase 1 roadmap belum diuji formal (susun graph dari
  kosong, gate edit manual, ekspor-impor identik) — checkbox roadmap
  di repo juga belum disinkronkan dengan yang sudah jadi.
- Fase 3 (Clip) dan sisa Fase 4 (Animate offline, Publish) belum
  dimulai. MCP yang di roadmap masuk Fase 4 sudah hidup duluan.
- Clone OpenCode di Ubuntu tertinggal beberapa commit dari main;
  `git pull` dulu sebelum kerja lagi.

## Aturan kerja

- Gaya naskah: sarcastic, rada mengejek, clickbait hook — jangan kalem.
- Suara favorit: Brave Cloud, Exhilarated Drum, Vibrant Boulder,
  Thrilled Banner.
- Verifikasi dari clone segar + tes, bukan percaya laporan agent lain.
- Jangan push/commit atas nama pemilik tanpa perintah eksplisit.
