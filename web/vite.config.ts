import { defineConfig } from "vite";
import react from "@vitejs/plugin-react";

export default defineConfig({
  plugins: [react()],
  base: "/canvas/",
  resolve: {
    dedupe: ["react", "react-dom", "remotion"],
  },
  build: { outDir: "../internal/app/webdist", emptyOutDir: true },
  server: {
    fs: { allow: ["..", "../workers/remotion"] },
    proxy: { "/api": "http://127.0.0.1:8787" },
  },
});
