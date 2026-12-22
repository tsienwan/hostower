// 快速跳转的开关和快捷键。面板本身（Palette.tsx）第一次打开时才下载。
import { useCallback, useEffect, useState } from "react";

export const paletteKey = /Mac|iPhone|iPad/.test(navigator.platform) ? "⌘K" : "Ctrl K";

export function usePalette() {
  const [open, setOpen] = useState(false);
  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if (!(e.ctrlKey || e.metaKey) || e.altKey || e.shiftKey || e.key.toLowerCase() !== "k") return;
      // 终端里的 Ctrl+K 是“删到行尾”，留给终端；Mac 上的 ⌘K 不冲突。
      if (e.ctrlKey && document.activeElement?.closest(".xterm")) return;
      e.preventDefault();
      // 开着弹窗时不跳走：里面可能有填了一半的内容。
      if (document.querySelector(".modal")) return;
      setOpen((v) => !v);
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, []);
  return { open, show: useCallback(() => setOpen(true), []), hide: useCallback(() => setOpen(false), []) };
}
