// 会话里选模型和思考强度：输入框下面的一个小按钮，点开是一张小面板。选的只对这个会话里接下来的消息生效，
// 不改助手自己的设置；不选就跟随它自己的设置。上次给这种助手选的会记在这个浏览器里，下次新会话直接带上。
import { useEffect, useLayoutEffect, useMemo, useRef, useState } from "react";
import { createPortal } from "react-dom";
import { Brain, Check, ChevronDown } from "lucide-react";
import { api, type ChatTune } from "../api";
import { cached, remember } from "../cache";
import { useT } from "../i18n";
import { title } from "./AgentCrew";

type Info = { efforts: string[]; providers: Record<string, string[]> };
/** provider、model 是这个助手在面板上配的供应商和模型；自己登录的不知道。 */
export type TuneWho = { host: string; kind: string; provider?: string; model?: string };

export const effortName: Record<string, string> = { none: "不思考", low: "低@@思考", medium: "中@@思考", high: "高@@思考", xhigh: "很高@@思考", max: "最高@@思考" };

const KEY = "hostower.chat.tune";
const readAll = (): Record<string, ChatTune> => { try { return JSON.parse(localStorage.getItem(KEY) || "{}") ?? {}; } catch { return {}; } };
export const recallTune = (kinds: string): ChatTune => readAll()[kinds] ?? {};
export function rememberTune(kinds: string, v: ChatTune) {
  const all = readAll();
  if (v.model || v.effort) all[kinds] = v; else delete all[kinds];
  try { localStorage.setItem(KEY, JSON.stringify(all)); } catch { /* 存不下就算了 */ }
}

// 模型名和字符范围跟服务端一致（apps.ValidModel）。
const validModel = (m: string) => /^[A-Za-z0-9._:/@~[\]][A-Za-z0-9._:/@~[\]-]{0,119}$/.test(m);

// 自己登录的助手，默认用的就是它自家的模型。
const home: Record<string, string> = { claude: "anthropic", codex: "openai" };

/** 一种助手的模型候选。在面板上配过供应商的只列那一家的；自己登录的列它自家的；都不知道就各家列几个常用的，注明是哪家的。 */
function modelsFor(kind: string, provider: string | undefined, info: Info | undefined): { value: string; hint?: string }[] {
  if (!info) return [];
  const known = info.providers[provider || home[kind] || ""];
  // OpenClaw 的模型名要带供应商；面板配的那一家在它那里叫 hostower。
  if (kind === "openclaw") {
    if (known) return known.map((m) => ({ value: "hostower/" + m }));
    return ["anthropic", "openai"].flatMap((p) => (info.providers[p] ?? []).slice(0, 8).map((m) => ({ value: p + "/" + m })));
  }
  if (known) return known.map((m) => ({ value: m }));
  const seen = new Set<string>(); // 同一个模型几家都有时只列一次
  return Object.entries(info.providers).flatMap(([p, list]) => list.slice(0, 4).map((m) => ({ value: m, hint: p }))).filter((m) => !seen.has(m.value) && seen.add(m.value));
}

export function TunePicker({ who, value, onChange }: { who: TuneWho[]; value: ChatTune; onChange: (v: ChatTune) => void }) {
  const t = useT();
  const kinds = [...new Set(who.map((w) => w.kind))];
  const kind = kinds.length === 1 ? kinds[0] : "";
  const sig = kinds.join();
  const [infos, setInfos] = useState<Record<string, Info>>({});
  const [open, setOpen] = useState(false);
  const [q, setQ] = useState("");
  const btn = useRef<HTMLButtonElement>(null);
  const pop = useRef<HTMLDivElement>(null);

  useEffect(() => {
    let on = true;
    for (const k of sig.split(",").filter(Boolean)) {
      const hit = cached<Info>("agents:models:" + k);
      if (hit) { setInfos((m) => ({ ...m, [k]: hit })); continue; }
      api.agentModels(k).then((r) => { remember("agents:models:" + k, r); if (on) setInfos((m) => ({ ...m, [k]: r })); }).catch(() => {});
    }
    return () => { on = false; };
  }, [sig]);

  // 几种助手一起问时，只列它们都认的档位。面板给 OpenClaw 配的模型没有声明能思考，它不让调。
  const fixed = who.some((w) => w.kind === "openclaw" && w.provider);
  const efforts = fixed ? [] : kinds.reduce<string[] | null>((acc, k) => { const e = infos[k]?.efforts ?? []; return acc ? acc.filter((x) => e.includes(x)) : e; }, null) ?? [];
  const providers = new Set(who.map((w) => w.provider ?? ""));
  const provider = providers.size === 1 ? [...providers][0] || undefined : undefined;
  const models = useMemo(() => modelsFor(kind, provider, infos[kind]), [kind, provider, infos]);
  const own = who.length === 1 ? who[0].model : undefined; // 它自己设置的模型，知道就写出来

  const place = () => {
    const b = btn.current?.getBoundingClientRect(), el = pop.current;
    if (!b || !el) return;
    const vw = document.documentElement.clientWidth, w = vw < 480 ? vw - 20 : 340;
    el.style.width = w + "px";
    el.style.left = Math.max(10, Math.min(b.left, vw - w - 10)) + "px";
    el.style.bottom = window.innerHeight - b.top + 8 + "px";
    el.style.maxHeight = Math.max(180, b.top - 20) + "px";
  };
  useLayoutEffect(() => { if (open) place(); });
  useEffect(() => {
    if (!open) return;
    const close = () => { setOpen(false); setQ(""); };
    const down = (e: PointerEvent) => { if (!btn.current?.contains(e.target as Node) && !pop.current?.contains(e.target as Node)) close(); };
    const key = (e: KeyboardEvent) => { if (e.key === "Escape") { e.stopPropagation(); close(); btn.current?.focus(); } };
    const move = () => requestAnimationFrame(place);
    window.addEventListener("pointerdown", down);
    window.addEventListener("keydown", key, true);
    window.addEventListener("resize", move);
    window.visualViewport?.addEventListener("resize", move);
    return () => {
      window.removeEventListener("pointerdown", down); window.removeEventListener("keydown", key, true);
      window.removeEventListener("resize", move); window.visualViewport?.removeEventListener("resize", move);
    };
  }, [open]);

  if (!kinds.length) return null;
  const typed = q.trim();
  const shown = typed ? models.filter((m) => m.value.toLowerCase().includes(typed.toLowerCase())) : models;
  const extra = value.model && !typed && !models.some((m) => m.value === value.model) ? value.model : "";
  const pick = (model: string) => { onChange({ ...value, model: model || undefined }); setQ(""); };
  const label = [value.model, value.effort && t("思考：{level}", { level: t(effortName[value.effort] ?? value.effort) })].filter(Boolean).join(" · ");
  const row = (v: string, name: string, hint?: string) => {
    const on = (value.model ?? "") === v;
    return (
      <button key={v + name} type="button" role="option" aria-selected={on} className={"tune-row" + (on ? " on" : "")} onClick={() => pick(v)}>
        <span className={v ? "mono" : ""}>{name}</span>{hint && <i>{hint}</i>}{on && <Check size={14} />}
      </button>
    );
  };
  return (
    <>
      <button ref={btn} type="button" className={"chat-tune" + (label ? " set" : "") + (open ? " open" : "")} aria-haspopup="dialog" aria-expanded={open} title={t("模型和思考强度")} onClick={() => setOpen(!open)}>
        <Brain size={13} /><span>{label || t("默认模型")}</span><ChevronDown size={12} />
      </button>
      {open && createPortal(
        <div ref={pop} className="tune-pop" role="dialog" aria-label={t("模型和思考强度")}>
          <div className="tune-sec">
            <span className="tune-title">{t("思考强度")}</span>
            {efforts.length > 0 ? (
              <div className={"tune-levels" + (efforts.length === 5 ? " six" : "")} role="radiogroup" aria-label={t("思考强度")}>
                {["", ...efforts].map((e) => (
                  <button key={e} type="button" role="radio" aria-checked={(value.effort ?? "") === e} className={(value.effort ?? "") === e ? "on" : ""} onClick={() => onChange({ ...value, effort: e || undefined })}>
                    {e ? t(effortName[e] ?? e) : t("默认@@思考")}
                  </button>
                ))}
              </div>
            ) : <span className="tune-hint">{fixed ? t("在面板上给 OpenClaw 配的模型调不了思考强度。") : t("加载中…")}</span>}
          </div>
          <div className="tune-sec tune-models">
            <span className="tune-title">{t("模型")}</span>
            {kind ? <>
              <input className="input mono" value={q} onChange={(e) => setQ(e.target.value)} placeholder={t("搜索，或直接输入模型名")} aria-label={t("模型")} spellCheck={false} autoComplete="off"
                onKeyDown={(e) => { if (e.key === "Enter" && validModel(typed)) { e.preventDefault(); pick(shown.length === 1 ? shown[0].value : typed); } }} />
              <div className="tune-list" role="listbox" aria-label={t("模型")}>
                {!typed && row("", own ? t("跟随助手的设置（{model}）", { model: own }) : t("跟随助手的设置"))}
                {extra && row(extra, extra)}
                {shown.map((m) => row(m.value, m.value, m.hint))}
                {typed && validModel(typed) && !shown.some((m) => m.value === typed) && row(typed, t("用“{model}”", { model: typed }))}
              </div>
              <span className="tune-hint">{t("要选 {agent} 已经登录的供应商有的模型。", { agent: title(kind) })}</span>
            </> : <span className="tune-hint">{t("几种助手一起问时，各用各的模型。")}</span>}
          </div>
        </div>,
        document.body,
      )}
    </>
  );
}
