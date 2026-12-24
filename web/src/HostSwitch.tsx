// 主机详情页标题里的主机名：点开列出所有主机，选一台就切过去，停在同一个分页上。
import { useCallback, useEffect, useLayoutEffect, useMemo, useRef, useState, type KeyboardEvent } from "react";
import { createPortal } from "react-dom";
import { useNavigate, useSearchParams } from "react-router-dom";
import { Check, ChevronDown, ChevronLeft, ChevronRight, Search } from "lucide-react";
import { useStore } from "./store";
import { useT } from "./i18n";
import { OsIcon } from "./osicon";
import { AliasText, hostNamed } from "./HostAlias";

interface Pos { left: number; top: number; width: number; maxHeight: number }

// 主机多到一屏放不下时才给搜索框。
const SEARCH_FROM = 8;

export function HostSwitch({ current }: { current: string }) {
  const t = useT();
  const hosts = useStore((s) => s.hosts);
  const nav = useNavigate();
  const [sp] = useSearchParams();
  const [open, setOpen] = useState(false);
  const [pos, setPos] = useState<Pos | null>(null);
  const [q, setQ] = useState("");
  const [active, setActive] = useState(0);
  const btn = useRef<HTMLButtonElement>(null);
  const box = useRef<HTMLDivElement>(null);
  const input = useRef<HTMLInputElement>(null);
  const list = useRef<HTMLDivElement>(null);

  const shown = useMemo(() => {
    const w = q.trim().toLowerCase();
    if (!w) return hosts;
    return hosts.filter((h) => hostNamed(h, w) || h.tags.some((tg) => tg.includes(w)) || (h.status.os ?? "").toLowerCase().includes(w));
  }, [hosts, q]);

  const close = useCallback((focus = false) => { setOpen(false); if (focus) btn.current?.focus(); }, []);

  useLayoutEffect(() => {
    if (!open || !btn.current) return;
    const r = btn.current.getBoundingClientRect();
    const width = Math.min(300, window.innerWidth - 16);
    const left = Math.max(8, Math.min(r.left - 8, window.innerWidth - width - 8));
    setPos({ left, top: r.bottom + 6, width, maxHeight: Math.max(160, Math.min(420, window.innerHeight - r.bottom - 18)) });
  }, [open]);

  useEffect(() => {
    if (!open) return;
    setQ("");
    setActive(Math.max(0, hosts.findIndex((h) => h.name === current)));
    const onDown = (e: PointerEvent) => { if (!btn.current?.contains(e.target as Node) && !box.current?.contains(e.target as Node)) close(); };
    const onScroll = (e: Event) => { if (!box.current?.contains(e.target as Node)) close(); };
    const onResize = () => close();
    window.addEventListener("pointerdown", onDown);
    window.addEventListener("scroll", onScroll, true);
    window.addEventListener("resize", onResize);
    return () => { window.removeEventListener("pointerdown", onDown); window.removeEventListener("scroll", onScroll, true); window.removeEventListener("resize", onResize); };
    // 只在打开的那一下初始化，不跟着主机状态刷新重置。
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [open]);

  // 浮层定位好、渲染出来之后再把焦点放进搜索框；手机上不自动弹出键盘。
  useEffect(() => {
    if (open && pos && window.matchMedia("(pointer: fine)").matches) input.current?.focus();
  }, [open, pos]);

  // 键盘选中的那一项保持在视野里。
  useEffect(() => {
    if (!open) return;
    list.current?.querySelector<HTMLElement>(`[data-i="${active}"]`)?.scrollIntoView({ block: "nearest" });
  }, [open, active]);

  // 上一台、下一台：按清单的顺序，到头了绕回另一头。
  const step = (d: number) => {
    const i = hosts.findIndex((h) => h.name === current);
    if (i < 0 || hosts.length < 2) return;
    go(hosts[(i + d + hosts.length) % hosts.length].name);
  };
  const prev = hosts.length > 1 ? hosts[(hosts.findIndex((h) => h.name === current) - 1 + hosts.length) % hosts.length]?.name : undefined;
  const next = hosts.length > 1 ? hosts[(hosts.findIndex((h) => h.name === current) + 1) % hosts.length]?.name : undefined;

  // 键盘上的 [ 和 ] 切到上一台、下一台；正在输入、开着弹窗或下拉时不响应。
  useEffect(() => {
    const onKey = (e: globalThis.KeyboardEvent) => {
      if (e.ctrlKey || e.metaKey || e.altKey || (e.key !== "[" && e.key !== "]")) return;
      const el = document.activeElement as HTMLElement | null;
      if (el && (el.isContentEditable || /^(INPUT|TEXTAREA|SELECT)$/.test(el.tagName))) return;
      if (document.querySelector(".modal, .listbox, [role=dialog]")) return;
      e.preventDefault();
      step(e.key === "[" ? -1 : 1);
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  });

  function go(name: string) {
    close(true);
    if (name === current) return;
    // 只带上分页，别的参数（比如网络页的端口）属于原来那台主机。
    const tab = sp.get("tab");
    nav(`/hosts/${encodeURIComponent(name)}${tab ? `?tab=${encodeURIComponent(tab)}` : ""}`);
  }

  const onKey = (e: KeyboardEvent) => {
    if (!open) {
      if (e.key === "ArrowDown" || e.key === "Enter" || e.key === " ") { e.preventDefault(); setOpen(true); }
      return;
    }
    if (e.key === "Escape") { e.preventDefault(); e.stopPropagation(); close(true); }
    else if (e.key === "ArrowDown") { e.preventDefault(); setActive((a) => Math.min(shown.length - 1, a + 1)); }
    else if (e.key === "ArrowUp") { e.preventDefault(); setActive((a) => Math.max(0, a - 1)); }
    else if (e.key === "Enter") { e.preventDefault(); if (shown[active]) go(shown[active].name); }
    else if (e.key === "Tab") close();
  };

  return (
    <>
      <button ref={btn} type="button" className={"host-switch" + (open ? " open" : "")} aria-haspopup="listbox" aria-expanded={open}
        title={t("切换主机")} onClick={() => setOpen(!open)} onKeyDown={onKey}>
        <h1 className="ellipsis">{current}</h1>
        <ChevronDown className="chev" />
      </button>
      {prev && next && (
        <span className="host-step tool-set">
          <button type="button" className="btn ghost icon sm" onClick={() => step(-1)} title={t("上一台：{name}（[ 键）", { name: prev })} aria-label={t("上一台：{name}", { name: prev })}><ChevronLeft /></button>
          <button type="button" className="btn ghost icon sm" onClick={() => step(1)} title={t("下一台：{name}（] 键）", { name: next })} aria-label={t("下一台：{name}", { name: next })}><ChevronRight /></button>
        </span>
      )}
      {open && pos && createPortal(
        <div ref={box} className="listbox host-switch-pop" style={{ left: pos.left, top: pos.top, width: pos.width, maxHeight: pos.maxHeight }} onKeyDown={onKey}>
          {hosts.length >= SEARCH_FROM && (
            <label className="host-switch-search">
              <Search aria-hidden />
              <input ref={input} value={q} placeholder={t("按名称、标签或系统筛选")} spellCheck={false} autoComplete="off" aria-label={t("筛选主机")}
                onChange={(e) => { setQ(e.target.value); setActive(0); }} />
            </label>
          )}
          <div ref={list} className="host-switch-list" role="listbox" aria-label={t("切换主机")}>
            {shown.length === 0 && <div className="listbox-empty">{t("没有符合条件的主机")}</div>}
            {shown.map((h, i) => {
              const st = h.status;
              const state = !st.known ? "" : st.online ? "ok" : "crit";
              return (
                <div key={h.name} data-i={i} role="option" aria-selected={h.name === current}
                  className={"listbox-item" + (i === active ? " active" : "") + (h.name === current ? " on" : "")}
                  onPointerEnter={() => setActive(i)} onClick={() => go(h.name)}>
                  <span className={"dot " + state} style={{ boxShadow: "none" }} />
                  {state !== "crit" && <span className="sr-only">{!st.known ? t("尚未采样") : t("在线")}</span>}
                  <OsIcon os={st.os} reserve />
                  <span className="grow host-names"><span className="ellipsis mono">{h.name}</span><AliasText alias={h.alias} /></span>
                  {st.known && !st.online && <span className="host-switch-off">{t("离线")}</span>}
                  {h.name === current && <Check className="tick" />}
                </div>
              );
            })}
          </div>
        </div>,
        document.body,
      )}
    </>
  );
}
