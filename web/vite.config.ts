import { defineConfig } from "vite";
import { svelte } from "@sveltejs/vite-plugin-svelte";

// During development run the Go server (`make dev-server`) and then `bun run dev`;
// API and WebSocket requests are proxied to it.
const backend = process.env.KAKETUS_BACKEND ?? "http://localhost:8080";

export default defineConfig({
  plugins: [svelte()],
  build: {
    outDir: "dist",
    emptyOutDir: true,
    target: "es2022",
    rollupOptions: {
      input: { index: "index.html", admin: "admin.html" },
    },
  },
  server: {
    host: true,
    proxy: {
      "/api": { target: backend, changeOrigin: false },
      "/ws": { target: backend, ws: true },
    },
  },
});
