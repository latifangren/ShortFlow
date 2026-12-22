# HANDOFF ShortFlow — status 2026-12-22 20:37 WIB

Pengganti HANDOFF lama. Dokumen ini mencatat status terverifikasi di
`latifangren/ShortFlow` branch `main` (diperbarui OpenCode setelah uji
langsung Magpie lokal, `faster-whisper`, dan E2E Remotion). Push hanya
atas perintah eksplisit pemilik.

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
8. Magpie lokal tanpa API key (`891da64`): `Available()` mengizinkan
   loopback (`127.0.0.1`/`localhost`/`::1`) tanpa `MAGPIE_API_KEY`;
   TTS native `/v1beta/models/ai-studio/gemini-3.8-flash-tts:generateContent`
   dengan parser `inlineData` + multi-chunk Markdown data URI
   `[media](data:audio/l16;...;base64,...)` dibungkus WAV; default gambar
   naik ke `ai-studio/gemini-nano-banana-3` (`size: "1024x1792"`,
   opsi Nano Banana 2 `ai-studio/gemini-3.1-flash-image`). Bukti uji
   gambar: NB3 `1530×2720` (`17,1s`), NB2 `1536×2752` (`14,7s`);
   E2E `render2d` `4,97s` (`−14,39 LUFS`) + cache hit di run ke-2.
9. `faster-whisper` lokal + E2E penuh Magpie → Whisper → Remotion
   (commit ini):
   - `workers/whisper/words.py` decode audio ke PCM 16 kHz mono lewat
     `ffmpeg` (workaround `av>=19` menghapus argumen `metadata_errors`
     yang masih dipakai `faster-whisper 1.2.1`); `internal/app/executor.go`
     otomatis memakai `workers/whisper/.venv/bin/python` (override
     `SHORTFLOW_PYTHON`).
   - Fix kritis `internal/app/provider.go`: `speakGeminiNative` mengirim
     `sc.Text` verbatim karena backend `ai-studio` lokal menolak
     `systemInstruction` (`HTTP 400`) dan prefix instruksi emosi ikut
     dibaca keras (±5 detik ekstra per scene).
   - Fix visual `workers/remotion/src/ShortFlowVideo.tsx`: watermark
     `01`/`02`/`03` diperkecil & digeser ke kanan-atas agar tidak
     bertabrakan dengan teks caption; kontras label durasi diperbaiki.
   - Bukti E2E 3 scene tanpa API key (`MAGPIE_BASE_URL=http://127.0.0.1:3425/v1
     SHORTFLOW_WHISPER=1`): `14,80s`, `1080×1920 @ 30fps`, `8,9 MB`,
     `input_i: "-14.24" LUFS`, `input_tp: "-0.80" dBTP`, transkrip
     Whisper bersih (`11/11/13` kata), total `185,3s` di CPU i3-9100 (`495a8a0`).
10. Musik/SFX + auto-ducking otomatis (Fase 2, commit ini):
    - `internal/app/audio_mix.go` (post-pass FFmpeg seragam untuk
      `remotion`, `render2d`, dan `threejs`): loop/trim + fade BGM,
      normalisasi `48 kHz stereo`, sidechain auto-ducking waveform
      (`sidechaincompress=threshold=0.025:ratio=...:attack=40:release=350:makeup=1`),
      SFX per scene via `adelay`, `amix=normalize=0`, `-c:v copy`,
      lalu `normalizeLoudness` ke target `−15 LUFS / −1 dBTP`.
    - `Settings` (`bgmAsset`, `bgmVolume`, `duckEnabled`, `duckRatio`,
      `sfxVolume`) dan `Scene.sfxAsset`.
    - HTTP API: `GET/POST/DELETE /api/projects/{id}/bgm` dan
      `/api/projects/{id}/sfx/{sceneId}`, plus partial update di
      `POST /api/projects/{id}/settings`.
    - MCP tools baru: `upload_bgm`, `upload_sfx`, `set_audio_mix`.
    - Workbench UI (`web/src/main.tsx`, `web/src/style.css`, `webdist`):
      panel Audio Mix (BGM/SFX) di inspector + penanda `♪` di clip `voice`.
    - Bukti: `go test -race -v ./...` (`15 passed`), `go vet ./...`,
      `npm run build` (`1,88s`), ukur ducking `sidechaincompress`:
      BGM `−35,0 dB` saat vokal vs `−30,1 dB` saat jeda (delta `4,9 dB`).

Tiga renderer hidup: render2d ringan, Remotion editorial, threejs 3D.
E2E Tier 0 (suara Skyla) → Remotion terbukti: 8 scene, 38,5 detik.
E2E Tier 1 lokal (Magpie Gemini TTS + Nano Banana 3 + Whisper) → Remotion
terbukti: 3 scene, 14,8 detik.

## Belum terbukti / belum dikerjakan

- Magpie lokal `ai-studio`: TTS native (`:generateContent`) & gambar
  Nano Banana 2/3 sudah terbukti jalan **tanpa API key** di Ubuntu.
  Catatan: 1 dari 8 akun di Magpie UI masih berstatus `Sign-in required`,
  endpoint OpenAI `/v1/audio/speech` mengembalikan `404` pada plugin
  `magpie-gemini-web`, dan MCP `magpie-gemini-media-tool__speak_text`
  error `All API keys exhausted` — jalur yang dipakai ShortFlow adalah
  endpoint native `/v1beta/...:generateContent`.
- `faster-whisper` lokal di Ubuntu sudah terbukti (`workers/whisper/.venv`,
  `5,23s` CPU untuk ±5s audio); di PC Windows belum diuji.
- NVENC + Chrome di PC Windows pemilik belum diuji.
- Evaluasi telinga pemilik atas suara `Puck` dari `gemini-3.8-flash-tts`
  (apakah sudah pas menggantikan TTS bawaan Skyla yang dinilai robot),
  plus alternatif rekaman suara sendiri atau voice lain bila perlu.
- Capture threejs per frame lambat di VM (4 menit / 10 detik video);
  di GPU asli jauh lebih cepat, tapi jalur capture belum seefisien
  Remotion. Optimasi berikutnya kalau gaya 3D jadi andalan.
- Musik/SFX ducking otomatis (Fase 2): sudah terimplementasi & teruji
  otomatis (`applyAudioMix` + `normalizeLoudness`, MCP, HTTP, Workbench);
  tinggal uji dengar E2E dengan lagu BGM nyata + vokal Gemini TTS.
- Kriteria keluar Fase 1 roadmap belum diuji formal (susun graph dari
  kosong, gate edit manual, ekspor-impor identik) — checkbox roadmap
  di repo juga belum disinkronkan dengan yang sudah jadi.
- Fase 3 (Clip) dan sisa Fase 4 (Animate offline, Publish) belum
  dimulai. MCP yang di roadmap masuk Fase 4 sudah hidup duluan.

## Aturan kerja

- Gaya naskah: sarcastic, rada mengejek, clickbait hook — jangan kalem.
- Suara favorit: Brave Cloud, Exhilarated Drum, Vibrant Boulder,
  Thrilled Banner.
- Verifikasi dari clone segar + tes, bukan percaya laporan agent lain.
- Jangan push/commit atas nama pemilik tanpa perintah eksplisit.
