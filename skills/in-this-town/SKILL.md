---
name: shortflow-in-this-town
description: Buat Shorts cerita karakter balok ala klip Roblox viral memakai ShortFlow MCP, mengikuti pola In This Town.
---

# ShortFlow × In This Town

Credit: pola cerita dan skill aslinya karya **davidalfasunarna** —
https://github.com/davidalfasunarna/roblox-in-this-town-animation-skills
File ini adapter buatan ShortFlow, bukan salinan skill tersebut.
Untuk panduan produksi lengkapnya, pasang skill asli dari repo di atas.

## Pola cerita

1. Hook situasi kota: "Di kota ini, setiap X menghasilkan Y."
2. Eskalasi angka yang terlihat di layar, berubah per beat.
3. Twist kecil yang membalik logika angka itu.
4. Punchline pendek, loop-friendly.

## Cara jalan lewat ShortFlow MCP

1. `list_packs` — pastikan `in-this-town` + `roblox-blocky` ada.
2. `create_project` — topik, scene per beat (emosi per scene),
   `stylePack: "in-this-town"`, `characterPack: "roblox-blocky"`.
3. `upload_voice` per scene (WAV base64) atau biarkan provider TTS.
4. `approve_gate` setelah manusia memeriksa naskah.
5. `run_project` — render + QC, ambil `videoPath`.
