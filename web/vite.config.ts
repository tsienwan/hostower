import { defineConfig } from "vite";
import react from "@vitejs/plugin-react";
import { precompress } from "./scripts/precompress.mjs";

// 构建产物嵌入 Go 二进制。开发时把 /api 代理到本地塔台
// （此时用 HOSTOWER_PUBLIC_URL=http://localhost:5173 启动塔台，来源校验才能通过）。
export default defineConfig({
  plugins: [react(), precompress()],
  build: {
    outDir: "dist", emptyOutDir: false, sourcemap: false, assetsInlineLimit: 0,
    rollupOptions: {
      // 两个页面：面板（index.html）和统一登录的登录界面（portal.html，由 hostower portal 提供，和面板共用字体和多语言）。
      input: { main: "index.html", portal: "portal.html" },
      output: {
        // 每种语言的词典合成一个文件，按需下载（见 src/i18n.ts）。
        manualChunks(id) {
          const m = /\/locales\/([^/]+)\/[^/]+\.ts$/.exec(id.split("\\").join("/"));
          return m ? "locale-" + m[1] : undefined;
        },
      },
    },
  },
  // 同时开几份预览时用环境变量错开端口。
  server: {
    port: Number(process.env.HOSTOWER_WEB_PORT || 5173), strictPort: true,
    proxy: { "/api": { target: process.env.HOSTOWER_API || "http://localhost:8693", ws: true, changeOrigin: false } },
  },
});
