import { StrictMode } from "react";
import { createRoot } from "react-dom/client";
import { BrowserRouter } from "react-router-dom";
import "@fontsource-variable/inter";
import "@fontsource-variable/geist-mono";
import "@fontsource-variable/noto-sans-sc";
import "./styles.css";
import { App } from "./App";
import { initTheme } from "./theme";
import { initI18n } from "./i18n";
import { initTips } from "./tips";

initTheme();
initTips();
// 苹果设备用系统字体（苹方），别的设备用面板自带的字体；两者的字形位置不同，样式里有几处微调只给后者用（见 styles/tables.css）。
// iPad 的桌面版 Safari 报的是 MacIntel，也算在内。
if (/Mac|iPhone|iPad|iPod/.test(navigator.platform)) document.documentElement.dataset.platform = "apple";

// 先把当前语言的词典下载好再渲染（中文不用下载，立即完成）。
initI18n().then(() => {
  createRoot(document.getElementById("root")!).render(
    <StrictMode>
      <BrowserRouter>
        <App />
      </BrowserRouter>
    </StrictMode>,
  );
});
