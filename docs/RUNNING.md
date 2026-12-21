# Menjalankan ShortFlow di PC sendiri + dipakai agent

## Di PC Windows

Syarat: Python 3 + Pillow (`pip install pillow`) dan FFmpeg di PATH.
Backend-nya satu binary, tidak butuh Go di PC tujuan.

```bat
shortflow.exe -addr 0.0.0.0:8787 -data data
```

Buka `http://localhost:8787`. Folder `workers/` harus sebelahan
dengan `shortflow.exe`, dan jalankan dari folder itu.

Tanpa `GEMINI_API_KEY`, mode manual: naskah diisi sendiri atau
dikirim agent lewat API, audio bisa disuplai agent per scene
(bridge mode di bawah).

## Dipakai Skyla/agent dari jauh

ShortFlow adalah HTTP API biasa. Agent bisa:

1. `POST /api/projects` — buat project dari topik + daftar scene.
2. `POST /api/projects/{id}/audio/{sceneId}` — kirim audio WAV per
   scene (bridge mode: suara dari agent, bukan provider berbayar).
   Audio bridge tidak ditimpa executor.
3. `POST /api/projects/{id}/run` — render + QC.
4. `GET /api/projects/{id}/video` — ambil MP4 hasil.

Syarat jangkauan: mesin yang menjalankan ShortFlow harus bisa
dihubungi agent. Pilihan yang sudah ada di jaringan pemilik:

- **Server Ubuntu rumah (`ubuntu-hp`)**: sudah terhubung Tailscale
  dan SSH dari VM agent. ShortFlow jalan di sana, pemilik membuka
  UI dari LAN/Tailscale, agent memakai API lewat tailnet. Ini jalur
  paling siap hari ini.
- **PC Windows**: perlu Tailscale aktif di PC dan ShortFlow bind
  `0.0.0.0:8787`; agent menghubungi IP tailnet PC. PC harus menyala.
- **VM agent**: ShortFlow jalan di VM, pemilik hanya menerima hasil
  video. Paling sederhana, tapi data tidak di mesin pemilik.

Keamanan: jangan expose port 8787 ke internet publik. LAN/Tailscale
saja; API belum punya autentikasi.
