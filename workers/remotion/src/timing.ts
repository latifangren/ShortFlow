import type { SceneInput, TimedScene } from "./types";

export const FPS = 30;
export const WIDTH = 1080;
export const HEIGHT = 1920;

export function estimateSceneSeconds(text: string): number {
  const words = text.trim().split(/\s+/).filter(Boolean).length;
  return Math.max(1.4, words / 2.6);
}

export function buildTimeline(scenes: SceneInput[], fps = FPS): {
  items: TimedScene[];
  totalFrames: number;
} {
  let cursor = 0;
  const items: TimedScene[] = scenes.map((sc, index) => {
    const rawDur = Number(sc.duration);
    const safeDurationSec =
      Number.isFinite(rawDur) && rawDur > 0
        ? rawDur
        : estimateSceneSeconds(sc.text);
    const pauseSec = Math.max(0, Number(sc.pauseMs ?? 200)) / 1000;
    const audioFrames = Math.max(12, Math.round(safeDurationSec * fps));
    const pauseFrames = Math.round(pauseSec * fps);
    const durationInFrames = Math.max(15, audioFrames + pauseFrames);
    const timed: TimedScene = {
      ...sc,
      index,
      startFrame: cursor,
      audioFrames,
      durationInFrames,
      safeDurationSec,
    };
    cursor += durationInFrames;
    return timed;
  });

  // Always return at least 1s so Remotion Player & Renderer stay valid on empty projects.
  return {
    items,
    totalFrames: Math.max(fps, cursor),
  };
}

export function splitCaptionChunks(text: string, maxWords = 4): string[] {
  const words = text.trim().split(/\s+/).filter(Boolean);
  if (words.length === 0) return [];
  const chunks: string[] = [];
  for (let i = 0; i < words.length; i += maxWords) {
    chunks.push(words.slice(i, i + maxWords).join(" "));
  }
  return chunks;
}
