import { defineConfig } from "vite";
import react from "@vitejs/plugin-react";
import tailwindcss from "@tailwindcss/vite";
import path from "node:path";

export default defineConfig({
  plugins: [react(), tailwindcss()],

  resolve: {
    alias: { "@": path.resolve(__dirname, "./src") },
  },

  build: {
    // O build é embutido no binário Go via embed.FS; manter o nome padrão
    // "dist" mantém o //go:embed simples.
    outDir: "dist",
    emptyOutDir: true,
  },

  server: {
    port: 5173,
    // Em desenvolvimento o painel roda no Vite e a API no cyberlabd. O proxy
    // faz as duas parecerem a mesma origem, para o cookie de sessão funcionar
    // sem afrouxar o SameSite.
    proxy: {
      "/api": {
        target: "http://127.0.0.1:8080",
        changeOrigin: true,
        ws: true,
      },
      "/healthz": "http://127.0.0.1:8080",
    },
  },
});
