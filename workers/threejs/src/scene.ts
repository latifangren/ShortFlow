// Blocky 3D town: original boxes, no game assets. One persistent
// character + coin; emotion drives pose, camera punches in per scene.
import * as THREE from "three";

type SceneIn = { text: string; emotion: string; duration: number; pauseMs?: number };
declare global { interface Window { __render: (t: number) => void; __scenes: SceneIn[]; __topic: string } }

const W = 1080, H = 1920;
const renderer = new THREE.WebGLRenderer({ antialias: true, preserveDrawingBuffer: true });
renderer.setSize(W, H);
renderer.shadowMap.enabled = true;
document.body.appendChild(renderer.domElement);
const scene = new THREE.Scene();
scene.background = new THREE.Color(0x10182e);
scene.fog = new THREE.Fog(0x10182e, 18, 42);
const camera = new THREE.PerspectiveCamera(42, W / H, 0.1, 100);

scene.add(new THREE.HemisphereLight(0xcfe4ff, 0x22304d, 1.15));
const sun = new THREE.DirectionalLight(0xffffff, 2.2);
sun.position.set(6, 12, 8); sun.castShadow = true; scene.add(sun);

const mat = (c: number) => new THREE.MeshStandardMaterial({ color: c, roughness: 0.85 });
const box = (w: number, h: number, d: number, c: number, x = 0, y = 0, z = 0) => {
  const m = new THREE.Mesh(new THREE.BoxGeometry(w, h, d), mat(c));
  m.position.set(x, y, z); m.castShadow = true; m.receiveShadow = true; return m;
};

// Ground + blocky town
const ground = box(40, 0.4, 40, 0x2e7d4f, 0, -0.2, 0); scene.add(ground);
const palette = [0x3b5bdb, 0xe8590c, 0x2f9e44, 0x9775fa, 0xf08c00, 0x1098ad];
for (let i = 0; i < 14; i++) {
  const h = 2.5 + ((i * 37) % 5);
  const x = -11 + (i % 7) * 3.6, z = i < 7 ? -9 : -13;
  scene.add(box(2.6, h, 2.6, palette[i % palette.length], x, h / 2, z));
  scene.add(box(2.9, 0.35, 2.9, 0x212b45, x, h + 0.18, z));
}

// Character: yellow blocky head/arms, blue torso, green legs
const hero = new THREE.Group();
const legL = box(0.55, 1.1, 0.55, 0x37b24d, -0.32, 0.55, 0);
const legR = box(0.55, 1.1, 0.55, 0x37b24d, 0.32, 0.55, 0);
const torso = box(1.35, 1.35, 0.7, 0x1971c2, 0, 1.78, 0);
const head = box(1.05, 0.95, 0.95, 0xf7d154, 0, 2.95, 0);
const hair = box(1.12, 0.28, 1.0, 0x1b1e28, 0, 3.5, 0);
const armL = new THREE.Group(); armL.position.set(-0.85, 2.35, 0);
armL.add(box(0.45, 1.25, 0.45, 0xf7d154, 0, -0.55, 0));
const armR = new THREE.Group(); armR.position.set(0.85, 2.35, 0);
armR.add(box(0.45, 1.25, 0.45, 0xf7d154, 0, -0.55, 0));
// face: eyes + mouth as thin boxes on head front
const eyeL = box(0.13, 0.22, 0.05, 0x14161d, -0.24, 3.02, 0.49);
const eyeR = box(0.13, 0.22, 0.05, 0x14161d, 0.24, 3.02, 0.49);
const mouth = box(0.42, 0.09, 0.05, 0x14161d, 0, 2.68, 0.49);
hero.add(legL, legR, torso, head, hair, armL, armR, eyeL, eyeR, mouth);
scene.add(hero);

// Coin
const coin = new THREE.Mesh(
  new THREE.CylinderGeometry(0.85, 0.85, 0.18, 40),
  new THREE.MeshStandardMaterial({ color: 0xf5c542, metalness: 0.75, roughness: 0.25 }));
coin.rotation.x = Math.PI / 2; coin.castShadow = true; scene.add(coin);

// Caption overlay (DOM, captured with the frame)
const cap = document.createElement("div");
cap.style.cssText = "position:fixed;left:60px;right:60px;bottom:190px;text-align:center;" +
  "font:900 64px system-ui,sans-serif;color:#fff;text-shadow:0 4px 24px #000;line-height:1.15";
document.body.appendChild(cap);
const pill = document.createElement("div");
pill.style.cssText = "position:fixed;top:90px;left:60px;font:800 38px system-ui,sans-serif;" +
  "color:#0b0f1c;background:#f5c542;border-radius:999px;padding:14px 30px";
pill.textContent = window.__topic || "ShortFlow";
document.body.appendChild(pill);

const scenes = window.__scenes;
const starts: number[] = []; let acc = 0;
for (const s of scenes) { starts.push(acc); acc += s.duration + (s.pauseMs ?? 200) / 1000; }

window.__render = (t: number) => {
  let idx = 0;
  for (let i = 0; i < scenes.length; i++) if (t >= starts[i]) idx = i;
  const sc = scenes[idx], lt = t - starts[idx];
  const emo = sc.emotion;
  const jump = Math.abs(Math.sin(t * 3.4));
  hero.position.y = jump * (emo === "excited" ? 0.85 : 0.4);
  hero.rotation.y = Math.sin(t * 0.9) * 0.22;
  legL.rotation.x = Math.sin(t * 6.8) * 0.5;
  legR.rotation.x = -Math.sin(t * 6.8) * 0.5;
  armR.rotation.z = emo === "excited" ? -2.6 + Math.sin(t * 9) * 0.35
    : (emo === "mocking" || emo === "challenging" || emo === "dismissive") ? -1.45 : -0.25;
  armL.rotation.z = emo === "warning" ? 2.4 : 0.25 + Math.sin(t * 3.4) * 0.15;
  mouth.scale.y = 1 + Math.abs(Math.sin(t * 11)) * (lt < sc.duration ? 2.6 : 0.2);
  coin.position.set(2.1, 1.5 + Math.abs(Math.sin(t * 3.4 + 0.6)) * 1.5, 0.4);
  coin.rotation.z = t * 2.4;
  const punch = 1 - Math.min(1, lt * 3) * 0.16;
  camera.position.set(Math.sin(t * 0.35) * 1.6, 3.1, 10.5 * punch);
  camera.lookAt(0.4, 1.9, 0);
  const words = sc.text.split(/\s+/);
  const active = Math.min(words.length - 1, Math.floor((lt / Math.max(sc.duration, 0.1)) * words.length));
  cap.innerHTML = words.map((w, i) =>
    i === active ? `<span style="background:#f5c542;color:#0b0f1c;border-radius:14px;padding:0 14px">${w}</span>` : w
  ).join(" ");
  renderer.render(scene, camera);
};
