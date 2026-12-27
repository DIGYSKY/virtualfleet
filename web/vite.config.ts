import { fileURLToPath } from "node:url";
import tailwindcss from "@tailwindcss/vite";
import react from "@vitejs/plugin-react";
import { defineConfig } from "vite";

export default defineConfig({
  plugins: [react(), tailwindcss()],
  resolve: { alias: { "@": fileURLToPath(new URL("./src", import.meta.url)) } },
  build: {
    // Embedded in the binary by internal/web. public/.gitkeep keeps the folder in git.
    outDir: "../internal/web/dist",
    emptyOutDir: true,
    // The policy of the server refuses data: addresses.
    assetsInlineLimit: 0,
  },
  server: {
    // `pnpm dev` next to a running `vfctl serve`, whose certificate is self-signed.
    proxy: { "/api": { target: "https://127.0.0.1:7443", secure: false, ws: true } },
  },
});
