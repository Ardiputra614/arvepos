import { defineConfig } from "vite";
import react from "@vitejs/plugin-react";
import tailwindcss from "@tailwindcss/vite";
import path from "node:path";

const src = path.resolve(__dirname, "src");
const typesOnly = path.join(src, "types/server.ts");

export default defineConfig({
  plugins: [react(), tailwindcss()],
  define: { "process.env": "{}" },
  resolve: {
    alias: [
      { find: /^next\/link$/, replacement: path.join(src, "shims/next-link.tsx") },
      { find: /^next\/navigation$/, replacement: path.join(src, "shims/next-navigation.ts") },
      { find: /^next\/image$/, replacement: path.join(src, "shims/next-image.tsx") },
      { find: /^server-only$/, replacement: path.join(src, "shims/server-only.ts") },
      { find: /^@\/app\/actions\/(.*)$/, replacement: path.join(src, "shims/actions/$1") },
      { find: /^@\/lib\/(ai-chat|legal|auth|queue-report|services\/topup)$/, replacement: typesOnly },
      { find: /^@\//, replacement: src + "/" },
    ],
  },
  // manifest: dipakai server Go untuk modulepreload kode halaman publik (internal/server/spa_perf.go).
  build: { outDir: "dist", sourcemap: false, manifest: true, chunkSizeWarningLimit: 900 },
  server: { proxy: { "/api": "http://localhost:3121", "/bayar": "http://localhost:3121", "/media": "http://localhost:3121", "/unduh/android": "http://localhost:3121" } },
});
