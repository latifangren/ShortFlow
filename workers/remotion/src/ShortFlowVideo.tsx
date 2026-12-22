import React from "react";
import {
  AbsoluteFill,
  Audio,
  Easing,
  Img,
  Sequence,
  interpolate,
  spring,
  useCurrentFrame,
  useVideoConfig,
} from "remotion";
import { buildTimeline, splitCaptionChunks } from "./timing";
import type { EmotionLabel, ShortFlowProps, TimedScene } from "./types";

type EmotionTheme = {
  label: string;
  accent: string;
  accentSoft: string;
  orbA: string;
  orbB: string;
  badgeText: string;
};

const THEMES: Record<string, EmotionTheme> = {
  mocking: {
    label: "SARCASM",
    accent: "#F5B700",
    accentSoft: "rgba(245, 183, 0, 0.16)",
    orbA: "rgba(245, 158, 11, 0.30)",
    orbB: "rgba(239, 68, 68, 0.22)",
    badgeText: "#14110A",
  },
  challenging: {
    label: "CHALLENGE",
    accent: "#38BDF8",
    accentSoft: "rgba(56, 189, 248, 0.16)",
    orbA: "rgba(14, 165, 233, 0.30)",
    orbB: "rgba(99, 102, 241, 0.24)",
    badgeText: "#061520",
  },
  excited: {
    label: "ENERGY",
    accent: "#34D399",
    accentSoft: "rgba(52, 211, 153, 0.16)",
    orbA: "rgba(16, 185, 129, 0.30)",
    orbB: "rgba(6, 182, 212, 0.22)",
    badgeText: "#051B14",
  },
  warning: {
    label: "WARNING",
    accent: "#FB7185",
    accentSoft: "rgba(251, 113, 133, 0.17)",
    orbA: "rgba(244, 63, 94, 0.32)",
    orbB: "rgba(249, 115, 22, 0.24)",
    badgeText: "#1F060C",
  },
  dismissive: {
    label: "REALITY CHECK",
    accent: "#A78BFA",
    accentSoft: "rgba(167, 139, 250, 0.17)",
    orbA: "rgba(139, 92, 246, 0.28)",
    orbB: "rgba(59, 130, 246, 0.20)",
    badgeText: "#120B24",
  },
  serious: {
    label: "INSIGHT",
    accent: "#F8FAFC",
    accentSoft: "rgba(248, 250, 252, 0.14)",
    orbA: "rgba(148, 163, 184, 0.22)",
    orbB: "rgba(245, 183, 0, 0.18)",
    badgeText: "#0B1020",
  },
};

function themeFor(emotion: EmotionLabel): EmotionTheme {
  return THEMES[(emotion || "").toLowerCase()] ?? THEMES.mocking;
}

const FONT_STACK =
  '"Inter", "Plus Jakarta Sans", "Segoe UI", system-ui, -apple-system, sans-serif';

const WaveformStrip: React.FC<{
  frame: number;
  accent: string;
  active: boolean;
  tempo?: string;
}> = ({ frame, accent, active, tempo }) => {
  const speed = tempo === "fast" ? 0.55 : tempo === "slow" ? 0.22 : 0.36;
  const bars = 18;
  return (
    <div style={{ display: "flex", alignItems: "center", gap: 6, height: 42 }}>
      {Array.from({ length: bars }).map((_, i) => {
        const wave = active
          ? Math.abs(Math.sin(frame * speed + i * 0.65)) * 0.72 +
            Math.abs(Math.cos(frame * speed * 0.6 + i * 1.15)) * 0.28
          : 0.12;
        const h = Math.round(6 + wave * 34);
        return (
          <div
            key={i}
            style={{
              width: 6,
              height: h,
              borderRadius: 999,
              backgroundColor: active ? accent : "rgba(255,255,255,0.20)",
              opacity: active ? 0.55 + wave * 0.45 : 0.5,
            }}
          />
        );
      })}
    </div>
  );
};

const SceneSlide: React.FC<{
  scene: TimedScene;
  totalScenes: number;
  isFirst: boolean;
  isLast: boolean;
}> = ({ scene, totalScenes, isFirst, isLast }) => {
  const frame = useCurrentFrame();
  const { fps } = useVideoConfig();
  const theme = themeFor(scene.emotion);

  const enter = spring({
    frame,
    fps,
    config: { damping: 16, stiffness: 150, mass: 0.75 },
  });

  const exitStart = Math.max(8, scene.durationInFrames - 8);
  const exit = interpolate(frame, [exitStart, scene.durationInFrames], [1, 0], {
    extrapolateLeft: "clamp",
    extrapolateRight: "clamp",
    easing: Easing.in(Easing.cubic),
  });

  const opacity = Math.min(enter, exit);
  const translateY = interpolate(enter, [0, 1], [54, 0]);
  const exitShift = interpolate(exit, [0, 1], [-24, 0]);
  const cardScale = interpolate(
    frame,
    [0, scene.durationInFrames],
    [0.985, 1.025],
    { extrapolateRight: "clamp" }
  );

  // Split long narration into crisp punchy chunks of 4 words for vertical readability.
  const chunks = splitCaptionChunks(scene.text, 4);
  const safeChunks = chunks.length > 0 ? chunks : [scene.text || " "];
  const speakProgress = Math.min(
    0.9999,
    Math.max(0, frame / Math.max(1, scene.audioFrames))
  );
  const speaking = frame < scene.audioFrames;

  const words = scene.text.trim().split(/\s+/).filter(Boolean);
  const totalWords = Math.max(1, words.length);
  // Real word timings win over linear interpolation when present.
  const timedWords = scene.words && scene.words.length > 0 ? scene.words : null;
  let activeGlobalWord = Math.min(
    totalWords - 1,
    Math.floor(speakProgress * totalWords)
  );
  if (timedWords) {
    const t = frame / fps;
    let idx = 0;
    for (let i = 0; i < timedWords.length; i++) {
      if (timedWords[i].start <= t) idx = i;
    }
    activeGlobalWord = Math.min(totalWords - 1, idx);
  }

  // Determine which chunk contains activeGlobalWord.
  let running = 0;
  let activeChunkIdx = 0;
  let chunkStartWordIdx = 0;
  for (let c = 0; c < safeChunks.length; c++) {
    const wc = safeChunks[c].split(/\s+/).filter(Boolean).length;
    if (activeGlobalWord < running + wc || c === safeChunks.length - 1) {
      activeChunkIdx = c;
      chunkStartWordIdx = running;
      break;
    }
    running += wc;
  }

  const chunkWords = safeChunks[activeChunkIdx].split(/\s+/).filter(Boolean);
  const chunkPop = spring({
    frame: Math.max(
      0,
      frame -
        Math.floor((chunkStartWordIdx / totalWords) * scene.audioFrames)
    ),
    fps,
    config: { damping: 14, stiffness: 220, mass: 0.6 },
  });

  const driftX = Math.sin((frame + scene.index * 47) * 0.018) * 70;
  const driftY = Math.cos((frame + scene.index * 31) * 0.014) * 55;

  const sceneNum = String(scene.index + 1).padStart(2, "0");
  const totalNum = String(totalScenes).padStart(2, "0");

  return (
    <AbsoluteFill
      style={{
        fontFamily: FONT_STACK,
        overflow: "hidden",
      }}
    >
      {scene.audioSrc ? <Audio src={scene.audioSrc} /> : null}

      {/* Ambient emotion-tinted orbs */}
      <div
        style={{
          position: "absolute",
          width: 760,
          height: 760,
          borderRadius: "50%",
          background: `radial-gradient(circle, ${theme.orbA} 0%, transparent 70%)`,
          top: 220 + driftY,
          left: -180 + driftX,
          filter: "blur(24px)",
        }}
      />
      <div
        style={{
          position: "absolute",
          width: 720,
          height: 720,
          borderRadius: "50%",
          background: `radial-gradient(circle, ${theme.orbB} 0%, transparent 70%)`,
          bottom: 240 - driftY,
          right: -190 - driftX,
          filter: "blur(28px)",
        }}
      />

      {/* Safe-zone main stage (clears top Reels header & bottom/right overlays) */}
      <div
        style={{
          position: "absolute",
          top: 210,
          left: 68,
          right: 108,
          bottom: 310,
          display: "flex",
          flexDirection: "column",
          justifyContent: "center",
          gap: 36,
          opacity,
          transform: `translateY(${translateY + exitShift}px) scale(${cardScale})`,
        }}
      >
        {/* Eyebrow row */}
        <div
          style={{
            display: "flex",
            alignItems: "center",
            justifyContent: "space-between",
          }}
        >
          <div style={{ display: "flex", alignItems: "center", gap: 14 }}>
            <span
              style={{
                backgroundColor: theme.accent,
                color: theme.badgeText,
                fontSize: 24,
                fontWeight: 800,
                letterSpacing: "0.10em",
                padding: "10px 22px",
                borderRadius: 999,
              }}
            >
              {isFirst ? `HOOK • ${theme.label}` : theme.label}
            </span>
          </div>
          <span
            style={{
              fontSize: 26,
              fontWeight: 700,
              color: "rgba(226, 232, 240, 0.72)",
              fontVariantNumeric: "tabular-nums",
              letterSpacing: "0.06em",
            }}
          >
            {sceneNum} / {totalNum}
          </span>
        </div>

        {/* Main Editorial Focal Card */}
        <div
          style={{
            position: "relative",
            background: "rgba(15, 20, 34, 0.80)",
            border: "1.5px solid rgba(255, 255, 255, 0.13)",
            borderRadius: 40,
            padding: "64px 56px",
            boxShadow: `0 30px 90px rgba(0, 0, 0, 0.55), inset 0 1px 0 rgba(255,255,255,0.10)`,
            overflow: "hidden",
          }}
        >
          {scene.imageSrc ? (
            <>
              <Img
                src={scene.imageSrc}
                style={{
                  position: "absolute", inset: 0, width: "100%", height: "100%",
                  objectFit: "cover", opacity: 0.55,
                  transform: `scale(${interpolate(frame, [0, scene.durationInFrames], [1.05, 1.16])})`,
                }}
              />
              <div style={{ position: "absolute", inset: 0,
                background: "linear-gradient(180deg, rgba(10,14,24,0.35), rgba(10,14,24,0.82))" }} />
            </>
          ) : null}
          {/* Left vertical accent bar */}
          <div
            style={{
              position: "absolute",
              left: 0,
              top: 44,
              bottom: 44,
              width: 10,
              borderRadius: "0 8px 8px 0",
              background: theme.accent,
              boxShadow: `0 0 28px ${theme.accent}`,
            }}
          />

          {/* Subtle background numeral */}
          <div
            style={{
              position: "absolute",
              right: 28,
              top: 10,
              fontSize: 120,
              fontWeight: 900,
              color: "rgba(255,255,255,0.045)",
              lineHeight: 1,
              userSelect: "none",
              zIndex: 0,
              pointerEvents: "none",
            }}
          >
            {sceneNum}
          </div>

          {/* Kinetic chunk caption */}
          <div
            style={{
              position: "relative",
              zIndex: 1,
              display: "flex",
              flexWrap: "wrap",
              gap: "18px 20px",
              paddingRight: 16,
              alignItems: "baseline",
              minHeight: 280,
              alignContent: "center",
              transform: `translateY(${interpolate(chunkPop, [0, 1], [16, 0])}px)`,
            }}
          >
            {chunkWords.map((word, idx) => {
              const globalIdx = chunkStartWordIdx + idx;
              const isActive = speaking && globalIdx === activeGlobalWord;
              const isSpoken = globalIdx < activeGlobalWord || !speaking;
              return (
                <span
                  key={`${activeChunkIdx}-${idx}`}
                  style={{
                    fontSize: isFirst ? 82 : 74,
                    fontWeight: 900,
                    lineHeight: 1.12,
                    letterSpacing: "-0.025em",
                    color: isActive
                      ? theme.badgeText
                      : isSpoken
                        ? "#F8FAFC"
                        : "rgba(226, 232, 240, 0.36)",
                    backgroundColor: isActive ? theme.accent : "transparent",
                    padding: isActive ? "6px 20px" : "6px 2px",
                    borderRadius: 20,
                    transform: isActive ? "scale(1.06)" : "scale(1)",
                    boxShadow: isActive
                      ? `0 12px 32px ${theme.accentSoft}`
                      : "none",
                    display: "inline-block",
                  }}
                >
                  {word}
                </span>
              );
            })}
          </div>

          {/* Full sentence context strip */}
          <div
            style={{
              position: "relative",
              zIndex: 1,
              marginTop: 42,
              paddingTop: 28,
              borderTop: "1px solid rgba(255,255,255,0.12)",
              display: "flex",
              alignItems: "center",
              justifyContent: "space-between",
              gap: 24,
            }}
          >
            <WaveformStrip
              frame={frame}
              accent={theme.accent}
              active={speaking}
              tempo={scene.tempo}
            />
            <span
              style={{
                fontSize: 22,
                fontWeight: 600,
                color: "rgba(226, 232, 240, 0.80)",
                fontVariantNumeric: "tabular-nums",
              }}
            >
              {scene.safeDurationSec.toFixed(1)}s
            </span>
          </div>
        </div>

        {/* Full narration micro-preview / closing cue */}
        <div
          style={{
            fontSize: 30,
            fontWeight: 500,
            lineHeight: 1.4,
            color: "rgba(226, 232, 240, 0.66)",
            maxWidth: "96%",
          }}
        >
          {scene.text}
        </div>

        {isLast ? (
          <div
            style={{
              marginTop: 8,
              display: "inline-flex",
              alignItems: "center",
              gap: 12,
              alignSelf: "flex-start",
              padding: "12px 24px",
              borderRadius: 999,
              background: theme.accentSoft,
              border: `1px solid ${theme.accent}`,
              color: theme.accent,
              fontSize: 24,
              fontWeight: 700,
              letterSpacing: "0.06em",
            }}
          >
            ● FOLLOW UNTUK PART BERIKUTNYA
          </div>
        ) : null}
      </div>
    </AbsoluteFill>
  );
};

export const ShortFlowVideo: React.FC<ShortFlowProps> = ({
  topic,
  scenes,
}) => {
  const frame = useCurrentFrame();
  const { fps } = useVideoConfig();
  const { items, totalFrames } = buildTimeline(scenes, fps);

  const activeScene =
    items.find(
      (s) => frame >= s.startFrame && frame < s.startFrame + s.durationInFrames
    ) ?? items[items.length - 1];
  const activeTheme = themeFor(activeScene?.emotion ?? "mocking");

  const gridShift = (frame * 0.45) % 72;

  return (
    <AbsoluteFill
      style={{
        backgroundColor: "#090C14",
        fontFamily: FONT_STACK,
        color: "#F8FAFC",
        overflow: "hidden",
      }}
    >
      {/* Subtle drifting editorial grid */}
      <AbsoluteFill
        style={{
          backgroundImage:
            "linear-gradient(rgba(255,255,255,0.035) 1px, transparent 1px), linear-gradient(90deg, rgba(255,255,255,0.035) 1px, transparent 1px)",
          backgroundSize: "72px 72px",
          backgroundPosition: `${gridShift}px ${gridShift}px`,
        }}
      />

      {/* Vignette */}
      <AbsoluteFill
        style={{
          background:
            "radial-gradient(circle at 50% 42%, transparent 35%, rgba(4, 6, 12, 0.72) 100%)",
        }}
      />

      {/* Empty state */}
      {items.length === 0 ? (
        <AbsoluteFill
          style={{
            alignItems: "center",
            justifyContent: "center",
            padding: 80,
            textAlign: "center",
          }}
        >
          <div style={{ fontSize: 52, fontWeight: 800 }}>
            {topic || "ShortFlow"}
          </div>
          <div
            style={{
              marginTop: 20,
              fontSize: 30,
              color: "rgba(226,232,240,0.65)",
            }}
          >
            Tambahkan minimal 1 scene di Workbench untuk melihat preview.
          </div>
        </AbsoluteFill>
      ) : (
        items.map((scene, idx) => (
          <Sequence
            key={scene.id || `sc_${idx}`}
            from={scene.startFrame}
            durationInFrames={scene.durationInFrames}
            name={`Scene ${idx + 1}: ${scene.emotion}`}
          >
            <SceneSlide
              scene={scene}
              totalScenes={items.length}
              isFirst={idx === 0}
              isLast={idx === items.length - 1}
            />
          </Sequence>
        ))
      )}

      {/* Top persistent chrome: segmented progress bar + topic pill */}
      <div
        style={{
          position: "absolute",
          top: 76,
          left: 68,
          right: 68,
          display: "flex",
          flexDirection: "column",
          gap: 24,
        }}
      >
        <div style={{ display: "flex", gap: 10 }}>
          {items.map((s, i) => {
            const localProgress = interpolate(
              frame,
              [s.startFrame, s.startFrame + s.durationInFrames],
              [0, 1],
              { extrapolateLeft: "clamp", extrapolateRight: "clamp" }
            );
            return (
              <div
                key={s.id || i}
                style={{
                  flex: Math.max(1, s.durationInFrames),
                  height: 7,
                  borderRadius: 999,
                  backgroundColor: "rgba(255,255,255,0.18)",
                  overflow: "hidden",
                }}
              >
                <div
                  style={{
                    width: `${localProgress * 100}%`,
                    height: "100%",
                    borderRadius: 999,
                    backgroundColor: activeTheme.accent,
                  }}
                />
              </div>
            );
          })}
        </div>

        <div
          style={{
            display: "flex",
            alignItems: "center",
            justifyContent: "space-between",
          }}
        >
          <div
            style={{
              display: "inline-flex",
              alignItems: "center",
              gap: 14,
              background: "rgba(15, 20, 34, 0.72)",
              border: "1px solid rgba(255,255,255,0.12)",
              borderRadius: 999,
              padding: "12px 26px",
              maxWidth: 740,
            }}
          >
            <span
              style={{
                width: 12,
                height: 12,
                borderRadius: "50%",
                backgroundColor: activeTheme.accent,
                flexShrink: 0,
              }}
            />
            <span
              style={{
                fontSize: 26,
                fontWeight: 700,
                color: "#F1F5F9",
                whiteSpace: "nowrap",
                overflow: "hidden",
                textOverflow: "ellipsis",
              }}
            >
              {topic || "ShortFlow"}
            </span>
          </div>

          <span
            style={{
              fontSize: 22,
              fontWeight: 700,
              color: "rgba(226, 232, 240, 0.56)",
              letterSpacing: "0.08em",
            }}
          >
            {Math.min(
              Math.floor(totalFrames / fps),
              Math.floor(frame / fps)
            )}
            s / {Math.round(totalFrames / fps)}s
          </span>
        </div>
      </div>

      {/* Bottom brand bar */}
      <div
        style={{
          position: "absolute",
          bottom: 92,
          left: 68,
          right: 108,
          display: "flex",
          alignItems: "center",
          justifyContent: "space-between",
          color: "rgba(203, 213, 225, 0.45)",
          fontSize: 22,
          fontWeight: 700,
          letterSpacing: "0.12em",
        }}
      >
        <span>SHORTFLOW</span>
        <span>EDITORIAL MOTION</span>
      </div>
    </AbsoluteFill>
  );
};
