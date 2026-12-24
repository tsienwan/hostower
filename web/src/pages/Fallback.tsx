// 备用模型：默认模型限流、额度用完、出错或连不上时，Hermes 自己按顺序换下一个，下一轮再试回默认的。
// FallbackList 是排成一列的名单，FallbackBody 是包着它的那一栏（“应用”里配置 Hermes 和智能体的编辑页共用），FallbackField 是智能体的：
// 跟着 Hermes、自己选几个、不用备用。写入和核对在服务端（internal/gateway/fallback.go）。
import { useEffect, useState, type ReactNode } from "react";
import { createPortal } from "react-dom";
import { Link } from "react-router-dom";
import { ArrowDown, ArrowUp, ChevronDown, TriangleAlert, X } from "lucide-react";
import type { AgentCaps, BackupChain, BackupRef, BotCard, BotFallback, ModelRef } from "../api";
import { ts, useT } from "../i18n";
import { usePopUp } from "../popup";
import { CapsHead, CapsNotes, ModelList, ReadAgain, type CapsState } from "./ModelPick";

const MAX = 3; // 和服务端的 maxFallback 一致

/** 供应商的编号；Hermes 里自己加的接口有时写成 custom:<名字>。 */
const bare = (p: string) => p.toLowerCase().replace(/^custom:/, "");
const house = (caps: AgentCaps | null, p: string) => caps?.providers.find((x) => bare(x.id) === bare(p));
const same = (a: ModelRef, b?: ModelRef) => !!b && a.model.toLowerCase() === b.model.toLowerCase() && (!a.provider || !b.provider || bare(a.provider) === bare(b.provider));
/** 交给服务端的只有供应商和模型名，读来的说明不带。 */
export const refs = (list: BackupRef[]): ModelRef[] => list.map(({ provider, model }) => ({ provider, model }));

/** 按顺序的备用模型。不给 onChange 就只是看；main 是默认模型，odd 是另外有几个这里改不了的。 */
export function FallbackList({ s, list, odd, main, onChange }: { s: CapsState; list: BackupRef[]; odd?: number; main?: ModelRef; onChange?: (v: BackupRef[]) => void }) {
  const t = useT();
  const { caps } = s;
  const swap = (i: number, j: number) => { const v = [...list]; [v[i], v[j]] = [v[j], v[i]]; onChange!(v); };
  // 写了自己的接口地址的是另一个接口：名字、供应商和默认的一样也用得上。
  const note = (m: BackupRef) => same(m, main) && !m.url ? t("它就是默认模型，轮到时会跳过。")
    : house(caps, m.provider)?.expired ? t("这一家的登录过期了，重新登录以后才用得上。")
    : !m.url && main?.provider && bare(main.provider) === bare(m.provider) ? t("和默认模型是同一家：那一家出问题时，两个可能都用不了。") : "";
  // 供应商的名字在清单里，还在读的时候先空着，免得先写编号再改成名字。
  const from = (m: BackupRef) => caps || !s.busy ? ts(house(caps, m.provider)?.name ?? m.provider) : "\u00a0";
  const more = (m: BackupRef) => (m.count ?? 1) > 1 ? t("{n} 个接口地址", { n: m.count! }) : m.url && same(m, main) ? t("另一个接口地址") : "";
  return (
    <>
      {(onChange || list.length > 0) && <ol className={"fb-list" + (onChange ? "" : " ro")}>
        {list.map((m, i) => (
          <li key={m.provider + "/" + m.model}>
            <div className="fb-row">
              <span className="fb-n">{i + 1}</span>
              <span className="fb-name"><b>{m.model}</b><small>{from(m)}{more(m) && <> · <span>{more(m)}</span></>}</small></span>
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
      </ol>}
      {!!odd && <span className="hint">{t("另有 {n} 个名字特殊的，这里改不了，原样留着。", { n: odd })}</span>}
    </>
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

/** 备用模型那一栏的内容。打开时要先去取、有时还要去助手那里读：定下来以前只占着地方，读完一次画出来，画出来以后不再收回。 */
export function FallbackBody({ s, children }: { s: CapsState; children: ReactNode }) {
  const t = useT();
  const ready = s.settled && !s.busy;
  const [drawn, setDrawn] = useState(false);
  useEffect(() => {
    if (ready) setDrawn(true);
    else if (s.settled && s.pending) { // 在等人批准，不知道要多久：先画现在知道的。自己提交的一般马上就批准了，等一下再看
      const timer = setTimeout(() => setDrawn(true), 1500);
      return () => clearTimeout(timer);
    }
  }, [ready, s.settled, s.pending]);
  const wait = !drawn && !ready;
  return (
    <div className={"fb-body" + (wait ? " wait" : "")}>
      {children}
      {wait && s.busy && <div className="tune-note fb-ask"><span>{t("正在问助手能用哪些模型，一般几秒钟。")}</span></div>}
    </div>
  );
}

/** Hermes 自己的备用模型没读到时说什么；读到了什么也没有。 */
export function NoChain({ s }: { s: CapsState }) {
  const t = useT();
  if (!s.all) return <CapsNotes s={s} again />;
  return s.caps?.fallback ? null : <div className="tune-note bad"><TriangleAlert size={14} /><span>{t("没读到 Hermes 现在的备用模型。先把它更新到新版本，再重新读取一次。")}</span><ReadAgain s={s} /></div>;
}

/** 编辑页上该显示什么：以读到的为准（用命令改过的也认得）；有一次还没写进去、或者清单是写进去以前读的，才按卡片上的。
 * behind：说好跟着 Hermes，它那里却是空的（empty）或者还是 Hermes 以前的那几个（old），再存一次就跟上。odd 见 FallbackList。 */
export function botFallback(bot: BotCard | undefined, s: CapsState): { value: BotFallback; odd?: number; behind?: "empty" | "old" } {
  const card = bot?.fallback ?? { mode: "follow" as const }, now = bot && s.caps?.bots?.[bot.profile];
  if (!now || bot.job?.backup || (bot.wrote && s.at && Date.parse(s.at) <= Date.parse(bot.wrote))) return { value: card };
  const key = (c?: BackupChain) => JSON.stringify([c?.odd ?? 0, c?.list.map((m) => [bare(m.provider), m.model.toLowerCase()])]);
  const none = !now.list.length && !now.odd;
  if (card.mode === "follow") {
    if (key(now) === key(s.caps?.fallback)) return { value: card };
    if (none || now.late) return { value: card, behind: none ? "empty" : "old" };
  }
  return none ? { value: { mode: "off" } } : { value: { mode: "own", list: now.list }, odd: now.odd };
}

/** 智能体的“备用模型”。value 是现在选的；model 是它自己的默认模型，没选过的跟 Hermes 一样。 */
export function FallbackField({ s, value, odd, behind, model, onChange }: { s: CapsState; value: BotFallback; odd?: number; behind?: "empty" | "old"; model?: ModelRef; onChange: (v: BotFallback) => void }) {
  const t = useT();
  const { caps } = s;
  const main = model ?? (caps?.model ? { provider: caps.provider ?? "", model: caps.model } : undefined);
  const [kept, setKept] = useState<ModelRef[]>([]); // 切到别的又切回来，刚才选的还在
  useEffect(() => { if (value.mode === "own") setKept(value.list ?? []); }, [value]);
  const chain = caps?.fallback;
  const pick = (mode: BotFallback["mode"]) => {
    if (mode === value.mode) return;
    // 第一次自己选：从 Hermes 现在的那几个改起。
    onChange(mode === "own" ? { mode, list: kept.length ? kept : (chain?.list ?? []).filter((m) => m.url || !same(m, main)).slice(0, MAX) } : { mode });
  };
  return (
    <div className="field">
      <label id="bot-fallback">{t("备用模型")}</label>
      <FallbackBody s={s}>
        <div className="seg fb-seg" role="radiogroup" aria-labelledby="bot-fallback">
          {([["follow", t("跟着 Hermes")], ["own", t("自己选")], ["off", t("不用备用")]] as const).map(([k, label]) => (
            <button key={k} type="button" role="radio" aria-checked={value.mode === k} className={value.mode === k ? "on" : ""} onClick={() => pick(k)}>{label}</button>
          ))}
        </div>
        {value.mode === "own" ? <FallbackList s={s} list={value.list ?? []} odd={odd} main={main} onChange={(list) => onChange({ mode: "own", list })} />
          : value.mode === "follow" && (!chain ? <NoChain s={s} />
            : chain.list.length || chain.odd ? <FallbackList s={s} list={chain.list} odd={chain.odd} main={main} />
            : <div className="tune-note"><span>{t("Hermes 还没设备用模型。")} <Link to={"/apps?tab=installed&host=" + encodeURIComponent(s.host)}>{t("去应用里设")}</Link></span></div>)}
        {behind && value.mode === "follow" && <span className="hint">{behind === "old" ? t("它现在用的还是 Hermes 以前的那几个，保存以后就和 Hermes 一样。") : t("它现在还没有这几个，保存以后就和 Hermes 一样。")}</span>}
        <span className="hint">{value.mode === "off" ? t("默认模型用不了时直接报错，不换别的。") : t("默认模型限流、额度用完、出错或连不上时，按顺序换下一个；下一条消息再先试默认的。")}</span>
      </FallbackBody>
    </div>
  );
}
