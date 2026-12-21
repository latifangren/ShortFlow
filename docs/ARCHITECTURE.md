# Arsitektur — ShortFlow

Versi 0.1 · 2026-12-22 · Pasangan dokumen PRD.md

## 1. Prinsip

1. **Inti adalah graph + scene model + template**, bukan provider.
   Provider AI adalah adapter yang bisa ditukar.
2. **Lokal dulu.** Satu mesin pengguna menjalankan semuanya; cloud
   hanya API provider yang dipilih pengguna.
3. **File biasa + SQLite.** Project bisa dicadangkan dengan menyalin
   folder. Tidak ada database server.
4. **Cache adalah fitur utama**, bukan optimasi belakangan: kuota
   gratis adalah sumber daya langka yang dilindungi arsitektur.
5. **Gate manusia di dalam graph**, bukan di luar: status node
   mencakup "menunggu persetujuan".

## 2. Gambaran sistem

```
┌──────────────────────── Browser ────────────────────────┐
│  Canvas node (React + React Flow)                       │
│  Panel scene · Pratinjau gate · Galeri aset · Log run   │
└──────────────────────────┬──────────────────────────────┘
                           │ HTTP + SSE (status run)
┌──────────────────────────▼──────────────────────────────┐
│  Backend (satu proses)                                  │
│  ┌────────────┐ ┌─────────────┐ ┌───────────────────┐  │
│  │ Graph      │ │ Executor    │ │ Provider adapters │  │
│  │ store      │ │ + cache     │ │ Gemini/LLM/TTS/   │  │
│  │ (SQLite)   │ │ + gate      │ │ image/render      │  │
│  └────────────┘ └─────────────┘ └───────────────────┘  │
│  Folder project: graph.json, scenes/, assets/, out/     │
└─────────────────────────────────────────────────────────┘
        │                │                    │
   Google AI Studio   Renderer lokal     FFmpeg
   (API key user)     Remotion/Python    mux + QC
```

## 3. Model data

### 3.1 Graph

```jsonc
{
  "id": "proj_...",
  "name": "HP bekas Droidspaces",
  "nodes": [
    { "id": "n1", "type": "topic",   "config": { "durationSec": 55 },
      "pos": { "x": 0, "y": 0 } },
    { "id": "n2", "type": "script",  "config": { "tone": "sarcastic" },
      "pos": { "x": 260, "y": 0 } }
  ],
  "edges": [
    { "from": "n1.brief", "to": "n2.brief" }
  ]
}
```

Port bertipe: `brief`, `script`, `scenes`, `sceneVisual`,
`sceneAudio`, `captions`, `composition`, `video`, `report`.
Validasi sambungan dilakukan di frontend dan diulang di backend.

### 3.2 Scene

```jsonc
{
  "id": "sc_03",
  "index": 3,
  "text": "Termux? Jangan bangga dulu. Itu baru terminal.",
  "emotion": { "label": "mocking", "tempo": "fast",
               "emphasis": ["Jangan bangga"], "pauseAfterMs": 250 },
  "visualPrompt": "terminal window, dismissive character pointing",
  "visualAsset": "assets/ab12….png",
  "audioAsset": "assets/cd34….wav",
  "durationSec": 3.42,
  "caption": [{ "word": "Termux?", "start": 0.0, "end": 0.6 }]
}
```

Durasi final scene selalu berasal dari audio asli, bukan target.
Timeline tidak menebak; ia mengukur.

### 3.3 Run dan cache

- Setiap eksekusi node menghasilkan `node_run`:
  `{ nodeId, sceneId?, inputHash, configHash, outputRef, status,
     provider, costEstimate, startedAt, finishedAt, error? }`
- `inputHash` = hash dari output hulu + config node + versi adapter.
  Sama → pakai hasil lama, status `cached`.
- Aset disimpan per hash konten: `assets/<sha256>.<ext>` dengan
  metadata di SQLite. Aset identik tidak diduplikasi.
- Versi hasil gate disimpan; menyetujui versi lama tidak memicu
  generate ulang.

### 3.4 Template

Template adalah graph jadi + aturan gaya + pola scene, disimpan
sebagai folder:

```
templates/06-editorial-explainer/
  template.json     (graph + variabel yang boleh diubah pengguna)
  style.md          (aturan gaya, dibaca node Naskah sebagai konteks)
  render/           (komponen Remotion / renderer Python)
```

Koleksi `rea-video-template/` yang sudah ada adalah sumber awal;
template 06, 07, 08 menjadi tiga template pertama yang dieksekusi.

## 4. Executor

- Urutan topologis dari graph; node per-scene di-fan-out menjadi
  pekerjaan per scene yang bisa jalan paralel terbatas
  (hormati rate limit provider, default 2 bersamaan).
- Status disiarkan ke UI lewat SSE: per node dan per scene.
- Kegagalan satu scene tidak membatalkan scene lain; run bisa
  dilanjutkan dari titik gagal.
- Gate menghentikan cabang itu saja; cabang lain yang tidak
  bergantung tetap jalan.
- Batas biaya per run diperiksa sebelum pekerjaan berbayar dimulai;
  pekerjaan gratis tidak pernah diblokir batas biaya.
- Pembatalan run menghentikan pekerjaan yang belum mulai; panggilan
  provider yang sudah jalan dibiarkan selesai dan hasilnya tetap
  masuk cache.

## 5. Adapter provider

Kontrak per kemampuan, bukan per vendor:

```ts
interface ScriptProvider { generate(brief, style): Promise<Script> }
interface ImageProvider  { generate(prompt, refs): Promise<Asset> }
interface VoiceProvider  { speak(text, emotion): Promise<Asset> }
interface RenderProvider { render(composition): Promise<Asset> }
```

Adapter awal:

| Kemampuan | Default gratis | Alternatif |
|---|---|---|
| Naskah | Gemini (AI Studio) | LLM lokal / provider lain |
| Gambar | Gemini Image (AI Studio) | upload manual, render kode |
| Suara | Gemini TTS + style prompt/tag emosi | rekaman manusia, TTS lokal (CosyVoice) |
| Render | Renderer Python 2.5D yang sudah ada | Remotion |

Setiap adapter menyatakan: butuh API key atau tidak, perkiraan biaya
per panggilan, batas rate, dan apakah mendukung emosi/intonasi.
Node Intonasi hanya aktif penuh pada provider suara yang mendukung
arahan gaya; pada provider datar ia menurunkan diri jadi pengaturan
tempo/jeda dan UI menyatakan itu terang-terangan.

Kredensial: disimpan terenkripsi di mesin pengguna (kunci dari
passphrase lokal atau keychain OS), tidak masuk log, tidak ikut
ekspor workflow, hanya dikirim ke provider tujuan.

## 6. Frontend

- React + React Flow untuk canvas; node adalah komponen React dengan
  port bertipe dan warna per tipe data.
- Panel samping kontekstual: konfigurasi node terpilih, daftar scene,
  pratinjau gate (teks/gambar/audio), log run, estimasi biaya.
- Pratinjau video hasil render di dalam aplikasi; contact sheet QC
  ditampilkan sebagai grid frame.
- Bahasa Indonesia sebagai bahasa antarmuka awal; string dipisah
  untuk i18n.

## 7. Backend: pilihan bahasa

| Aspek | Go | Python |
|---|---|---|
| Distribusi | satu binary, enak di Windows/server rumah | butuh venv, lebih rapuh |
| Renderer yang sudah ada | memanggil Python/FFmpeg sebagai subprocess | langsung impor |
| Ekosistem AI/TTS lokal | tipis | tebal (CosyVoice dll.) |
| Kecepatan bangun MVP | sedang | cepat |
| Kesesuaian dengan proyek pemilik | tinggi (mihombreng, BFR) | sedang |

Rekomendasi: **Go untuk backend inti** (graph, executor, cache, API),
dengan renderer dan model lokal sebagai subprocess/worker terpisah
yang berkomunikasi lewat file + JSON. Ini menjaga binary utama ringan
dan membiarkan bagian Python yang sudah terbukti tetap dipakai apa
adanya. Keputusan akhir di pemilik proyek.

## 8. Struktur repo yang diusulkan

```
shortflow/
  cmd/shortflow/        entrypoint backend
  internal/
    graph/               model graph, validasi port
    executor/            penjadwalan, cache, gate
    store/               SQLite + folder project
    providers/           adapter per vendor
    render/              pemanggil renderer + FFmpeg QC
  web/                   frontend React + React Flow
  templates/             template bawaan (06, 07, 08)
  workers/
    render2d/            renderer Python yang sudah ada
  docs/                  PRD + arsitektur ini
```

## 9. Keamanan dan batas

- Server hanya bind localhost secara default; akses LAN adalah
  pilihan eksplisit pengguna dengan autentikasi sederhana.
- Tidak ada telemetri. Tidak ada panggilan keluar selain provider
  yang dipilih pengguna dan terlihat di log run.
- Konten hasil generate adalah milik pengguna; aplikasi tidak
  mengklaim apa pun atas aset.
- Template meniru gaya umum (editorial, sketch, kartu edukasi),
  bukan identitas kanal tertentu.

## 10. Urutan bangun yang disarankan

1. **Fase 0:** executor + adapter Gemini (naskah, TTS berintonasi) +
   renderer 2.5D yang sudah ada, UI form sederhana. Bukti: satu
   video utuh, suara tidak robot, edit satu scene tidak mengulang
   semuanya.
2. **Fase 1:** canvas React Flow, gate, cache terlihat di UI,
   template sebagai graph jadi.
3. **Fase 2:** node gambar AI + konsistensi karakter, galeri aset.
4. **Fase 3:** ekspor/impor workflow, adapter tambahan, musik/SFX.

Setiap fase berhenti di video nyata yang bisa ditonton, bukan di
fitur yang baru terlihat bagus di daftar.
