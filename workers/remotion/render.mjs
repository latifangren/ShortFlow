import fs from "node:fs";
import http from "node:http";
import path from "node:path";
import { fileURLToPath } from "node:url";
import { bundle } from "@remotion/bundler";
import { renderMedia, selectComposition } from "@remotion/renderer";

const __filename = fileURLToPath(import.meta.url);
const __dirname = path.dirname(__filename);

function detectBrowserExecutable() {
  const fromEnv = process.env.REMOTION_BROWSER_EXECUTABLE?.trim();
  if (fromEnv && fs.existsSync(fromEnv)) return fromEnv;
  const candidates = [
    "/usr/bin/google-chrome",
    "/usr/bin/chromium",
    "/usr/bin/chromium-browser",
    "C:\\Program Files\\Google\\Chrome\\Application\\chrome.exe",
    "C:\\Program Files (x86)\\Google\\Chrome\\Application\\chrome.exe",
  ];
  for (const c of candidates) {
    if (fs.existsSync(c)) return c;
  }
  return undefined;
}

function contentTypeFor(filePath) {
  const ext = path.extname(filePath).toLowerCase();
  if (ext === ".wav") return "audio/wav";
  if (ext === ".mp3") return "audio/mpeg";
  if (ext === ".m4a" || ext === ".aac") return "audio/aac";
  if (ext === ".ogg") return "audio/ogg";
  if (ext === ".png") return "image/png";
  if (ext === ".jpg" || ext === ".jpeg") return "image/jpeg";
  return "application/octet-stream";
}

function startAudioServer(files) {
  return new Promise((resolve, reject) => {
    const server = http.createServer((req, res) => {
      const idx = Number((req.url || "").replace("/", "").split("?")[0]);
      const filePath = Number.isInteger(idx) ? files[idx] : undefined;
      if (!filePath || !fs.existsSync(filePath)) {
        res.writeHead(404);
        res.end("not found");
        return;
      }
      const stat = fs.statSync(filePath);
      res.writeHead(200, {
        "Content-Type": contentTypeFor(filePath),
        "Content-Length": stat.size,
        "Accept-Ranges": "bytes",
        "Access-Control-Allow-Origin": "*",
      });
      fs.createReadStream(filePath).pipe(res);
    });
    server.on("error", reject);
    server.listen(0, "127.0.0.1", () => {
      const addr = server.address();
      resolve({ server, port: addr.port });
    });
  });
}

async function main() {
  const [, , manifestPath, outputPath, extraFlag] = process.argv;
  if (!manifestPath || !outputPath) {
    console.error("Usage: node render.mjs <manifest.json> <output.mp4> [--frames=start-end]");
    process.exit(2);
  }

  const rawManifest = JSON.parse(fs.readFileSync(manifestPath, "utf8"));
  const audioFiles = [];
  const scenes = (rawManifest.scenes || []).map((sc, i) => {
    const next = {
      id: sc.id || `sc_${String(i + 1).padStart(2, "0")}`,
      text: sc.text || "",
      emotion: sc.emotion || "mocking",
      tempo: sc.tempo || "normal",
      duration: Number(sc.duration) || 0,
      pauseMs: Number.isFinite(Number(sc.pauseMs)) ? Number(sc.pauseMs) : 200,
      words: Array.isArray(sc.words) ? sc.words : undefined,
    };
    if (sc.audio && fs.existsSync(sc.audio) && fs.statSync(sc.audio).isFile()) {
      const idx = audioFiles.length;
      audioFiles.push(path.resolve(sc.audio));
      next.audioSrc = `__AUDIO_${idx}__`;
    }
    if (sc.image && fs.existsSync(sc.image) && fs.statSync(sc.image).isFile()) {
      const idx = audioFiles.length;
      audioFiles.push(path.resolve(sc.image));
      next.imageSrc = `__AUDIO_${idx}__`;
    }
    return next;
  });

  const { server, port } = await startAudioServer(audioFiles);
  let bundleLocation;

  try {
    const resolvedScenes = scenes.map((sc) => {
      const resolve = (v) =>
        v && v.startsWith("__AUDIO_")
          ? `http://127.0.0.1:${port}/${v.replace("__AUDIO_", "").replace("__", "")}`
          : v;
      return { ...sc, audioSrc: resolve(sc.audioSrc), imageSrc: resolve(sc.imageSrc) };
    });

    const inputProps = {
      topic: rawManifest.topic || "ShortFlow",
      scenes: resolvedScenes,
      settings: rawManifest.settings || {},
    };

    const entryPoint = path.join(__dirname, "src", "index.ts");
    bundleLocation = await bundle({
      entryPoint,
      onProgress: () => {},
    });

    const browserExecutable = detectBrowserExecutable();
    const composition = await selectComposition({
      serveUrl: bundleLocation,
      id: "EditorialMotion",
      inputProps,
      browserExecutable,
    });

    let frameRange = undefined;
    if (extraFlag && extraFlag.startsWith("--frames=")) {
      const [s, e] = extraFlag.slice("--frames=".length).split("-").map(Number);
      if (Number.isInteger(s) && Number.isInteger(e) && e >= s) {
        frameRange = [s, e];
      }
    }

    fs.mkdirSync(path.dirname(path.resolve(outputPath)), { recursive: true });

    const useNvenc = process.env.SHORTFLOW_ENCODER === "nvenc";
    await renderMedia({
      composition,
      serveUrl: bundleLocation,
      codec: "h264",
      outputLocation: path.resolve(outputPath),
      inputProps,
      browserExecutable,
      frameRange,
      hardwareAcceleration: useNvenc ? "if-possible" : "disable",
      pixelFormat: "yuv420p",
    });

    console.log(
      JSON.stringify({
        ok: true,
        output: path.resolve(outputPath),
        frames: frameRange ? frameRange[1] - frameRange[0] + 1 : composition.durationInFrames,
        width: composition.width,
        height: composition.height,
        fps: composition.fps,
      })
    );
  } finally {
    server.close();
    if (bundleLocation && fs.existsSync(bundleLocation)) {
      fs.rmSync(bundleLocation, { recursive: true, force: true });
    }
  }
}

main().catch((err) => {
  console.error(err?.stack || String(err));
  process.exit(1);
});
