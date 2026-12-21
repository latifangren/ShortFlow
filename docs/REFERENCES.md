# Referensi Eksternal — Pemetaan ke ShortFlow

Dicek 2026-12-22 dari README masing-masing repo. Semua MIT.
Status: referensi desain, belum ada yang di-clone/diinstal.

## 1. mutonby/openshorts

Platform video AI self-host: Clip Generator (video panjang → klip 9:16
dengan deteksi momen, face tracking, subtitle, dubbing), AI Shorts UGC
dengan aktor AI, YouTube Studio (judul, thumbnail, publish), plus MCP
server dan REST API untuk agent. Self-host gratis via Docker, API key
sendiri (Gemini, ElevenLabs, fal.ai); versi cloud berbayar.

Yang relevan untuk kita:

- **Modul Clip**: pipeline video panjang → momen viral → reframe 9:16
  (track wajah / split dua pembicara / screencast) → caption
  faster-whisper word-level → hook overlay → skor viralitas.
- **Editor klip berbasis transkrip**: klik kata untuk menentukan cut.
- **MCP/API**: workflow bisa dipanggil agent lain, bukan cuma UI.
- **Publish**: judul, thumbnail, deskripsi, jadwal posting.
- Pola "self-host gratis, cloud berbayar" sebagai model keberlanjutan.

Yang tidak diambil: aktor UGC berbayar per video, autopilot cloud,
galeri publik. Di luar arah low-budget lokal.

## 2. Anil-matcha/AI-Youtube-Shorts-Generator

Versi ramping dari ide yang sama: URL YouTube → transkrip Whisper →
LLM menilai highlight dengan kerangka viralitas yang bisa diedit
(hook, puncak emosi, opinion bomb, revelation, konflik, quotable,
practical value) → skor + hook + alasan per klip → crop vertikal
dengan face tracking OpenCV. Mode lokal: yt-dlp + faster-whisper +
FFmpeg, hanya panggilan LLM yang remote (OpenAI/Gemini).

Yang relevan untuk kita:

- **Kerangka penilaian viralitas yang transparan dan bisa diedit** —
  cocok jadi node "Skor Hook" untuk menilai naskah kita sendiri
  sebelum render, bukan cuma memilih klip orang.
- **Mode lokal sebagai default**, API berbayar sebagai jalan pintas —
  persis filosofi low budget kita.
- Output JSON terstruktur untuk otomasi hilir.
- Cache transkrip dan unduhan — sejalan dengan cache per node kita.

Catatan: mode default-nya mendorong API berbayar (MuAPI); yang kita
ambil adalah mode lokalnya.

## 3. atharv01h/Stickman-Studio

Studio animasi stickman 100% offline untuk Windows: topik/naskah →
film stickman bergerak atau cinematic illustrated, dengan LLM lokal
tertanam (llama.cpp GGUF Qwen kecil), TTS lokal (Kokoro/Piper/SAPI),
scene graph, timeline 13 track, dan Scene Copilot untuk edit scene
dengan bahasa alami. Tanpa API key sama sekali.

Yang relevan untuk kita:

- **Bukti jalur offline penuh itu mungkin**: naskah, suara, animasi,
  render semua lokal di laptop kentang.
- **Scene graph + timeline + edit bahasa alami** — sejalan dengan
  model scene kita; copilot bisa jadi cara mengedit node tanpa
  menyentuh canvas.
- **Anti-repetisi visual**: sidik jari komposisi + perceptual hash
  frame, disimpan di SQLite — ide bagus untuk node QC kita.
- **Style pack** (S1–S18) sebagai katalog gaya yang bisa dipilih —
  pola yang sama dengan katalog skill ZIP dan template kita.
- Lip-sync dari envelope audio (RMS) — murah dan cukup untuk karakter
  2.5D kita.

Catatan: fokusnya satu gaya (stickman) dan Windows desktop; kita
mengambil pola scene/offline-nya, bukan membatasi produk ke stickman.
Kita juga sudah punya pengalaman stickman sendiri (GrowKaz, template
04–05).

## 4. Katalog skill ZIP (Viral Shorts Toolkit)

12 gaya sebagai skill teks: 3D map, Vox editorial, CGP Grey,
MinutePhysics, paint explainer, Fern documentary, Zack D, Rick Clips
3D, Roblox 3D, engineered-within 3D, all-answers science, Zelva
parallax. Sudah terbukti satu gaya (Vox editorial) bisa dirender
lokal jadi video utuh; gaya lain belum diuji.

Peran di produk: **style pack** — tiap gaya menjadi template node
dengan aturan visual, struktur scene, dan renderer-nya. Katalog ini
adalah benih perpustakaan template, digabung koleksi
rea-video-template 01–08.

## 5. Sintesis: produk multi-fungsi

Tiga repo + katalog ZIP + eksperimen kita sendiri menunjuk ke empat
modul dalam satu graph yang sama:

| Modul | Sumber pola | Isi |
|---|---|---|
| **Create** | PRD ShortFlow + katalog ZIP | topik → naskah sarcastic → scene → intonasi → suara → visual gaya → render |
| **Clip** | openshorts + AI-Youtube-Shorts-Generator | video panjang → transkrip → momen viral berskor → reframe 9:16 → caption → hook |
| **Animate** | Stickman-Studio + renderer 2.5D kita | karakter stickman/2.5D, scene graph, lip-sync envelope, style pack, offline |
| **Publish** | openshorts YouTube Studio | judul, thumbnail, caption posting, hashtag, jadwal |

Semuanya berbagi fondasi yang sama: graph node, model scene, cache,
gate manusia, adapter provider, QC. Modul adalah graph jadi yang
berbeda di atas fondasi itu, bukan empat aplikasi terpisah.

Ditambah satu permukaan kelima: **API/MCP** agar agent (termasuk
Skyla) bisa menjalankan workflow yang sama tanpa UI.

## 6. Peringatan scope

Multi-fungsi adalah tujuan akhir, bukan MVP. Urutan yang masuk akal
tetap:

1. Fase 0–1: modul Create satu jalur vertikal + canvas + cache + gate.
2. Fase 2: visual AI dan style pack dari katalog ZIP.
3. Fase 3: modul Clip (pola Anil-matcha mode lokal dulu, reframe
   canggih openshorts menyusul).
4. Fase 4: Animate offline penuh + Publish + API/MCP.

Alasannya sederhana: fondasi graph/scene/cache harus terbukti di satu
modul dulu. Empat modul di atas fondasi yang belum terbukti adalah
empat kali lipat pekerjaan yang harus dibongkar.
