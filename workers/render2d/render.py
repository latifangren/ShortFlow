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


def draw_character(d, cx, ground, t, emotion, accent):
    """Layered vector character: bobbing walk, acting arm, expression
    follows scene emotion. Ported from the sarcastic animation test."""
    bob = int(abs(math.sin(t * 5)) * 22)
    hip_y = ground - 330 - bob
    # legs (walk swing)
    swing = int(math.sin(t * 5) * 46)
    for sgn, sw in ((1, swing), (-1, -swing)):
        d.line([(cx + sgn * 52, hip_y), (cx + sgn * 62 + sw, ground - 120),
                (cx + sgn * 66 + sw, ground)], fill=(38, 44, 66), width=54)
        d.ellipse([cx + sgn * 66 + sw - 52, ground - 26,
                   cx + sgn * 66 + sw + 52, ground + 8], fill=(240, 240, 240))
    # hoodie body
    d.rounded_rectangle([cx - 150, hip_y - 330, cx + 150, hip_y + 60], 70,
                        fill=(52, 64, 110))
    d.rounded_rectangle([cx - 92, hip_y - 120, cx + 92, hip_y + 30], 30,
                        fill=(42, 52, 92))
    # left arm down, right arm acting (point / wave by emotion)
    d.line([(cx - 140, hip_y - 270), (cx - 215, hip_y - 40)],
           fill=(52, 64, 110), width=52)
    d.ellipse([cx - 245, hip_y - 70, cx - 185, hip_y - 10], fill=(255, 214, 178))
    if emotion in ("mocking", "challenging", "dismissive"):
        hx, hy = cx + 300, hip_y - 300 + int(math.sin(t * 7) * 16)
    elif emotion == "excited":
        hx, hy = cx + 240, hip_y - 470 + int(math.sin(t * 10) * 34)
    else:
        hx, hy = cx + 225, hip_y - 180
    d.line([(cx + 140, hip_y - 270), (hx, hy)], fill=(52, 64, 110), width=52)
    d.ellipse([hx - 32, hy - 32, hx + 32, hy + 32], fill=(255, 214, 178))
    # head
    hy0 = hip_y - 640
    d.ellipse([cx - 135, hy0, cx + 135, hy0 + 270], fill=(255, 214, 178))
    # spiky hair
    for i in range(7):
        x = cx - 130 + i * 44
        d.polygon([(x, hy0 + 78), (x + 26, hy0 - 58 - (i % 3) * 22),
                   (x + 52, hy0 + 78)], fill=(24, 24, 34))
    d.pieslice([cx - 140, hy0 - 26, cx + 140, hy0 + 150], 180, 360,
               fill=(24, 24, 34))
    # eyes + brows by emotion
    ey = hy0 + 148
    for sgn in (-1, 1):
        ex = cx + sgn * 56
        d.ellipse([ex - 15, ey - 20, ex + 15, ey + 20], fill=(20, 20, 28))
        if emotion in ("mocking", "challenging", "warning"):
            d.line([(ex - 34, ey - 52 + (10 if sgn < 0 else -6)),
                    (ex + 34, ey - 40 + (-6 if sgn < 0 else 10))],
                   fill=(24, 24, 34), width=13)
        elif emotion == "excited":
            d.arc([ex - 34, ey - 66, ex + 34, ey - 6], 200, 340,
                  fill=(24, 24, 34), width=11)
    # mouth: talking flap, grin for mocking, flat for dismissive
    flap = int(abs(math.sin(t * 9)) * 26)
    my = hy0 + 216
    if emotion == "dismissive":
        d.line([(cx - 42, my), (cx + 42, my - 8)], fill=(120, 60, 50), width=11)
    elif emotion in ("mocking", "excited"):
        d.pieslice([cx - 58, my - 26, cx + 58, my + 44 + flap], 0, 180,
                   fill=(120, 60, 50))
        d.rectangle([cx - 58, my - 4, cx + 58, my + 12], fill=(255, 255, 255))
    else:
        d.ellipse([cx - 30, my - 8, cx + 30, my + 16 + flap],
                  fill=(120, 60, 50))
    # accent scarf tag
    d.rounded_rectangle([cx - 70, hip_y - 372, cx + 70, hip_y - 322], 24,
                        fill=accent)


def draw_blocky(d, cx, ground, t, emotion, accent):
    """Roblox-style blocky character: box torso/head/limbs, face decal."""
    bob = int(abs(math.sin(t * 5)) * 18)
    hip = ground - 300 - bob
    swing = int(math.sin(t * 5) * 40)
    for sgn, sw in ((1, swing), (-1, -swing)):
        d.rounded_rectangle([cx + sgn * 78 - 42 + sw, hip, cx + sgn * 78 + 42 + sw, ground], 14, fill=(70, 160, 70))
    d.rounded_rectangle([cx - 165, hip - 320, cx + 165, hip + 10], 18, fill=(40, 110, 200))
    d.rounded_rectangle([cx - 165, hip - 320, cx + 165, hip - 250], 18, fill=accent)
    if emotion in ("mocking", "challenging", "dismissive"):
        hx, hy = cx + 330, hip - 300 + int(math.sin(t * 7) * 14)
    elif emotion == "excited":
        hx, hy = cx + 270, hip - 470 + int(math.sin(t * 10) * 30)
    else:
        hx, hy = cx + 250, hip - 160
    d.line([(cx + 160, hip - 280), (hx, hy)], fill=(245, 205, 48), width=64)
    d.line([(cx - 160, hip - 280), (cx - 235, hip - 30)], fill=(245, 205, 48), width=64)
    hy0 = hip - 610
    d.rounded_rectangle([cx - 140, hy0, cx + 140, hy0 + 270], 34, fill=(245, 205, 48))
    for i in range(5):
        x = cx - 140 + i * 58
        d.rectangle([x, hy0 - 44 - (i % 2) * 26, x + 52, hy0 + 30], fill=(30, 30, 40))
    ey = hy0 + 120
    for sgn in (-1, 1):
        ex = cx + sgn * 58
        d.ellipse([ex - 16, ey - 24, ex + 16, ey + 24], fill=(20, 20, 28))
    flap = int(abs(math.sin(t * 9)) * 22)
    my = hy0 + 196
    if emotion == "dismissive":
        d.line([(cx - 46, my), (cx + 46, my - 10)], fill=(90, 50, 20), width=12)
    else:
        d.pieslice([cx - 62, my - 30, cx + 62, my + 46 + flap], 0, 180, fill=(90, 50, 20))
        d.rectangle([cx - 62, my - 4, cx + 62, my + 12], fill=(255, 255, 255))


def draw_scene(topic, scene, idx, total, t, dur, settings=None):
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
    label_topic = topic.upper()
    size = 40
    while size > 22 and d.textlength(label_topic, font=font(size)) > W - 180:
        size -= 2
    d.text((W // 2, 120), label_topic, font=font(size), fill=(255, 255, 255),
           anchor="mm")
    # scene card with pop-in
    pop = min(1.0, t / 0.25)
    ease = 1 - (1 - pop) ** 3
    cw, ch = int(560 * (0.85 + 0.15 * ease)), 620
    x0, y0 = W - cw - 56, 300
    d.rounded_rectangle([x0, y0, x0 + cw, y0 + ch], 36, fill=CARD, outline=accent, width=6)
    d.text((x0 + cw // 2, y0 + 80), f"SCENE {idx + 1}/{total}", font=font(44),
           fill=accent, anchor="mm")
    # bouncing marker
    bob = int(math.sin(t * 6) * 18)
    d.ellipse([x0 + cw // 2 - 90, y0 + 190 + bob, x0 + cw // 2 + 90, y0 + 370 + bob],
              fill=accent)
    d.text((x0 + cw // 2, y0 + 280 + bob), "!", font=font(110), fill=(13, 17, 23),
           anchor="mm")
    label = (scene.get("emotion") or "scene").upper()
    d.text((x0 + cw // 2, y0 + 480), label, font=font(52), fill=(255, 255, 255),
           anchor="mm")
    pack = (settings or {}).get("characterPack", "hoodie-2.5d")
    if pack == "roblox-blocky":
        draw_blocky(d, 300, 1240, t, scene.get("emotion", ""), accent)
    elif pack != "none":
        draw_character(d, 300, 1240, t, scene.get("emotion", ""), accent)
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
                               fi / FPS, dur, manifest.get("settings"))
            proc.stdin.write(frame.tobytes())
    proc.stdin.close()
    proc.wait()
    if proc.returncode != 0:
        sys.exit(proc.returncode)


if __name__ == "__main__":
    main()
