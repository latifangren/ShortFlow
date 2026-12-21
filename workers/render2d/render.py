#!/usr/bin/env python3
"""ShortFlow render worker (Fase 0).

Reads a scene manifest JSON, draws animated 1080x1920 scene cards with
kinetic captions (Python + Pillow), pipes frames to FFmpeg, and muxes
the per-scene audio. Scene duration comes from the audio, never guessed.
"""
import json
import math
import subprocess
import sys
import textwrap

from PIL import Image, ImageDraw, ImageFont

W, H, FPS = 1080, 1920, 30
BG = (13, 17, 23)
CARD = (22, 27, 34)
ACCENTS = {
    "mocking": (255, 193, 7),
    "challenging": (255, 87, 34),
    "dismissive": (158, 158, 158),
    "excited": (76, 175, 80),
}
DEFAULT_ACCENT = (33, 150, 243)


def font(size, bold=True):
    names = [
        "/usr/share/fonts/truetype/dejavu/DejaVuSans-Bold.ttf" if bold
        else "/usr/share/fonts/truetype/dejavu/DejaVuSans.ttf",
        "/usr/share/fonts/truetype/liberation/LiberationSans-Bold.ttf" if bold
        else "/usr/share/fonts/truetype/liberation/LiberationSans-Regular.ttf",
    ]
    for n in names:
        try:
            return ImageFont.truetype(n, size)
        except OSError:
            continue
    return ImageFont.load_default()


def draw_scene(topic, scene, idx, total, t, dur):
    img = Image.new("RGB", (W, H), BG)
    d = ImageDraw.Draw(img)
    accent = ACCENTS.get(scene.get("emotion", ""), DEFAULT_ACCENT)
    # scrolling grid
    off = int(t * 40) % 90
    for x in range(-90 + off, W, 90):
        d.line([(x, 0), (x, H)], fill=(24, 30, 40), width=2)
    for y in range(0, H, 90):
        d.line([(0, y), (W, y)], fill=(24, 30, 40), width=2)
    # topic pill
    d.rounded_rectangle([60, 70, W - 60, 170], 50, fill=CARD, outline=accent, width=4)
    d.text((W // 2, 120), topic[:42].upper(), font=font(40), fill=(255, 255, 255),
           anchor="mm")
    # scene card with pop-in
    pop = min(1.0, t / 0.25)
    ease = 1 - (1 - pop) ** 3
    cw, ch = int(880 * (0.85 + 0.15 * ease)), 760
    x0, y0 = (W - cw) // 2, 320
    d.rounded_rectangle([x0, y0, x0 + cw, y0 + ch], 36, fill=CARD, outline=accent, width=6)
    d.text((W // 2, y0 + 90), f"SCENE {idx + 1}/{total}", font=font(44),
           fill=accent, anchor="mm")
    # bouncing marker
    bob = int(math.sin(t * 6) * 18)
    d.ellipse([W // 2 - 90, y0 + 220 + bob, W // 2 + 90, y0 + 400 + bob],
              fill=accent)
    d.text((W // 2, y0 + 310 + bob), "!", font=font(110), fill=(13, 17, 23),
           anchor="mm")
    label = (scene.get("emotion") or "scene").upper()
    d.text((W // 2, y0 + 520), label, font=font(52), fill=(255, 255, 255),
           anchor="mm")
    # kinetic caption: words appear across the scene duration
    words = scene["text"].split()
    shown = max(1, int(len(words) * min(1.0, t / max(dur, 0.1))))
    caption = " ".join(words[:shown])
    lines = textwrap.wrap(caption, width=22)[:4]
    y = 1250
    for line in lines:
        d.rounded_rectangle([70, y - 8, W - 70, y + 92], 18, fill=(0, 0, 0))
        d.text((W // 2, y + 42), line, font=font(58), fill=(255, 255, 255),
               anchor="mm")
        y += 112
    # progress bar
    d.rectangle([0, H - 18, int(W * (idx + t / max(dur, 0.1)) / total), H],
                fill=accent)
    return img


def main():
    manifest_path, out_path = sys.argv[1], sys.argv[2]
    with open(manifest_path) as f:
        manifest = json.load(f)
    scenes = manifest["scenes"]
    # concatenated audio with per-scene pause
    inputs, filters = [], []
    for i, sc in enumerate(scenes):
        inputs += ["-i", sc["audio"]]
        pause = max(0, sc.get("pauseMs", 200)) / 1000
        filters.append(f"[{i}:a]apad=pad_dur={pause}[a{i}]")
    concat = "".join(f"[a{i}]" for i in range(len(scenes)))
    filters.append(f"{concat}concat=n={len(scenes)}:v=0:a=1,"
                   "loudnorm=I=-15:TP=-1[aout]")
    audio_path = out_path + ".m4a"
    subprocess.run(["ffmpeg", "-y", "-v", "error", *inputs,
                    "-filter_complex", ";".join(filters),
                    "-map", "[aout]", "-c:a", "aac", audio_path], check=True)

    proc = subprocess.Popen(
        ["ffmpeg", "-y", "-v", "error",
         "-f", "rawvideo", "-pix_fmt", "rgb24", "-s", f"{W}x{H}",
         "-r", str(FPS), "-i", "-", "-i", audio_path,
         "-c:v", "libx264", "-pix_fmt", "yuv420p", "-c:a", "aac",
         "-shortest", out_path],
        stdin=subprocess.PIPE)
    for idx, sc in enumerate(scenes):
        dur = sc["duration"] + max(0, sc.get("pauseMs", 200)) / 1000
        frames = max(1, int(dur * FPS))
        for fi in range(frames):
            frame = draw_scene(manifest["topic"], sc, idx, len(scenes),
                               fi / FPS, dur)
            proc.stdin.write(frame.tobytes())
    proc.stdin.close()
    proc.wait()
    if proc.returncode != 0:
        sys.exit(proc.returncode)


if __name__ == "__main__":
    main()
