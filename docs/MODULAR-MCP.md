# ShortFlow Modular + MCP

ShortFlow bukan satu renderer dengan satu karakter. Ia software
workflow yang dikendalikan manusia lewat canvas, dan AI agent lewat
MCP, seperti agent mengendalikan Blender lewat plugin-nya.

## Tiga sumbu modular

1. **Style pack** — tema visual keseluruhan. Katalog awal dari ZIP
   Viral Shorts Toolkit (12 skill): 3d-map, all-answers, cgp-grey,
   engineered-3d, fern-3d, minutephysics, paint, rick-clips,
   roblox-3d, vox, zackd, zelva-parallax. Tiap skill di ZIP merujuk
   repo pendukung yang sama: JuneYaooo/rea-video (bedah video),
   CloudAI-X/threejs-skills, AustinZ21/cinematic-skills,
   bradautomates/claude-video, anthropics webapp-testing.
2. **Character pack** — tokoh yang berakting: hoodie-2.5d (sekarang),
   roblox-blocky, stickman, editorial (tanpa tokoh).
3. **Renderer plugin** — mesin gambar: render2d (Python/Pillow,
   sekarang), threejs (WebGL headless, untuk roblox/3d), remotion,
   blender (subprocess). Plugin menerima manifest scene yang sama.

Project menyimpan pilihan ketiganya di `settings`; mengganti tema
tidak menyentuh naskah, scene, atau audio.

## MCP

`shortflow mcp -data <dir>` menjalankan MCP server stdio
(JSON-RPC 2.0). Tool yang diekspos:

- `list_packs`, `list_templates`, `list_projects`
- `create_project` (topik + scene + settings)
- `set_settings` (style/character/renderer)
- `apply_template`, `set_graph`, `approve_gate`
- `upload_voice` (audio WAV base64 per scene, bridge mode)
- `run_project`, `get_project`

Agent lain (Claude Code, OpenCode, Muse) bisa membuat video utuh
tanpa menyentuh UI, dan manusia tetap bisa membuka canvas yang sama
untuk memeriksa/mengoreksi. Gate persetujuan berlaku juga untuk
agent: run ditolak sebelum manusia menyetujui, kecuali project
memang diset tanpa gate.
