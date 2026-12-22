# Roadmap ShortFlow — Rencana per Fase

Prinsip: setiap fase berhenti di video nyata yang bisa ditonton dan
dinilai, bukan di fitur yang baru terlihat bagus di daftar. Fase
berikutnya tidak dimulai sebelum kriteria keluar fase ini lolos.
Estimasi adalah urutan dan ukuran pekerjaan, bukan janji tanggal.

## Fase 0 — Bukti jalur (modul Create, tanpa canvas)

Tujuan: membuktikan satu jalur utuh topik → MP4 dengan suara yang
tidak robot, memakai fondasi yang nanti dipakai canvas.

Pekerjaan:

1. Backend Go minimal: satu binary, SQLite, folder project,
   penyimpanan aset per hash konten.
2. Model scene dan executor graph tetap (pipeline hardcode dulu,
   bentuk datanya sama dengan graph nanti).
3. Adapter Gemini: naskah sarcastic/clickbait + humanizer pass,
   pecah scene, intonasi per scene → style prompt/tag TTS.
4. Node suara: Gemini TTS per scene; rekaman manusia sebagai sumber
   alternatif.
5. Caption kinetik dari durasi audio asli per scene.
6. Renderer 2.5D yang sudah ada dipindah ke `workers/render2d`,
   dipanggil backend sebagai subprocess.
7. Cache per node/scene dengan hash input; log run menunjukkan mana
   yang cache dan mana yang generate.
8. UI form sederhana: topik, template, tombol jalan, pratinjau
   naskah/audio/video, edit teks scene, jalan ulang.
9. QC otomatis: durasi, loudness, true peak, contact sheet.

Kriteria keluar:

- [x] Satu video 45–60 detik selesai dari topik sampai export tanpa
      menyentuh alat lain di tengah.
- [ ] Suara dinilai pemilik proyek tidak robot dibanding TTS datar.
- [x] Edit satu scene lalu jalan ulang terbukti tidak generate ulang
      scene lain (log cache).
- [x] Biaya jalur default Rp0, tidak ada panggilan berbayar.

Di luar fase ini: canvas, gambar AI, modul Clip/Animate/Publish.

## Fase 1 — Canvas node dan template

Tujuan: pipeline Fase 0 menjadi graph yang bisa disusun dan diedit
sendiri, dengan template sebagai graph jadi.

Pekerjaan:

1. Frontend React + React Flow: tambah/hapus/sambung node, validasi
   tipe port, simpan posisi, minimap.
2. Executor graph umum menggantikan pipeline hardcode: urutan
   topologis, fan-out per scene, status live via SSE, batalkan run,
   lanjut dari titik gagal.
3. Gate manusia di UI: naskah, suara (dan visual nanti) berhenti
   menunggu persetujuan; setujui/edit/generate ulang dengan
   instruksi; riwayat versi.
4. Panel scene: daftar scene, emosi per scene, pratinjau per scene.
5. Template 06/07/08 dari koleksi rea-video-template menjadi graph
   jadi yang bisa dipilih; variabel template bisa diubah pengguna.
6. Ekspor/impor workflow JSON (tanpa kredensial).
7. Pengaturan provider: tambah API key (tersimpan terenkripsi lokal),
   pilih model, estimasi biaya sebelum run, batas biaya per run.

Kriteria keluar (terverifikasi 2026-12-22 via API/server lokal):

- [x] Pengguna menyusun graph sendiri dari node kosong sampai render
      (uji `topic>voice>render>qc`, plus tolak siklus HTTP 400).
- [x] Template bawaan menghasilkan video tanpa menyentuh canvas
      (`06-editorial` diterapkan lalu di-run setelah gate disetujui).
- [x] Gate bekerja: graph berhenti, edit manual dihormati, generate
      ulang hanya menyentuh scene yang dipilih (`sc_01`/`sc_03` cached,
      `sc_02` regenerated).
- [x] Workflow diekspor, diimpor di project baru, jalan identik
      (JSON graph & urutan topologis identik).

Catatan: beberapa butir pekerjaan tambahan di Fase 1 (SSE live, batal
run, penyimpanan API key terenkripsi di UI) belum dikerjakan dan tidak
diklaim selesai.

## Fase 2 — Visual AI dan style pack

Tujuan: scene tidak lagi hanya animasi kode; gambar AI masuk sebagai
node visual dengan konsistensi karakter.

Pekerjaan:

1. Node Visual: prompt gambar per scene dari naskah + gaya template,
   generate via Gemini Image, upload manual, atau render kode.
2. Referensi karakter/gaya yang dibawa antar scene supaya tokoh dan
   palet konsisten.
3. Galeri aset per project; aset bisa dipakai ulang antar scene dan
   antar project.
4. Style pack dari katalog ZIP menjadi template: editorial (sudah
   terbukti), paint explainer, minutephysics, parallax, dan gaya
   lain yang lolos uji render lokal satu per satu.
5. Node Skor Hook: kerangka viralitas transparan menilai naskah
   sebelum render (hook, puncak emosi, revelation, quotable).
6. Musik/SFX: trek latar dengan ducking otomatis, SFX per transisi.

Kriteria keluar:

- [ ] Satu video dengan visual gambar AI konsisten antar scene.
- [ ] Minimal tiga style pack menghasilkan video utuh.
- [ ] Skor Hook memberi alasan yang bisa ditindaklanjuti, bukan
      angka kosong.

## Fase 3 — Modul Clip

Tujuan: video panjang menjadi klip vertikal, pola mode lokal
AI-Youtube-Shorts-Generator dulu, reframe canggih openshorts menyusul.

Pekerjaan:

1. Node Sumber Video: file lokal atau URL, unduhan ter-cache.
2. Node Transkrip: faster-whisper lokal, timestamp per kata, cache
   transkrip.
3. Node Momen Viral: LLM menilai highlight dengan kerangka yang bisa
   diedit, skor + hook + alasan, dedupe tumpang tindih.
4. Node Reframe 9:16: crop tengah, face tracking, split dua
   pembicara, mode screencast.
5. Caption bakar dari transkrip, hook overlay, editor klip berbasis
   transkrip (klik kata untuk cut).

Kriteria keluar:

- [ ] Video panjang 30 menit menjadi 3–5 klip 9:16 bercaption tanpa
      edit manual.
- [ ] Hanya panggilan LLM yang keluar mesin; sisanya lokal.

## Fase 4 — Animate offline, Publish, API/MCP

Tujuan: jalur tanpa cloud sama sekali, dan workflow bisa dipanggil
agent.

Pekerjaan:

1. Animate: karakter stickman/2.5D dengan scene graph, lip-sync
   envelope audio, style pack, anti-repetisi visual (sidik jari
   komposisi + perceptual hash).
2. LLM lokal dan TTS lokal sebagai adapter (mis. GGUF kecil,
   Kokoro/Piper/CosyVoice) untuk mode offline penuh.
3. Publish: judul, thumbnail, caption posting, hashtag; jadwal
   posting bila platform mengizinkan tanpa biaya.
4. API REST + MCP server: jalankan workflow, cek status, ambil hasil
   dari agent lain.
5. Dokumentasi pengguna dan contoh workflow untuk publik.

Kriteria keluar:

- [ ] Satu video selesai 100% offline di PC pengguna.
- [ ] Agent eksternal menjalankan workflow lewat MCP dan menerima
      MP4 jadi.
- [ ] Pengguna baru bisa mengikuti README sampai video pertama tanpa
      bertanya.

## Yang sengaja tidak masuk roadmap

- Marketplace template dan billing (model cloud dipikir belakangan,
  setelah produk terbukti dipakai).
- Generate video AI penuh per shot sebagai jalur utama.
- Editor timeline bebas ala Premiere.
- Aplikasi mobile native.
