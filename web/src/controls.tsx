// 自绘的表单控件：下拉框、提示框、标签输入。
// 浮层都渲染到 body 上并用视口坐标定位，这样不会被弹窗或面板裁掉。
import { useCallback, useEffect, useLayoutEffect, useRef, useState, type KeyboardEvent, type ReactNode } from "react";
import { createPortal } from "react-dom";
import { Check, ChevronDown, Ellipsis, Minus, Plus, X } from "lucide-react";
import { useT } from "./i18n";

export interface Option { value: string; label: string; hint?: string }

interface Pos { left: number; top?: number; bottom?: number; width: number; maxHeight: number }

function place(el: HTMLElement, wantHeight: number): Pos {
  const r = el.getBoundingClientRect();
  const below = window.innerHeight - r.bottom - 12, above = r.top - 12;
  const up = below < Math.min(wantHeight, 200) && above > below;
  const width = Math.max(r.width, 160);
  const left = Math.max(8, Math.min(r.left, window.innerWidth - width - 8));
  return up
    ? { left, bottom: window.innerHeight - r.top + 6, width, maxHeight: Math.min(320, above) }
    : { left, top: r.bottom + 6, width, maxHeight: Math.min(320, below) };
}

/** 下拉框：样式和其余界面一致，支持键盘上下选择。 */
export function Select({ value, onChange, options, placeholder, id, mono, disabled }: {
  value: string; onChange: (v: string) => void; options: Option[]; placeholder?: string; id?: string; mono?: boolean; disabled?: boolean;
}) {
  const t = useT();
  const [open, setOpen] = useState(false);
  const [pos, setPos] = useState<Pos | null>(null);
  const [active, setActive] = useState(0);
  const btn = useRef<HTMLButtonElement>(null);
  const list = useRef<HTMLDivElement>(null);
  const current = options.find((o) => o.value === value);

  const close = useCallback(() => setOpen(false), []);
  useLayoutEffect(() => {
    if (!open || !btn.current) return;
    setPos(place(btn.current, options.length * 36 + 8));
    setActive(Math.max(0, options.findIndex((o) => o.value === value)));
  }, [open, options, value]);
  useEffect(() => {
    if (!open) return;
    const onDown = (e: PointerEvent) => { if (!btn.current?.contains(e.target as Node) && !list.current?.contains(e.target as Node)) close(); };
    const onScroll = (e: Event) => { if (!list.current?.contains(e.target as Node)) close(); };
    window.addEventListener("pointerdown", onDown);
    window.addEventListener("scroll", onScroll, true);
    window.addEventListener("resize", close);
    return () => { window.removeEventListener("pointerdown", onDown); window.removeEventListener("scroll", onScroll, true); window.removeEventListener("resize", close); };
  }, [open, close]);

  const pick = (v: string) => { onChange(v); close(); btn.current?.focus(); };
  const onKey = (e: KeyboardEvent) => {
    if (!open) {
      if (e.key === "ArrowDown" || e.key === "Enter" || e.key === " ") { e.preventDefault(); setOpen(true); }
      return;
    }
    if (e.key === "Escape") { e.preventDefault(); e.stopPropagation(); close(); }
    else if (e.key === "ArrowDown") { e.preventDefault(); setActive((a) => Math.min(options.length - 1, a + 1)); }
    else if (e.key === "ArrowUp") { e.preventDefault(); setActive((a) => Math.max(0, a - 1)); }
    else if (e.key === "Enter" || e.key === " ") { e.preventDefault(); if (options[active]) pick(options[active].value); }
    else if (e.key === "Tab") close();
  };

  return (
    <>
      <button ref={btn} id={id} type="button" className={"select-btn" + (open ? " open" : "") + (mono ? " mono" : "")} disabled={disabled}
        role="combobox" aria-haspopup="listbox" aria-expanded={open} onClick={() => setOpen(!open)} onKeyDown={onKey}>
        <span className={"ellipsis grow" + (current ? "" : " muted")}>{current?.label ?? placeholder ?? t("请选择")}</span>
        <ChevronDown className="chev" />
      </button>
      {open && pos && createPortal(
        <div ref={list} className="listbox" role="listbox" style={pos}>
          {options.length === 0 && <div className="listbox-empty">{t("没有可选项")}</div>}
          {options.map((o, i) => (
            <div key={o.value} role="option" aria-selected={o.value === value} className={"listbox-item" + (i === active ? " active" : "") + (o.value === value ? " on" : "") + (mono ? " mono" : "")}
              onPointerEnter={() => setActive(i)} onClick={() => pick(o.value)}>
              <span className="grow ellipsis">{o.label}{o.hint && <span className="muted">　{o.hint}</span>}</span>
              {o.value === value && <Check className="tick" />}
            </div>
          ))}
        </div>,
        document.body,
      )}
    </>
  );
}

/** 可输入的下拉框：可以直接打字，也可以从候选里选。候选列表和 Select 用同一套浮层，不用浏览器自带的 datalist（位置、宽度、样式都不受控）。 */
export function Combo({ value, onChange, options, placeholder, id, mono }: {
  value: string; onChange: (v: string) => void; options: string[]; placeholder?: string; id?: string; mono?: boolean;
}) {
  const [open, setOpen] = useState(false);
  const [pos, setPos] = useState<Pos | null>(null);
  const [active, setActive] = useState(-1);
  const box = useRef<HTMLDivElement>(null);
  const input = useRef<HTMLInputElement>(null);
  const list = useRef<HTMLDivElement>(null);
  // 打了字就按字筛；空着或者正好是某个候选时列出全部。
  const q = value.trim().toLowerCase();
  const shown = !q || options.includes(value) ? options : options.filter((o) => o.toLowerCase().includes(q));
  const visible = open && shown.length > 0;

  const close = useCallback(() => setOpen(false), []);
  useLayoutEffect(() => {
    if (!visible || !box.current) return;
    setPos(place(box.current, shown.length * 36 + 8));
  }, [visible, shown.length]);
  useEffect(() => {
    if (!open) return;
    const onDown = (e: PointerEvent) => { if (!box.current?.contains(e.target as Node) && !list.current?.contains(e.target as Node)) close(); };
    // 输入框刚拿到焦点时浏览器会把它滚进视野：这一下滚动只重新定位，不关列表。
    const since = Date.now();
    const onScroll = (e: Event) => {
      if (list.current?.contains(e.target as Node)) return;
      if (Date.now() - since < 400 && box.current) setPos(place(box.current, 200)); else close();
    };
    window.addEventListener("pointerdown", onDown);
    window.addEventListener("scroll", onScroll, true);
    window.addEventListener("resize", close);
    return () => { window.removeEventListener("pointerdown", onDown); window.removeEventListener("scroll", onScroll, true); window.removeEventListener("resize", close); };
  }, [open, close]);

  const pick = (v: string) => { onChange(v); close(); input.current?.focus(); };
  const onKey = (e: KeyboardEvent) => {
    if (e.key === "ArrowDown") { e.preventDefault(); if (!open) { setOpen(true); setActive(-1); } else setActive((a) => Math.min(shown.length - 1, a + 1)); }
    else if (e.key === "ArrowUp" && visible) { e.preventDefault(); setActive((a) => Math.max(0, a - 1)); }
    else if (e.key === "Enter" && visible && shown[active]) { e.preventDefault(); pick(shown[active]); }
    else if (e.key === "Escape" && visible) { e.preventDefault(); e.stopPropagation(); close(); }
    else if (e.key === "Tab") close();
  };

  return (
    <div ref={box} className={"combo" + (visible ? " open" : "")}>
      <input ref={input} id={id} className={"input" + (mono ? " mono" : "")} value={value} placeholder={placeholder} spellCheck={false} autoComplete="off"
        role="combobox" aria-expanded={visible} aria-autocomplete="list"
        onChange={(e) => { onChange(e.target.value); setOpen(true); setActive(-1); }} onFocus={() => setOpen(true)} onClick={() => setOpen(true)} onKeyDown={onKey} />
      {options.length > 0 && <button type="button" className="combo-chev" tabIndex={-1} aria-hidden onClick={() => { setOpen(!open); input.current?.focus(); }}><ChevronDown /></button>}
      {visible && pos && createPortal(
        <div ref={list} className="listbox" role="listbox" style={pos}>
          {shown.map((o, i) => (
            <div key={o} role="option" aria-selected={o === value} className={"listbox-item" + (i === active ? " active" : "") + (o === value ? " on" : "") + (mono ? " mono" : "")}
              onPointerEnter={() => setActive(i)} onClick={() => pick(o)}>
              <span className="grow ellipsis">{o}</span>
              {o === value && <Check className="tick" />}
            </div>
          ))}
        </div>,
        document.body,
      )}
    </div>
  );
}

/** 提示框：悬停或聚焦时在元素上方显示一块说明。 */
export function Tip({ content, children }: { content: ReactNode; children: ReactNode }) {
  const ref = useRef<HTMLSpanElement>(null);
  const [pos, setPos] = useState<{ x: number; y: number; below: boolean } | null>(null);
  const show = () => {
    const r = ref.current?.getBoundingClientRect();
    if (r) setPos({ x: Math.max(120, Math.min(window.innerWidth - 120, r.left + r.width / 2)), y: r.top < 90 ? r.bottom + 8 : r.top - 8, below: r.top < 90 });
  };
  const hide = () => setPos(null);
  return (
    <span ref={ref} className="tip-anchor" onPointerEnter={show} onPointerLeave={hide} onFocus={show} onBlur={hide}>
      {children}
      {pos && createPortal(<div className={"tip" + (pos.below ? " below" : "")} role="tooltip" style={{ left: pos.x, top: pos.y }}>{content}</div>, document.body)}
    </span>
  );
}

/** 标签输入：回车、空格或逗号生成一个标签；也可以直接点已有的标签。 */
export function TagInput({ value, onChange, suggestions, id, placeholder, pattern, invalid, hint, keepCase }: {
  value: string[]; onChange: (v: string[]) => void; suggestions: string[]; id?: string; placeholder?: string;
  /** 自定义校验（默认是标签的规则）；invalid 是不通过时的提示，hint 是建议列表前面的文字。 */
  pattern?: RegExp; invalid?: string; hint?: string; keepCase?: boolean;
}) {
  const t = useT();
  const [draft, setDraft] = useState("");
  const [error, setError] = useState("");
  const add = (raw: string) => {
    const tag = keepCase ? raw.trim() : raw.trim().toLowerCase();
    if (!tag) return;
    if (!(pattern ?? /^[a-z0-9][a-z0-9._-]{0,31}$/).test(tag)) { setError(invalid ?? t("标签只能用字母、数字、点、下划线、连字符")); return; }
    setError("");
    if (!value.includes(tag)) onChange([...value, tag]);
    setDraft("");
  };
  const onKey = (e: KeyboardEvent<HTMLInputElement>) => {
    if (e.key === "Enter" || e.key === " " || e.key === "," || e.key === "，") { e.preventDefault(); add(draft); }
    else if (e.key === "Backspace" && !draft && value.length) onChange(value.slice(0, -1));
  };
  const rest = suggestions.filter((s) => !value.includes(s) && s.includes(draft.trim().toLowerCase()));
  return (
    <div className="col" style={{ gap: 8 }}>
      <div className="tag-input" onClick={(e) => (e.currentTarget.querySelector("input") as HTMLInputElement | null)?.focus()}>
        {value.map((tag) => (
          <span key={tag} className="chip">{tag}<button type="button" aria-label={t("移除标签 {tag}", { tag })} onClick={(e) => { e.stopPropagation(); onChange(value.filter((x) => x !== tag)); }}><X /></button></span>
        ))}
        <input id={id} value={draft} onChange={(e) => { setDraft(e.target.value); setError(""); }} onKeyDown={onKey} onBlur={() => add(draft)}
          placeholder={value.length ? "" : placeholder} spellCheck={false} autoComplete="off" />
      </div>
      {error && <span className="hint" style={{ color: "var(--crit)" }}>{error}</span>}
      {rest.length > 0 && (
        <div className="row wrap" style={{ gap: 4 }}>
          <span className="hint">{hint ?? t("已有标签：")}</span>
          {rest.slice(0, 24).map((s) => <button key={s} type="button" className="tag" onClick={() => add(s)}>+ {s}</button>)}
        </div>
      )}
    </div>
  );
}

/** 选一个数目：两边的按钮加一减一，也能直接输入；输入的数出了范围，离开时改成最接近的。 */
export function Stepper({ value, onChange, min, max, id, label, small }: {
  value: number; onChange: (v: number) => void; min: number; max: number; id?: string; label?: string; small?: boolean;
}) {
  const t = useT();
  const [text, setText] = useState<string | null>(null); // null：没在输入，显示 value
  const clamp = (n: number) => Math.min(max, Math.max(min, n));
  const step = (d: number) => { setText(null); onChange(clamp(value + d)); };
  const type = (s: string) => {
    const v = s.replace(/\D/g, "").slice(0, String(max).length);
    setText(v);
    const n = Number(v);
    if (v && n >= min && n <= max) onChange(n);
  };
  const leave = () => {
    if (text) onChange(clamp(Number(text)));
    setText(null);
  };
  return (
    <span className={"stepper" + (small ? " sm" : "")}>
      <button type="button" title={t("减少")} aria-label={t("减少")} disabled={value <= min} onClick={() => step(-1)}><Minus /></button>
      <input id={id} aria-label={label} className="num" inputMode="numeric" autoComplete="off" value={text ?? String(value)}
        onChange={(e) => type(e.target.value)} onBlur={leave} onFocus={(e) => e.target.select()}
        onKeyDown={(e) => {
          if (e.key === "ArrowUp" || e.key === "ArrowDown") { e.preventDefault(); step(e.key === "ArrowUp" ? 1 : -1); }
          else if (e.key === "Enter") leave();
        }} />
      <button type="button" title={t("增加")} aria-label={t("增加")} disabled={value >= max} onClick={() => step(1)}><Plus /></button>
    </span>
  );
}

// narrow：外面已经有按钮的操作，只在表格窄到把那几格藏起来时才出现在菜单里。
export type MenuItem = { icon: ReactNode; label: string; title?: string; danger?: boolean; narrow?: boolean; disabled?: boolean; onClick: () => void };

/**
 * 一行的“更多”菜单：不常用的操作收在这里，每项都有文字。
 * 用实际内容高度选方向，菜单内单独滚动。弹窗的动画会改变固定定位的坐标系，所以挂到 body。
 */
export function MoreMenu({ label, items, disabled }: { label: string; disabled?: boolean; items: (MenuItem | false | null | undefined | "" | 0)[] }) {
  const [mode, setMode] = useState<"wide" | "narrow" | null>(null);
  const btn = useRef<HTMLButtonElement>(null);
  const box = useRef<HTMLDivElement>(null);
  const list = items.filter((it): it is MenuItem => !!it && (!it.narrow || mode === "narrow"));

  useLayoutEffect(() => {
    if (!mode) return;
    const menu = box.current!, button = btn.current!, vv = window.visualViewport;
    const place = () => {
      const r = button.getBoundingClientRect(), area = menu.parentElement!.getBoundingClientRect();
      // 安全区由外框留出；放大页面或弹出键盘时，只用真正看得见的部分。
      const left = Math.max(area.left, vv?.offsetLeft ?? 0);
      const right = Math.min(area.right, vv ? vv.offsetLeft + vv.width : window.innerWidth);
      const top = Math.max(area.top, vv?.offsetTop ?? 0);
      const bottom = Math.min(area.bottom, vv ? vv.offsetTop + vv.height : window.innerHeight);
      const above = r.top - 6 - top, below = bottom - r.bottom - 6;
      menu.style.maxWidth = Math.max(0, right - left) + "px";
      const up = menu.scrollHeight > below && above > below;
      menu.style.maxHeight = Math.max(0, up ? above : below) + "px";
      menu.style.left = Math.max(left, Math.min(r.right, right) - menu.offsetWidth) - area.left + "px";
      menu.style.top = (up ? r.top - 6 - menu.offsetHeight : r.bottom + 6) - area.top + "px";
    };
    place();
    vv?.addEventListener("resize", place);
    vv?.addEventListener("scroll", place);
    return () => { vv?.removeEventListener("resize", place); vv?.removeEventListener("scroll", place); };
  }, [mode, list.length]);

  useEffect(() => {
    if (!mode) return;
    const close = () => setMode(null);
    const outside = (e: Event) => { if (!box.current?.contains(e.target as Node) && !btn.current?.contains(e.target as Node)) close(); };
    // 在弹窗里打开时，Esc 只关菜单：先于弹窗收到，收下就不往后传。
    const key = (e: globalThis.KeyboardEvent) => { if (e.key === "Escape") { e.stopPropagation(); close(); btn.current?.focus({ preventScroll: true }); } };
    window.addEventListener("pointerdown", outside);
    window.addEventListener("keydown", key, true);
    window.addEventListener("scroll", outside, true);
    window.addEventListener("resize", close);
    return () => { window.removeEventListener("pointerdown", outside); window.removeEventListener("keydown", key, true); window.removeEventListener("scroll", outside, true); window.removeEventListener("resize", close); };
  }, [mode]);
  const toggle = () => {
    if (mode) return setMode(null);
    // 菜单不在表格里面，从按钮读取容器查询的结果，避免宽表格重复列出行内操作。
    setMode(getComputedStyle(btn.current!).getPropertyValue("--row-actions").trim() === "collapsed" ? "narrow" : "wide");
  };
  return (
    <>
      <button ref={btn} type="button" className="btn ghost icon sm" title={label} aria-label={label} aria-haspopup="menu" aria-expanded={!!mode} disabled={disabled} onClick={toggle}><Ellipsis /></button>
      {mode && createPortal(
        <div className="row-menu-area">
          <div ref={box} className="menu row-menu" role="menu" aria-label={label}>
            {list.map((it) => (
              <button key={it.label} type="button" role="menuitem" className={"menu-item" + (it.danger ? " danger" : "")} disabled={it.disabled} title={it.title}
                onClick={() => { setMode(null); it.onClick(); }}>
                {it.icon}<span>{it.label}</span>
              </button>
            ))}
          </div>
        </div>, document.body
      )}
    </>
  );
}
