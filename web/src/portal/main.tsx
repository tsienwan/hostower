// 统一登录界面的入口（portal.html）。字体和面板一样：西文用系统字体或 Inter，中文用随包的思源黑体，等宽字用 Geist Mono。
import { StrictMode } from "react";
import { createRoot } from "react-dom/client";
import "@fontsource-variable/inter";
import "@fontsource-variable/geist-mono";
import "@fontsource-variable/noto-sans-sc";
import "./portal.css";
import { App } from "./App";
import { initI18n } from "../i18n";

initI18n().then(() => {
  createRoot(document.getElementById("root")!).render(
    <StrictMode>
      <App />
    </StrictMode>,
  );
});
