# PRD — ShortFlow: AI Workflow Node untuk Video Pendek

Versi 0.1 · 2026-12-22 · Status: draf untuk ditinjau pemilik proyek
Nama kerja sementara: **ShortFlow** (boleh diganti)

## 1. Ringkasan

ShortFlow adalah aplikasi canvas node (seperti ComfyUI) khusus produksi
video pendek vertikal. Pengguna menyusun graph: topik → template →
naskah → pecah scene → visual + intonasi + suara + caption → timeline →
render → QC → export. Setiap node bisa diedit dan dijalankan ulang
sendiri tanpa mengulang seluruh produksi, dan setiap hasil AI melewati
gate persetujuan manusia sebelum lanjut.

Posisi: "Higgsfield low budget" — bukan meniru katalog model berbayar,
melainkan workflow produksi utuh yang berjalan di kuota gratis dan
render lokal.

## 2. Masalah

1. Produksi Shorts tersebar di banyak alat: naskah di chat, gambar di
   generator, suara di TTS, animasi di kode, caption dan sinkronisasi
   manual. Ganti satu bagian = sinkronisasi ulang dengan tangan.
2. Intonasi tidak terhubung ke naskah. Naskah sarcastic dibaca TTS
   seperti presenter karena tidak ada tempat menyatakan emosi per scene.
3. Kuota gratis terbuang untuk generate ulang bagian yang tidak berubah.
4. Pola video yang sudah terbukti (template) hidup sebagai dokumen,
   bukan sebagai komponen yang bisa dieksekusi.
5. Alat yang ada (Higgsfield, open-higgsfield) berhenti di generate
   gambar/video per prompt; tidak mengurus naskah, suara, caption,
   timeline, dan QC sebagai satu produksi.

## 3. Pengguna sasaran

- Utama: kreator solo tech/oprek Indonesia yang memproduksi Shorts
  edukasi-sarcastic tanpa anggaran langganan.
- Sekunder (nanti): vibe coder yang ingin workflow video bisa
  diutak-atik seperti ComfyUI tanpa menulis kode render.

## 4. Tujuan dan bukan tujuan

### Tujuan MVP

- Satu jalur vertikal utuh: topik sampai MP4 jadi, tanpa sinkronisasi
  manual di tengah.
- Edit satu scene hanya menjalankan ulang node hilir scene itu.
- Biaya per video nol rupiah pada jalur default (kuota gratis +
  render lokal), dengan estimasi biaya terlihat sebelum node berbayar
  dijalankan.
- Template video sebagai node yang bisa dipilih dan dipakai ulang.

### Bukan tujuan MVP

- Marketplace, multi-user, billing, kolaborasi real-time.
- Generate video AI penuh per shot sebagai jalur utama.
- Editor timeline bebas ala Premiere.
- Aplikasi mobile native (web responsif cukup).

## 5. Konsep inti

### 5.1 Graph dan node

Canvas berisi node bertipe dengan port input/output bertipe
(teks, daftar scene, gambar, audio, caption, video). Kabel hanya bisa
menyambung port yang tipenya cocok. Graph disimpan sebagai JSON per
project dan bisa diekspor/diimpor seperti workflow ComfyUI.

### 5.2 Scene sebagai unit kerja

Node "Pecah Scene" menghasilkan daftar scene. Setiap scene adalah
record berisi: teks naskah, emosi/intonasi, prompt visual, aset
visual, audio, durasi, caption. Node hilir bekerja per scene
(fan-out) dan hasilnya digabung lagi di timeline (fan-in). Inilah beda
utama dari graph gambar biasa: graph-nya dua lapis — graph project dan
daftar scene di dalamnya.

### 5.3 Cache dan eksekusi parsial

Setiap node menyimpan hash dari input + konfigurasinya. Menjalankan
graph hanya mengeksekusi node yang hash-nya berubah beserta hilirnya.
Hasil generate (gambar, audio) disimpan sebagai aset dengan hash
konten, jadi generate ulang yang identik tidak membakar kuota.

### 5.4 Gate manusia

Node tertentu (naskah, visual, suara) berhenti di status "menunggu
persetujuan" dengan pratinjau. Pengguna bisa menyetujui, mengedit
manual, atau generate ulang dengan instruksi tambahan. Graph tidak
melanjutkan ke render sebelum gate lolos, kecuali pengguna mematikan
gate itu secara eksplisit per project.

### 5.5 Provider sebagai adapter

Setiap kemampuan (LLM naskah, generate gambar, TTS) diakses lewat
adapter provider dengan kontrak yang sama. Jalur default gratis:
Gemini via Google AI Studio (teks, gambar, TTS berintonasi).
Provider berbayar adalah adapter opsional. API key milik pengguna,
disimpan terenkripsi di mesin sendiri, tidak pernah dikirim ke server
pihak ketiga selain provider tujuan.

## 6. Node MVP

| Node | Input | Output | Catatan |
|---|---|---|---|
| Topik | teks bebas, durasi target, platform | brief | titik mulai |
| Template | brief | pola scene + gaya | dari koleksi template |
| Naskah | brief + pola | naskah utuh | gaya sarcastic/clickbait, humanizer pass, gate |
| Pecah Scene | naskah | daftar scene | durasi target per scene |
| Visual | scene | aset gambar/animasi | generate AI, render kode 2.5D, atau upload; gate |
| Intonasi | scene | arahan emosi/tempo/tekanan | diterjemahkan ke style prompt/tag TTS |
| Suara | scene + intonasi | audio per scene | TTS berintonasi atau rekaman manusia; gate |
| Caption | scene + audio | caption bertiming | kinetik 1–3 kata |
| Musik/SFX | brief | trek audio | opsional, volume ducking otomatis |
| Timeline | semua scene | komposisi | urutan, transisi, durasi final dari audio |
| Render | komposisi | MP4 | Remotion / renderer Python, per scene ter-cache |
| QC | MP4 | laporan | durasi, loudness, teks kepotong, contact sheet |
| Export | MP4 + QC | file + caption posting | 1080×1920, judul, hashtag |

## 7. Alur pengguna utama

1. Buat project, pilih template (mis. editorial explainer atau
   karakter 2.5D sarcastic), isi topik.
2. Jalankan sampai node Naskah; baca, edit hook-nya, setujui.
3. Graph memecah scene; pengguna meninjau daftar scene, mengubah
   emosi per scene bila perlu.
4. Visual dan suara digenerate per scene; pratinjau per scene,
   generate ulang hanya scene yang jelek.
5. Timeline menyusun otomatis mengikuti durasi audio asli.
6. Render, QC otomatis, export MP4 + caption posting.
7. Besoknya ganti topik: graph yang sama, template yang sama,
   produksi berikutnya tinggal mengulang dari langkah 2.

## 8. Kebutuhan fungsional

- F1 Canvas node: tambah/hapus/sambung node, validasi tipe port,
  simpan posisi, zoom/pan, minimap.
- F2 Eksekusi graph: urutan topologis, fan-out per scene, status per
  node (idle, jalan, menunggu gate, selesai, gagal), batalkan run.
- F3 Cache: hash input per node dan per scene; tombol "jalankan ulang
  dari sini" dan "paksa generate ulang".
- F4 Gate: pratinjau hasil, setujui/edit/generate ulang dengan
  instruksi, riwayat versi per node.
- F5 Provider: tambah API key, pilih model per kemampuan, estimasi
  biaya/kuota sebelum run, batas biaya per run.
- F6 Template: daftar template bawaan dari koleksi yang ada, template
  sebagai file yang bisa ditambah tanpa mengubah kode inti.
- F7 Aset: galeri per project, aset bisa dipakai ulang antar scene
  dan antar project.
- F8 Render dan QC: render per scene ter-cache, gabung dengan FFmpeg,
  laporan QC otomatis (loudness target sekitar −14 s.d. −16 LUFS,
  true peak ≤ −1 dBTP, durasi sesuai target ±10%).
- F9 Ekspor/impor workflow JSON.

## 9. Kebutuhan non-fungsional

- Berjalan lokal di PC pengguna (Windows) dan/atau server rumah;
  tidak wajib cloud.
- Ringan: backend satu proses + SQLite; tidak butuh GPU untuk jalur
  default (render kode 2.5D dan Remotion CPU cukup).
- API key tidak pernah tampil di log, tidak ikut ekspor workflow.
- Semua aset dan project adalah file biasa di folder yang bisa
  dicadangkan pengguna sendiri.
- Antarmuka Bahasa Indonesia dulu, struktur siap i18n.

## 10. Metrik keberhasilan MVP

- Satu video 45–60 detik selesai dari topik sampai export tanpa
  menyentuh alat lain di tengah.
- Mengedit satu scene dan render ulang selesai tanpa generate ulang
  scene lain (terbukti dari log cache).
- Biaya jalur default Rp0; tidak ada panggilan berbayar tanpa
  persetujuan eksplisit.
- Suara hasil node Intonasi dinilai pemilik proyek "tidak robot"
  dibanding TTS datar sebelumnya (uji dengar buta sederhana).

## 11. Risiko dan mitigasi

- **Kuota gratis berubah/habis** → adapter provider bisa diganti;
  cache mengurangi konsumsi; jalur rekaman manusia selalu tersedia.
- **Kualitas TTS berintonasi tidak konsisten** → generate per scene
  pendek, gate dengar per scene, simpan versi terbaik.
- **Graph terlalu bebas jadi membingungkan** → template menyediakan
  graph jadi; pengguna pemula tidak wajib menyusun dari kosong.
- **Render berat di PC kentang** → render per scene, resolusi
  pratinjau rendah, render final 1080×1920 sekali jalan.
- **Scope membengkak** → MVP satu jalur vertikal; node baru masuk
  hanya setelah jalur itu menghasilkan video nyata.

## 12. Tahapan

- **Fase 0 — Bukti jalur (tanpa canvas):** pipeline tetap
  Topik→Naskah→Scene→Intonasi→Gemini TTS→Caption→Render 2.5D yang
  sudah ada, dijalankan dari satu perintah/form sederhana. Target:
  satu video utuh, suara tidak robot.
- **Fase 1 — Canvas MVP:** graph bisa diedit, cache per node/scene,
  gate naskah dan suara, template 06/07/08 sebagai graph jadi.
- **Fase 2 — Visual AI:** node generate gambar per scene, karakter
  konsisten lewat referensi, galeri aset.
- **Fase 3 — Ekosistem:** ekspor/impor workflow, template komunitas,
  adapter provider tambahan, node musik/SFX.

## 13. Keputusan terbuka untuk pemilik proyek

1. Nama produk final.
2. Backend Go atau Python (lihat dokumen arsitektur untuk perbandingan).
3. Canvas dibangun sendiri (React Flow) atau menumpang framework node
   yang sudah ada.
4. Apakah fase 0 cukup form sederhana, atau langsung canvas sejak awal.

## 14. Referensi eksternal (2026-12-22)

Pemilik proyek menambahkan tiga repo referensi — mutonby/openshorts,
Anil-matcha/AI-Youtube-Shorts-Generator, atharv01h/Stickman-Studio —
dengan arah produk multi-fungsi: modul Create, Clip, Animate, dan
Publish di atas fondasi graph yang sama, ditambah permukaan API/MCP.
Pemetaan lengkap dan urutan fasenya ada di `REFERENCES.md`. Arah ini
memperluas tujuan akhir, bukan MVP: Fase 0–1 tetap modul Create satu
jalur vertikal.
