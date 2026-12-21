---
name: shortflow-vox_style_explainer
description: Buat Shorts gaya Vox Style Explainer memakai ShortFlow MCP dengan style pack vox_style_explainer.
---

# ShortFlow × Vox Style Explainer

Credit: skill gaya aslinya dari katalog **Viral Shorts Toolkit**
karya Azou (paket ZIP yang diterima pemilik repo ini). File ini
adapter buatan ShortFlow, bukan salinan skill tersebut. Skill asli
merujuk repo pendukung: JuneYaooo/rea-video,
CloudAI-X/threejs-skills, AustinZ21/cinematic-skills,
bradautomates/claude-video.

## Cara jalan lewat ShortFlow MCP

1. `list_packs` — cek style pack `vox_style_explainer` dan status siapnya.
2. `create_project` — topik, scene per beat dengan emosi,
   `stylePack: "vox_style_explainer"`, character pack sesuai gaya.
3. `upload_voice` per scene, atau provider TTS bila terpasang.
4. `approve_gate` setelah manusia memeriksa naskah.
5. `run_project` — render + QC, ambil `videoPath`.

Naskah tetap sarcastic/clickbait Bahasa Indonesia kecuali topik
meminta lain. Gaya visual mengikuti pack; jangan meniru identitas
channel aslinya, pakai sebagai referensi pola saja.
