// 会话里选模型和思考强度：输入框下面的一个小按钮，点开是一张小面板。选的只对这个会话里接下来的消息生效，
// 不改助手自己的设置；不选就跟随它自己的设置。上次给这种助手选的会记在这个浏览器里，下次新会话直接带上。
// 能选什么见 ModelPick。清单里没有的模型和档位选不了；以前选过、现在不支持的自动退回跟随它的设置。
import { useEffect, useState } from "react";
import { createPortal } from "react-dom";
import { ChevronDown } from "lucide-react";
import type { ChatPeer, ChatTune } from "../api";
import { ts, useT } from "../i18n";
import { popWidth, usePopUp } from "../popup";
import { title } from "./AgentCrew";
import { both, CapsHead, CapsNotes, effortName, findModel, ModelList, useCaps, type CapsState } from "./ModelPick";

export { effortName };
const order = Object.keys(effortName);

const KEY = "hostower.chat.tune";
const readAll = (): Record<string, ChatTune> => { try { return JSON.parse(localStorage.getItem(KEY) || "{}") ?? {}; } catch { return {}; } };
export const recallTune = (kinds: string): ChatTune => readAll()[kinds] ?? {};
export function rememberTune(kinds: string, v: ChatTune) {
  const all = readAll();
  if (v.model || v.effort) all[kinds] = v; else delete all[kinds];
  try { localStorage.setItem(KEY, JSON.stringify(all)); } catch { /* 存不下就算了 */ }
}

/** 思考强度排几列：一行放得下就一行；放不下就分行，多分一行能正好排满的就多分一行。w 是这一排的宽度。 */
export function levelCols(names: string[], w: number): number {
  const wide = Math.max(...names.map((s) => [...s].reduce((n, c) => n + (c > "\u2e7f" ? 12.5 : 7), 0))) + 14;
  const n = names.length, rows = Math.ceil(n / Math.max(1, Math.floor(w / wide)));
  return Math.ceil(n / (rows > 1 && n % rows && n % (rows + 1) === 0 ? rows + 1 : rows));
}

export function TunePicker({ who, ...p }: { who: ChatPeer[]; value: ChatTune; onChange: (v: ChatTune) => void }) {
  const s = useCaps(who);
  return who.length ? <Tune s={s} {...p} /> : null;
}

/** 清单已经在外面读着的（智能体的编辑页，备用模型用的是同一份）直接用这个。 */
export function Tune({ s, value, onChange }: { s: CapsState; value: ChatTune; onChange: (v: ChatTune) => void }) {
  const t = useT();
  const { kind, caps, all, now } = s;
  const [open, setOpen] = useState(false);
  const { btn, pop } = usePopUp(open, () => setOpen(false));
  const show = () => { setOpen(true); s.refresh(); };

  const chosen = findModel(caps, value);
  // 思考强度：选了模型按那个模型的；没选按它自己设置的模型；还没读到清单时，只能给这种助手认的全部档位。
  const cli = now.reduce<string[] | null>((acc, i) => { const e = i?.caps ? i.caps.follow : i?.efforts ?? []; return acc ? both(acc, e) : e; }, null) ?? [];
  const levels: string[] | null = value.model ? (chosen ? chosen.efforts : now[0]?.efforts ?? []) : caps ? caps.follow : cli;

  // 以前选过、这个助手现在不支持的：退回跟随它的设置。
  useEffect(() => {
    if (!all) return;
    if (value.model && kind && !chosen && !caps?.open) onChange({ effort: caps?.follow.includes(value.effort ?? "") ? value.effort : undefined });
    else if (value.effort && !(levels ?? []).includes(value.effort)) onChange({ ...value, effort: undefined });
  }, [all, caps, value]); // eslint-disable-line react-hooks/exhaustive-deps

  const wide = popWidth();
  const pick = (model?: string, provider?: string, efforts?: string[] | null) =>
    onChange({ model, provider: (kind === "hermes" && provider) || undefined, effort: value.effort && (!efforts || efforts.includes(value.effort)) ? value.effort : undefined });
  const label = [value.model, value.effort && t("思考：{level}", { level: t(effortName[value.effort] ?? value.effort) })].filter(Boolean).join(" · ");
  const name = kind ? title(kind) : "";
  const steps = levels?.length ? ["", ...order.filter((e) => levels.includes(e))] : [];
  const stepName = (e: string) => (e ? t(effortName[e]) : t("默认@@思考"));
  return (
    <>
      <button ref={btn} type="button" className={"chat-tune" + (open ? " open" : "")} aria-haspopup="dialog" aria-expanded={open} title={label || t("模型和思考强度")} onClick={() => (open ? setOpen(false) : show())}>
        <span><b>{value.model || t("默认模型")}</b>{value.effort && <i>{t(effortName[value.effort] ?? value.effort)}</i>}</span><ChevronDown size={13} />
      </button>
      {open && createPortal(
        <div ref={pop} className="tune-pop" role="dialog" aria-label={t("模型和思考强度")}>
          <div className="tune-sec tune-models">
            <CapsHead s={s} title={t("模型")} />
            <CapsNotes s={s} />
            {!kind && <span className="tune-hint">{t("几种助手一起问时，各用各的模型。")}</span>}
            <ModelList s={s} value={value} follow={() => pick(undefined, undefined, caps?.follow)} onPick={pick} />
            {caps?.open && <span className="tune-hint">{kind === "claude" && caps.provider === "anthropic" ? t("Claude Code 报不出清单，这里列的是 Anthropic 现在提供的；你的订阅不包含的，发送后它会报错。") : t("{agent} 报不出清单，这里按 {provider} 公开的目录列，以供应商的文档为准。", { agent: name, provider: ts(caps.providers[0]?.name ?? "") })}</span>}
          </div>
          {(caps?.login !== "out" || !!levels?.length) && <div className="tune-sec">
            <div className="tune-head"><span className="tune-title">{t("思考强度")}</span></div>
            {levels === null ? <span className="tune-hint">{t("助手没报出这个模型支持哪几档，跟随它自己的设置。")}</span>
              : levels.length === 0 ? <span className="tune-hint">{t(value.model ? "这个模型不能调思考强度。" : "它现在用的模型不能调思考强度。")}</span>
              : <div className="tune-levels" role="radiogroup" aria-label={t("思考强度")} style={{ gridTemplateColumns: `repeat(${levelCols(steps.map(stepName), wide - 34)}, minmax(0, 1fr))` }}>
                {steps.map((e) => (
                  <button key={e} type="button" role="radio" aria-checked={(value.effort ?? "") === e} className={(value.effort ?? "") === e ? "on" : ""} onClick={() => onChange({ ...value, effort: e || undefined })}>
                    {stepName(e)}
                  </button>
                ))}
              </div>}
            {kind && !all && !!s.error && levels !== null && levels.length > 0 && <span className="tune-hint">{t("没读到清单，选了这个模型不支持的档位，发送后会报错。")}</span>}
          </div>}
        </div>,
        document.body,
      )}
    </>
  );
}
