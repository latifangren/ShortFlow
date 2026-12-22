# Worker whisper (opsional)

Timestamp per kata dari audio scene, supaya highlight caption Remotion
mengikuti pengucapan nyata, bukan interpolasi linear.

Aktifkan dengan `SHORTFLOW_WHISPER=1` saat menjalankan ShortFlow.
Butuh `pip install faster-whisper` di mesin yang sama (PC pemilik:
GPU GTX 1660 Ti cukup untuk model `small`/`medium`).
`SHORTFLOW_WHISPER_MODEL` dan `SHORTFLOW_WHISPER_LANG` (default `id`)
mengatur model dan bahasa.

Hasil per scene disimpan di project (`scene.words`), jadi render ulang
tidak mentranskrip lagi. Agent juga bisa mengisi lewat MCP `set_words`.
Tanpa worker ini, caption tetap jalan dengan interpolasi linear.
