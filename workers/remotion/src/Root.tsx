import React from "react";
import { Composition } from "remotion";
import { ShortFlowVideo } from "./ShortFlowVideo";
import { buildTimeline, FPS, HEIGHT, WIDTH } from "./timing";
import type { ShortFlowProps } from "./types";

const defaultProps: ShortFlowProps = {
  topic: "HP layar retak jadi server rumah",
  scenes: [
    {
      id: "sc_01",
      text: "Jangan buang HP layar retakmu dulu.",
      emotion: "challenging",
      tempo: "fast",
      duration: 2.2,
      pauseMs: 250,
    },
    {
      id: "sc_02",
      text: "Ternyata dia masih kuat jalanin server Linux 24 jam nonstop.",
      emotion: "excited",
      tempo: "fast",
      duration: 3.0,
      pauseMs: 250,
    },
    {
      id: "sc_03",
      text: "Daripada beli VPS mahal tiap bulan buat eksperimen kecil.",
      emotion: "mocking",
      tempo: "normal",
      duration: 2.8,
      pauseMs: 300,
    },
  ],
};

export const RemotionRoot: React.FC = () => {
  return (
    <Composition
      id="EditorialMotion"
      component={ShortFlowVideo}
      width={WIDTH}
      height={HEIGHT}
      fps={FPS}
      durationInFrames={buildTimeline(defaultProps.scenes, FPS).totalFrames}
      defaultProps={defaultProps}
      calculateMetadata={({ props }) => {
        const { totalFrames } = buildTimeline(props.scenes ?? [], FPS);
        return {
          durationInFrames: totalFrames,
          fps: FPS,
          width: WIDTH,
          height: HEIGHT,
        };
      }}
    />
  );
};
