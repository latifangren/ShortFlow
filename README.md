# ShortFlow

Workflow node untuk produksi video pendek — Higgsfield low budget:
gambar, naskah, intonasi, dan suara saling terhubung dalam satu graph
seperti ComfyUI, berjalan di kuota gratis dan render lokal.

> **Status: Fase 0 — belum bisa dipakai.** Repo ini baru berisi dokumen
> desain dan skeleton. Belum ada aplikasi yang bisa dijalankan.

## Idenya

Produksi Shorts biasanya tersebar: naskah di chat, gambar di generator,
suara di TTS, animasi di kode, caption dan sinkronisasi manual.
ShortFlow menyatukannya sebagai graph node:

```
Topik → Template → Naskah → Pecah Scene ─┬→ Visual ────────┐
                                          ├→ Intonasi → Suara ┤
                                          └→ Caption ───────┤
                                                            ▼
                              Timeline → Render → QC → Export
```

Unit kerja utamanya adalah **scene**: tiap scene memegang teks, emosi,
prompt visual, aset, audio, durasi, dan caption. Mengedit satu scene
hanya menjalankan ulang node di hilirnya (cache per node, seperti
ComfyUI), dan hasil AI melewati gate persetujuan manusia sebelum
render.

## Modul yang direncanakan

- **Create** — topik jadi video utuh: naskah sarcastic/clickbait,
  intonasi per scene, suara, visual bergaya, render lokal.
- **Clip** — video panjang jadi klip 9:16: transkrip, momen viral
  berskor, reframe, caption.
- **Animate** — karakter 2.5D/stickman offline dengan style pack.
- **Publish** — judul, thumbnail, caption posting, jadwal.

Semuanya di atas fondasi yang sama: graph node, model scene, cache,
gate manusia, adapter provider. Ditambah API/MCP agar agent bisa
menjalankan workflow yang sama tanpa UI.

## Prinsip low budget

- Gratis dulu: kuota Google AI Studio (teks, gambar, TTS berintonasi)
  dan render lokal. Provider berbayar hanya adapter opsional dengan
  estimasi biaya terlihat sebelum jalan.
- API key milik pengguna, tersimpan lokal terenkripsi, tidak pernah
  masuk repo atau log.
- Project dan aset adalah file biasa di folder pengguna.

## Dokumen

- [PRD](docs/PRD.md) — masalah, konsep, node MVP, tahapan.
- [Arsitektur](docs/ARCHITECTURE.md) — model data, executor, cache,
  adapter provider, struktur repo.
- [Referensi](docs/REFERENCES.md) — pemetaan openshorts,
  AI-Youtube-Shorts-Generator, Stickman-Studio, dan katalog style.

## Tahapan

1. **Fase 0** — bukti jalur: topik → naskah → scene → intonasi →
   Gemini TTS → caption → render 2.5D, tanpa canvas dulu.
2. **Fase 1** — canvas node, cache dan gate terlihat di UI, template
   sebagai graph jadi.
3. **Fase 2** — visual AI per scene dan style pack.
4. **Fase 3** — modul Clip, Animate offline, Publish, API/MCP.

## Lisensi

MIT — lihat [LICENSE](LICENSE).
