import react from "@vitejs/plugin-react";
import { defineConfig } from "vite";

// The dev server proxies /api to a running read API; the built app is served by the proxy image (W8).
export default defineConfig({
  plugins: [react()],
  server: { port: 3100, proxy: { "/api": "http://127.0.0.1:8099" } },
});
