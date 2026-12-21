# ShortFlow Web — Canvas React Flow

Frontend canvas: React + TypeScript + Vite + `@xyflow/react`.

```bash
cd web
npm install
npm run build   # hasil ke ../internal/app/webdist, tertanam di binary Go
npm run dev     # dev server, /api diproxy ke backend 127.0.0.1:8787
```

Pengguna akhir tidak butuh Node: hasil build sudah tertanam di
binary ShortFlow dan disajikan di `/canvas/`.
