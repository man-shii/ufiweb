import { defineConfig } from "vite";
import solid from "vite-plugin-solid";
import tailwindcss from "@tailwindcss/vite";

export default defineConfig({
  plugins: [solid(), tailwindcss()],
  build: { target: "es2020", sourcemap: false },
  server: {
    host: true,
    port: 5173,
    proxy: {
      // 开发时把 /api 转发到设备：默认走 adb forward，或改成 http://192.168.4.1:8080
      "/api": { target: "http://127.0.0.1:8080", changeOrigin: true, ws: true },
    },
  },
});
