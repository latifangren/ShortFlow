export type EmotionLabel =
  | "mocking"
  | "challenging"
  | "excited"
  | "warning"
  | "dismissive"
  | "serious"
  | string;

export type SceneInput = {
  id?: string;
  text: string;
  emotion: EmotionLabel;
  tempo?: string;
  /** Audio URL readable by browser Player or ephemeral render server. */
  audioSrc?: string;
  /** Local filesystem path emitted by Go backend manifest for render.mjs. */
  audio?: string;
  duration: number;
  pauseMs?: number;
  /** Real per-word timings from faster-whisper/agent; absent = linear. */
  words?: { word: string; start: number; end: number }[];
  /** Scene image URL (AI-generated or uploaded); absent = plain card. */
  imageSrc?: string;
};

export type ShortFlowSettings = {
  stylePack?: string;
  characterPack?: string;
  renderer?: string;
};

export type ShortFlowProps = {
  topic: string;
  scenes: SceneInput[];
  settings?: ShortFlowSettings;
};

export type TimedScene = SceneInput & {
  index: number;
  startFrame: number;
  audioFrames: number;
  durationInFrames: number;
  safeDurationSec: number;
};
