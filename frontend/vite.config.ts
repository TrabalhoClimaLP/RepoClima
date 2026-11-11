import { defineConfig } from "vite";
import react from "@vitejs/plugin-react";
import { VitePWA } from "vite-plugin-pwa";
import { existsSync, readFileSync } from "node:fs";

// A trusted local certificate allows GPS on a phone over your Wi-Fi network.
const certificate = ".certs/dev-cert.pem";
const key = ".certs/dev-key.pem";
const https =
  existsSync(certificate) && existsSync(key)
    ? { cert: readFileSync(certificate), key: readFileSync(key) }
    : undefined;

export default defineConfig({
  plugins: [
    react(),
    VitePWA({
      registerType: "autoUpdate",
      includeAssets: [
        "icon.svg",
        "icon-192.png",
        "icon-512.png",
        "maskable-512.png",
      ],
      manifest: {
        id: "/",
        name: "RepoClima — Navegação e clima",
        short_name: "RepoClima",
        lang: "pt-BR",
        description: "GPS, rotas e radar de chuva no seu caminho.",
        start_url: "/",
        scope: "/",
        display: "standalone",
        theme_color: "#12191f",
        background_color: "#12191f",
        icons: [
          { src: "/icon-192.png", sizes: "192x192", type: "image/png" },
          { src: "/icon-512.png", sizes: "512x512", type: "image/png" },
          {
            src: "/maskable-512.png",
            sizes: "512x512",
            type: "image/png",
            purpose: "maskable",
          },
        ],
      },
      // Only the app shell is cached. Never present cached GPS, routes or radar as live.
      workbox: {
        globPatterns: ["**/*.{js,css,html,svg,png,woff2}"],
        maximumFileSizeToCacheInBytes: 4 * 1024 * 1024,
        navigateFallbackDenylist: [/^\/api\//],
        runtimeCaching: [],
      },
    }),
  ],
  server: {
    host: "0.0.0.0",
    port: 5173,
    strictPort: true,
    https,
    proxy: { "/api": { target: "http://127.0.0.1:8080", changeOrigin: false } },
  },
  build: { chunkSizeWarningLimit: 1800 },
});
