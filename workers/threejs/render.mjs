// Three.js worker: manifest -> MP4. Frames captured from headless
// Chrome (system or Remotion's shell), audio muxed + loudnormed.
import fs from "node:fs";
import os from "node:os";
import path from "node:path";
import { execFileSync, spawnSync } from "node:child_process";
import { fileURLToPath } from "node:url";
import puppeteer from "puppeteer-core";
import { build } from "esbuild";

const here = path.dirname(fileURLToPath(import.meta.url));
const [manifestPath, outputPath] = process.argv.slice(2);
if (!manifestPath || !outputPath) { console.error("Usage: node render.mjs <manifest> <out.mp4>"); process.exit(2); }
const manifest = JSON.parse(fs.readFileSync(manifestPath, "utf8"));
const scenes = manifest.scenes || [];
const FPS = 30;
const total = scenes.reduce((a, s) => a + (Number(s.duration) || 1.5) + (s.pauseMs ?? 200) / 1000, 0);
const frames = Math.max(30, Math.round(total * FPS));

const tmp = fs.mkdtempSync(path.join(os.tmpdir(), "sf-three-"));
await build({ entryPoints: [path.join(here, "src/scene.ts")], bundle: true,
  outfile: path.join(tmp, "scene.js"), format: "iife" });
const html = `<!doctype html><meta charset=utf8><style>body{margin:0;overflow:hidden;background:#10182e}</style><body>
<script>window.__scenes=${JSON.stringify(scenes)};window.__topic=${JSON.stringify(manifest.topic || "ShortFlow")};</script>
<script src="scene.js"></script>`;
fs.writeFileSync(path.join(tmp, "index.html"), html);

function chromePath() {
  const cands = [process.env.SHORTFLOW_CHROME, "/usr/bin/google-chrome", "/usr/bin/chromium"];
  const shellRoot = path.join(here, "..", "..", ".remotion", "chrome-headless-shell");
  if (fs.existsSync(shellRoot)) for (const v of fs.readdirSync(shellRoot))
    cands.push(path.join(shellRoot, v, "linux64", "chrome-headless-shell-linux64", "chrome-headless-shell"));
  return cands.find((c) => c && fs.existsSync(c));
}
const exe = chromePath();
if (!exe) { console.error("Chrome tidak ditemukan; set SHORTFLOW_CHROME"); process.exit(3); }
const browser = await puppeteer.launch({ executablePath: exe,
  args: ["--no-sandbox", "--disable-gpu-sandbox", "--use-angle=swiftshader", "--enable-unsafe-swiftshader"] });
const page = await browser.newPage();
await page.setViewport({ width: 1080, height: 1920 });
await page.goto("file://" + path.join(tmp, "index.html"));
await page.waitForFunction("typeof window.__render === 'function'");
for (let f = 0; f < frames; f++) {
  await page.evaluate((t) => window.__render(t), f / FPS);
  await page.screenshot({ path: path.join(tmp, `f${String(f).padStart(5, "0")}.png`) });
}
await browser.close();

// concat scene audio with pauses, then mux + loudnorm like render2d
const list = [];
scenes.forEach((s, i) => {
  if (s.audio && fs.existsSync(s.audio)) list.push(`file '${path.resolve(s.audio)}'`);
  const pause = (s.pauseMs ?? 200) / 1000;
  if (pause > 0.01) {
    const sil = path.join(tmp, `sil${i}.wav`);
    execFileSync("ffmpeg", ["-v", "error", "-y", "-f", "lavfi", "-i",
      "anullsrc=r=24000:cl=mono", "-t", String(pause), sil]);
    list.push(`file '${sil}'`);
  }
});
fs.writeFileSync(path.join(tmp, "list.txt"), list.join("\n"));
const args = ["-v", "error", "-y", "-framerate", String(FPS), "-i", path.join(tmp, "f%05d.png")];
if (list.length) args.push("-f", "concat", "-safe", "0", "-i", path.join(tmp, "list.txt"));
args.push("-c:v", "libx264", "-pix_fmt", "yuv420p", "-r", String(FPS));
if (list.length) args.push("-af", "loudnorm=I=-15:TP=-1", "-c:a", "aac", "-shortest");
args.push(outputPath);
const r = spawnSync("ffmpeg", args, { stdio: "inherit" });
fs.rmSync(tmp, { recursive: true, force: true });
process.exit(r.status ?? 1);
