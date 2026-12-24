// 备用模型：默认模型限流、额度用完、出错或连不上时，Hermes 自己按顺序换下一个，下一轮再试回默认的。
// FallbackList 是排成一列的名单（“应用”里配置 Hermes 和智能体的编辑页共用），FallbackField 是智能体的那一栏：
// 跟着 Hermes、自己选几个、不用备用。写入和核对在服务端（internal/gateway/fallback.go）。
import { useEffect, useState } from "react";
import { createPortal } from "react-dom";
import { Link } from "react-router-dom";
import { ArrowDown, ArrowUp, ChevronDown, X } from "lucide-react";
import type { AgentCaps, BotCard, BotFallback, ModelRef } from "../api";
import { ts, useT } from "../i18n";
import { usePopUp } from "../popup";
import { CapsHead, CapsNotes, ModelList, type CapsState } from "./ModelPick";

const MAX = 3; // 和服务端的 maxFallback 一致

/** 供应商的编号；Hermes 里自己加的接口有时写成 custom:<名字>。 */
const bare = (p: string) => p.toLowerCase().replace(/^custom:/, "");
const house = (caps: AgentCaps | null, p: string) => caps?.providers.find((x) => bare(x.id) === bare(p));
const same = (a: ModelRef, b?: ModelRef) => !!b && a.model.toLowerCase() === b.model.toLowerCase() && (!a.provider || !b.provider || bare(a.provider) === bare(b.provider));

/** 按顺序的备用模型。不给 onChange 就只是看；main 是默认模型。 */
export function FallbackList({ s, list, main, onChange }: { s: CapsState; list: ModelRef[]; main?: ModelRef; onChange?: (v: ModelRef[]) => void }) {
  const t = useT();
  const { caps } = s;
  const swap = (i: number, j: number) => { const v = [...list]; [v[i], v[j]] = [v[j], v[i]]; onChange!(v); };
  const note = (m: ModelRef) => same(m, main) ? t("它就是默认模型，轮到时会跳过。")
    : house(caps, m.provider)?.expired ? t("这一家的登录过期了，重新登录以后才用得上。")
    : main?.provider && bare(main.provider) === bare(m.provider) ? t("和默认模型是同一家：那一家出问题时，两个可能都用不了。") : "";
  return (
    <ol className={"fb-list" + (onChange ? "" : " ro")}>
      {list.map((m, i) => (
        <li key={m.provider + "/" + m.model}>
          <div className="fb-row">
            <span className="fb-n">{i + 1}</span>
            <span className="fb-name"><b>{m.model}</b><small>{ts(house(caps, m.provider)?.name ?? m.provider)}</small></span>
            {onChange && <span className="fb-acts">
              {list.length > 1 && <>
                <button type="button" disabled={i === 0} title={t("上移")} aria-label={t("上移") + " " + m.model} onClick={() => swap(i, i - 1)}><ArrowUp /></button>
                <button type="button" disabled={i === list.length - 1} title={t("下移")} aria-label={t("下移") + " " + m.model} onClick={() => swap(i, i + 1)}><ArrowDown /></button>
              </>}
              <button type="button" title={t("移除")} aria-label={t("移除") + " " + m.model} onClick={() => onChange(list.filter((_, k) => k !== i))}><X /></button>
            </span>}
          </div>
          {note(m) && <span className="hint">{note(m)}</span>}
        </li>
      ))}
      {onChange && list.length < MAX && <li><AddFallback s={s} n={list.length + 1} main={main} list={list} onPick={(m) => onChange([...list, m])} /></li>}
    </ol>
  );
}

/** 名单最后面的空位：点开挑一个，挑好了这一行就变成它。 */
function AddFallback({ s, n, main, list, onPick }: { s: CapsState; n: number; main?: ModelRef; list: ModelRef[]; onPick: (m: ModelRef) => void }) {
  const t = useT();
  const [open, setOpen] = useState(false);
  const { btn, pop } = usePopUp(open, () => setOpen(false), { side: "left", drop: true });
  const taken = (model: string, provider: string) => same({ model, provider }, main) ? t("默认模型") : list.some((m) => same({ model, provider }, m)) ? t("已经选了") : undefined;
  return (
    <>
      <button ref={btn} type="button" className={"fb-row fb-add" + (open ? " open" : "")} aria-haspopup="dialog" aria-expanded={open} onClick={() => { if (!open) s.refresh(); setOpen(!open); }}>
        <span className="fb-n">{n}</span><span className="fb-name">{n === 1 ? t("选一个备用模型") : t("再加一个")}</span><ChevronDown size={15} />
      </button>
      {open && createPortal(
        <div ref={pop} className="tune-pop over" role="dialog" aria-label={t("备用模型")}>
          <div className="tune-sec tune-models">
            <CapsHead s={s} title={t("备用模型")} />
            <CapsNotes s={s} />
            {s.all && <ModelList s={s} taken={taken} onPick={(model, provider) => { onPick({ provider: provider || s.caps?.provider || "", model }); setOpen(false); btn.current?.focus(); }} />}
          </div>
        </div>,
        document.body,
      )}
    </>
  );
}

/** 编辑页上该显示什么。清单里读到它和 Hermes 不一样时以读到的为准（用命令改过的也认得），除非是保存以前读的。
 * behind：说好跟着 Hermes，它那里却是空的，再存一次就跟上。 */
export function botFallback(bot: BotCard | undefined, s: CapsState): { value: BotFallback; behind?: boolean } {
  const card = bot?.fallback, own = bot && s.caps?.own?.[bot.profile];
  if (own && (!card || (!!s.at && Date.parse(s.at) > Date.parse(bot.at ?? "")))) {
    if (own.length) return { value: { mode: "own", list: own } };
    if (!card) return { value: { mode: "off" } };
    if (card.mode === "follow") return { value: card, behind: true };
  }
  return { value: card ?? { mode: "follow" } };
}

/** 智能体的“备用模型”。value 是现在选的；model 是它自己的默认模型，没选过的跟 Hermes 一样。 */
export function FallbackField({ s, value, behind, known, model, onChange }: { s: CapsState; value: BotFallback; behind?: boolean; known: boolean; model?: ModelRef; onChange: (v: BotFallback) => void }) {
  const t = useT();
  const { caps } = s;
  const main = model ?? (caps?.model ? { provider: caps.provider ?? "", model: caps.model } : undefined);
  const [kept, setKept] = useState<ModelRef[]>([]); // 切到别的又切回来，刚才选的还在
  useEffect(() => { if (value.mode === "own") setKept(value.list ?? []); }, [value]);
  const pick = (mode: BotFallback["mode"]) => {
    if (mode === value.mode) return;
    // 第一次自己选：从 Hermes 现在的那几个改起。
    onChange(mode === "own" ? { mode, list: kept.length ? kept : (caps?.fallback ?? []).filter((m) => !same(m, main)).slice(0, MAX) } : { mode });
  };
  const chain = caps?.fallback;
  return (
    <div className="field">
      <label id="bot-fallback">{t("备用模型")}</label>
      {/* 还不知道它现在是哪一种时先不画选项：读到以后再跳过去会晃一下 */}
      {(known || s.all || (s.fresh && !s.busy)) && (
        <div className="seg fb-seg" role="radiogroup" aria-labelledby="bot-fallback">
          {([["follow", t("跟着 Hermes")], ["own", t("自己选")], ["off", t("不用备用")]] as const).map(([k, label]) => (
            <button key={k} type="button" role="radio" aria-checked={value.mode === k} className={value.mode === k ? "on" : ""} onClick={() => pick(k)}>{label}</button>
          ))}
        </div>
      )}
      {value.mode === "own" ? <FallbackList s={s} list={value.list ?? []} main={main} onChange={(list) => onChange({ mode: "own", list })} />
        : value.mode === "follow" && (!s.all ? <CapsNotes s={s} />
          : !chain ? <span className="hint">{t("没读到 Hermes 现在的备用模型。先把它更新到新版本，再重新读取一次。")}</span>
          : chain.length ? <FallbackList s={s} list={chain} main={main} />
          : <span className="hint">{t("Hermes 还没设备用模型。")} <Link to={"/apps?tab=installed&host=" + encodeURIComponent(s.host)}>{t("去应用里设")}</Link></span>)}
      {behind && value.mode === "follow" && !!chain?.length && <span className="hint">{t("它现在还没有这几个，保存以后就和 Hermes 一样。")}</span>}
      <span className="hint">{value.mode === "off" ? t("默认模型用不了时直接报错，不换别的。") : t("默认模型限流、额度用完、出错或连不上时，按顺序换下一个；下一条消息再先试默认的。")}</span>
    </div>
  );
}
