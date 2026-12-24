import { defineConfig, loadEnv } from "vite";
import vue from "@vitejs/plugin-vue";
import { fileURLToPath } from "node:url";
export default defineConfig(({ mode }) => {
  const target =
    loadEnv(mode, ".", "API_").API_ORIGIN || "http://127.0.0.1:8080";
  return {
    plugins: [vue()],
    resolve: {
      alias: { "@": fileURLToPath(new URL("./src", import.meta.url)) },
    },
    server: {
      host: "127.0.0.1",
      port: 5173,
      strictPort: true,
      proxy: { "/api": target, "/health": target, "/ready": target },
    },
  };
});
