#!/usr/bin/env python3
"""Per-word timings for one scene audio via faster-whisper (optional).

Usage: words.py <audio.wav>  ->  JSON [{"word","start","end"}] on stdout.
Env: SHORTFLOW_WHISPER_MODEL (default "small"), SHORTFLOW_WHISPER_LANG
(default "id"). Exit 3 with a clear message when faster-whisper is not
installed; the executor then keeps linear caption interpolation.
"""

import json, os, shutil, subprocess, sys


def load_audio_16k(path: str):
    """Decode audio to 16kHz mono float32 via ffmpeg when available.

    Avoids PyAV API breaks (e.g. av>=19 removed metadata_errors used by
    faster-whisper 1.2.1). Falls back to letting faster-whisper decode.
    """
    if shutil.which("ffmpeg") is None:
        return path
    import numpy as np

    proc = subprocess.run(
        [
            "ffmpeg",
            "-nostdin",
            "-v",
            "error",
            "-i",
            path,
            "-f",
            "f32le",
            "-ac",
            "1",
            "-ar",
            "16000",
            "pipe:1",
        ],
        capture_output=True,
        check=True,
    )
    return np.frombuffer(proc.stdout, dtype=np.float32).copy()


def main() -> int:
    if len(sys.argv) != 2:
        print("usage: words.py <audio>", file=sys.stderr)
        return 2
    try:
        from faster_whisper import WhisperModel
    except ImportError:
        print(
            "faster-whisper belum terpasang: pip install faster-whisper",
            file=sys.stderr,
        )
        return 3
    model = WhisperModel(
        os.environ.get("SHORTFLOW_WHISPER_MODEL", "small"),
        device="auto",
        compute_type="auto",
    )
    audio = load_audio_16k(sys.argv[1])
    segments, _ = model.transcribe(
        audio,
        language=os.environ.get("SHORTFLOW_WHISPER_LANG", "id"),
        word_timestamps=True,
    )
    words = [
        {"word": w.word.strip(), "start": round(w.start, 3), "end": round(w.end, 3)}
        for seg in segments
        for w in (seg.words or [])
        if w.word.strip()
    ]
    json.dump(words, sys.stdout)
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
