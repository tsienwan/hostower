// 新建和修改智能体：起名字、挑头像、写设定，点一下就在 Hermes 里建好，接着直接和它聊。
// 叫什么、什么性格、管哪些事、哪些事要先问，全由所有者自己写，这里只给一份空的提纲，不预设任何智能体。
// 新建、修改、删除在服务端都是普通请求（internal/gateway/bots.go），照常判级和审批；删除是高危，就地输入主机名确认。
import { useEffect, useMemo, useState } from "react";
import { Link, useNavigate, useSearchParams } from "react-router-dom";
import { ArrowLeft, Check, Dices, ListPlus, LoaderCircle, Palette, Trash2, TriangleAlert } from "lucide-react";
import { api, type BotCard, type BotFallback, type ChatPeer, type ChatTune, type CrewInfo } from "../api";
import { backAfterApproval, fail, toast, useStore } from "../store";
import { Select } from "../controls";
import { askConfirm } from "../dialogs";
import { VerifyCancelled, withVerify } from "../verify";
import { afterSubmit, approveHere, canApproveHere } from "../quick";
import { ts, useT } from "../i18n";
import { Modal } from "../ui";
import { BotFace, faceColor, faceColors, faceShapes, parseFace, randomFace } from "./BotFace";
import { Tune } from "./ChatTune";
import { botFallback, FallbackField, refs } from "./Fallback";
import { useCaps } from "./ModelPick";
import type { HostCrew } from "./Agents";
import { nextBot, nextOpen } from "./MainAgent";

export const botID = (b: { host: string; profile: string }) => b.host + "/" + b.profile;
export const botJobOpen = (b?: BotCard) => b?.job?.state === "pending" || b?.job?.state === "running";
/** 删除、修改：由列表和编辑页共用。提交以后要批准的就地弹框。 */
export function useBotDelete(setInfo: (r: CrewInfo) => void) {
  const t = useT();
  const nav = useNavigate();
  const hosts = useStore((s) => s.hosts);
  return async (b: BotCard, done?: () => void) => {
    const gone = !hosts.some((h) => h.name === b.host);
    const never = !b.ready && b.job?.state === "denied";
    if (!(await askConfirm(gone || never ? t("把 {name} 从列表里移走？", { name: b.name })
      : t("删除 {name}？它的记忆、会话和技能会一起删掉，找不回来。你和它的聊天记录还留在这里。", { name: b.name }), { confirmLabel: gone || never ? t("移走") : t("删除"), danger: true }))) return;
    try {
      const r = await withVerify(() => api.deleteBot(b.host, b.profile, gone));
      setInfo(await api.crew());
      done?.();
      if (r.requests.length) await afterSubmit(nav, r.requests, { stay: true });
      else toast(t("已移走"));
    } catch (e) { if (!(e instanceof VerifyCancelled)) fail(e); }
  };
}

export function BotEditor({ id, crews, loading, info, setInfo, close }: { id: string; crews: Record<string, HostCrew>; loading: boolean; info: CrewInfo | null; setInfo: (r: CrewInfo) => void; close: () => void }) {
  const t = useT();
  const nav = useNavigate();
  const owner = useStore((s) => s.boot?.user?.role === "owner");
  const hosts = useStore((s) => s.hosts);
  const bot = info?.bots.find((b) => botID(b) === id);
  const doing = useStore((s) => s.requests.find((r) => r.id === bot?.job?.request));
  // 新建时先留在这一页看着它建好；made 是刚提交的那一个。
  const [made, setMade] = useState("");
  const making = info?.bots.find((b) => botID(b) === made);
  const homes = useMemo(() => Object.entries(crews).flatMap(([host, c]) => c.hermes.map((container) => ({ host, container, online: !!hosts.find((h) => h.name === host)?.status.online })))
    .sort((a, b) => Number(b.online) - Number(a.online)), [crews, hosts]);
  const [home, setHome] = useState("");
  const at = homes.find((h) => h.host + "/" + h.container === home) ?? homes[0];
  const [name, setName] = useState("");
  const [duty, setDuty] = useState("");
  const [persona, setPersona] = useState("");
  const [face, setFace] = useState(() => randomFace());
  const [tune, setTune] = useState<ChatTune>({});
  const [backup, setBackup] = useState<BotFallback | null>(null); // 备用模型；空表示这次没动过
  const [dress, setDress] = useState(false); // 手机上挑形状和颜色的弹窗
  const [busy, setBusy] = useState(false);
  // 建好以后当主 Agent：还没有主 Agent 时默认要，第一个建的就是。
  const [params] = useSearchParams();
  const [asked, setAsked] = useState<boolean | null>(params.has("main") || null);
  const asMain = asked ?? (!!info && !info.main && !nextOpen(info));
  const isMain = !!bot && info?.main?.host === bot.host && info.main.profile === bot.profile;
  const [together, setTogether] = useState(false); // 刚交上去的这一次，新建的同时要接成主 Agent
  const linking = nextBot(info), makingNext = together && !!made && !!linking && botID(linking) === made;
  const fill = (b: BotCard) => { setName(b.name); setDuty(b.duty ?? ""); setPersona(b.persona ?? ""); setFace(b.face); setTune({ model: b.model, effort: b.effort, provider: b.provider }); setBackup(null); };
  useEffect(() => { if (bot) fill(bot); }, [bot?.host, bot?.profile, bot?.at]); // eslint-disable-line react-hooks/exhaustive-deps
  const host = bot ?? at;
  const where = host?.host, container = host?.container ?? "";
  const who = useMemo<ChatPeer[]>(() => (owner && where ? [{ host: where, kind: "hermes", container }] : []), [owner, where, container]);
  // 备用模型一打开就要显示现在是哪几个，不等点开再读。
  const caps = useCaps(who, !!hosts.find((h) => h.name === where)?.status.online);
  const shown = botFallback(bot ?? undefined, caps);
  const removeBot = useBotDelete(setInfo);
  const chat = (b: BotCard) => nav("/agents?with=" + encodeURIComponent(b.host + "/hermes/" + b.profile), { replace: true });
  const done = !!making?.ready && !(makingNext && nextOpen(info));
  useEffect(() => {
    if (!done) return;
    if (makingNext) toast(t("{name} 建好了，但没接上 Hostower，还不是主 Agent。到“团队”里再试一次。", { name: making!.name }), "err");
    chat(making!);
  }, [done]); // eslint-disable-line react-hooks/exhaustive-deps

  const save = async () => {
    setBusy(true);
    const old = bot ?? making;
    // 没动过备用模型就不带：Hermes 里现在是什么就留着什么。没跟上的带上，这次一起补上。
    const next = backup ?? (caps.settled && shown.behind ? shown.value : undefined);
    const body = { name: name.trim(), duty: duty.trim(), persona: persona.trim(), face, ...tune, main: (!old?.ready && asMain) || undefined, fallback: next && { ...next, list: next.list && refs(next.list) } };
    try {
      const r = await withVerify(() => (old ? api.updateBot(old.host, old.profile, body) : api.createBot({ host: at!.host, container: at!.container, ...body })));
      const fresh = !old?.ready;
      if (fresh && r.bot) { setMade(botID(r.bot)); setTogether(!!body.main); setAsked(asMain); }
      setInfo(await api.crew());
      await afterSubmit(nav, r.requests, { stay: true });
      if (!fresh) { toast(t("已保存")); close(); }
    } catch (e) { if (!(e instanceof VerifyCancelled)) fail(e); } finally { setBusy(false); }
  };

  const back = <button className="btn sm" onClick={close}><ArrowLeft />{t("返回")}</button>;
  if (!owner) return <div className="bot-none"><span className="muted">{t("只有所有者能新建智能体。")}</span>{back}</div>;
  if (id && !bot) return <div className="bot-none"><span className="muted">{info ? t("没有这个智能体，可能已经删掉了。") : t("加载中…")}</span>{info && back}</div>;
  if (!id && !at && !made) {
    return (
      <div className="bot-none">
        <BotFace face={face} size={96} live follow />
        <b>{loading ? t("正在看哪台主机上有 Hermes…") : t("先装一个 Hermes")}</b>
        {!loading && <span className="muted">{t("智能体住在容器版的 Hermes 里。现在还没有哪台主机装了它。")}</span>}
        {!loading && <div className="row" style={{ gap: 8 }}>{back}<Link className="btn primary" to="/apps">{t("去应用里安装")}</Link></div>}
      </div>
    );
  }
  const job = (making ?? bot)?.job;
  if (making && (botJobOpen(making) || making.ready)) return <Making b={making} main={makingNext} />;

  const waiting = bot?.job?.state === "pending" && doing?.state !== "running";
  const failed = job && !botJobOpen(making ?? bot) ? job : undefined;
  return (
    <div className="bot-ed">
      {/* 主按钮和标题一行，往下滑也一直在，不用滑到底才找得到 */}
      <div className="bot-ed-head">{back}<h2>{bot ? t("设定 {name}", { name: bot.name }) : t("新建智能体")}</h2>
        <button className="btn primary" disabled={busy || !name.trim() || botJobOpen(bot)} onClick={save}>{busy ? <LoaderCircle className="spin" /> : <Check />}{bot?.ready ? t("保存") : t("新建@@智能体")}</button>
      </div>
      <aside className="card bot-look">
        <div className="bot-stage"><BotFace face={face} size={116} live follow /></div>
        <b className="bot-look-name">{name.trim() || t("还没起名字")}</b>
        <FacePick face={face} onPick={setFace} />
        <div className="bot-acts">
          <button type="button" className="btn ghost sm bot-dress" onClick={() => setDress(true)}><Palette />{t("换个样子")}</button>
          <button type="button" className="btn ghost sm" onClick={() => setFace(randomFace(face))}><Dices />{t("随机换一个")}</button>
        </div>
        {dress && <Modal title={t("换个样子")} onClose={() => setDress(false)} footer={<button className="btn primary" onClick={() => setDress(false)}><Check />{t("完成")}</button>}>
          <div className="bot-look bot-dressing"><div className="bot-stage"><BotFace face={face} size={96} live /></div><FacePick face={face} onPick={setFace} /></div>
        </Modal>}
      </aside>
      <div className="card bot-form">
        {failed && (
          <div className="note warn"><TriangleAlert /><span>{failed.state === "denied"
            ? t(failed.op === "create" ? "上次没有批准，还没建。改好再点一次就行。" : "上次的修改没有批准，还没写进 Hermes。")
            : <>{t(failed.op === "create" ? "上次没建成。改好再点一次会接着做完。" : failed.op === "delete" ? "上次没删掉。" : "上次的修改没写进 Hermes，再存一次试试。")}{failed.error && <span className="bot-err">{ts(failed.error)}</span>}</>}</span></div>
        )}
        {/* 接进来的应用也会改它，改动可能在等批准：说清楚为什么现在存不了。自己点了保存的那一下不用说。 */}
        {!busy && botJobOpen(bot) && (
          <div className="note bot-doing">{waiting ? <TriangleAlert /> : <LoaderCircle className="spin" />}
            <span className="grow">{t(waiting ? "有一次改动在等批准，批准或拒绝以后才能再改。" : bot!.job!.op === "delete" ? "正在删…" : "正在改…")}</span>
            {waiting && <Link className="btn sm" to={"/requests/" + bot!.job!.request} state={backAfterApproval}>{t("去批准")}</Link>}</div>
        )}
        <div className="field">
          <label htmlFor="bot-name">{t("名字")}</label>
          <input id="bot-name" className="input" value={name} maxLength={40} autoFocus={!bot && matchMedia("(pointer: fine)").matches} onChange={(e) => setName(e.target.value)} placeholder={t("你怎么叫它")} autoComplete="off" />
        </div>
        <div className="field">
          <label htmlFor="bot-duty">{t("一句话介绍")}<Opt /></label>
          <input id="bot-duty" className="input" value={duty} maxLength={300} onChange={(e) => setDuty(e.target.value)} placeholder={t("它负责什么")} autoComplete="off" />
          <span className="hint">{t("主 Agent 靠这句话决定把事情交给谁。")}</span>
        </div>
        <div className="field">
          <div className="bot-label"><label htmlFor="bot-persona">{t("设定@@智能体")}<Opt /></label>
            {!persona.trim() && <button type="button" className="btn ghost sm" onClick={() => setPersona(t("性格和语气：\n\n负责什么：\n\n不做什么：\n\n资料从哪里来：\n\n哪些事先问我："))}><ListPlus />{t("用提纲写")}</button>}
          </div>
          <textarea id="bot-persona" className="textarea" rows={9} maxLength={4000} value={persona} onChange={(e) => setPersona(e.target.value)}
            placeholder={t("它是什么性格、管哪些事、资料从哪里来、哪些事要先问你，都由你定。\n先空着也行：建好以后直接告诉它，它会记住。")} />
        </div>
        <div className={"bot-more" + (homes.length > 1 && !bot ? " two" : "")}>
          {host && <div className="field">
            <label>{t("模型和思考强度")}</label>
            <div className="bot-tune"><Tune s={caps} value={tune} onChange={setTune} /></div>
            <span className="hint">{t("不选就和 Hermes 用一样的。登录和 API Key 也用 Hermes 的。")}</span>
          </div>}
          {homes.length > 1 && !bot && <div className="field">
            <label>{t("放在哪个 Hermes 里")}</label>
            <Select value={at!.host + "/" + at!.container} onChange={(v) => { setHome(v); setBackup(null); }} options={homes.map((h) => ({ value: h.host + "/" + h.container, label: h.host + (homes.filter((x) => x.host === h.host).length > 1 ? " · " + h.container : "") + (h.online ? "" : " · " + t("离线")) }))} />
          </div>}
        </div>
        {host && <FallbackField key={host.host + "/" + container} s={caps} value={backup ?? shown.value} odd={bot && caps.caps?.bots?.[bot.profile]?.odd} behind={backup ? undefined : shown.behind} model={tune.model ? { provider: tune.provider ?? "", model: tune.model } : undefined} onChange={setBackup} />}
        {!bot?.ready && <div className="field">
          <div className="bot-main"><label id="bot-main">{t("设为主 Agent")}</label><button type="button" role="switch" aria-checked={asMain} aria-labelledby="bot-main" className={"switch" + (asMain ? " on" : "")} onClick={() => setAsked(!asMain)}><span /></button></div>
          <span className="hint">{info?.main ? t("主 Agent 只有一个：打开以后，建好就换成它。") : t("有事就跟主 Agent 说：它自己做，或者分给别的助手再汇总。第一个智能体默认就是它，以后随时能换。")}</span>
        </div>}
        {bot && isMain && <span className="hint">{t("它是主 Agent，要删的话先换成别的。")}</span>}
        {bot && !isMain && <div className="bot-foot"><button className="btn ghost danger" disabled={busy || botJobOpen(bot)} onClick={() => removeBot(bot, close)}><Trash2 />{t("删除")}</button></div>}
      </div>
    </div>
  );
}

/** 挑形状和颜色：电脑上一直摆在旁边，手机上在弹窗里。 */
function FacePick({ face, onPick }: { face: string; onPick: (f: string) => void }) {
  const t = useT();
  const [shape, color] = parseFace(face);
  return (
    <>
      <div className="bot-shapes" role="radiogroup" aria-label={t("形状")}>
        {faceShapes.map((s, i) => <button key={s} type="button" role="radio" aria-checked={s === shape} aria-label={t("形状") + " " + (i + 1)} className={"bf-hover" + (s === shape ? " on" : "")} onClick={() => onPick(s + "." + color)}><BotFace face={s + "." + color} size={34} /></button>)}
      </div>
      <div className="bot-colors" role="radiogroup" aria-label={t("颜色")}>
        {faceColors.map((c, i) => <button key={c} type="button" role="radio" aria-checked={c === color} aria-label={t("颜色") + " " + (i + 1)} className={c === color ? "on" : ""} onClick={() => onPick(shape + "." + c)}><i style={{ background: faceColor("." + c) }} /></button>)}
      </div>
    </>
  );
}

function Opt() {
  const t = useT();
  return <span className="muted" style={{ fontWeight: 400 }}> · {t("可以不填")}</span>;
}

/** 正在建：一般十几秒，同时设成主 Agent 的还要接上 Hostower、大约一分钟。要批准的给按钮。 */
function Making({ b, main }: { b: BotCard; main: boolean }) {
  const t = useT();
  const req = useStore((s) => s.requests.find((r) => r.id === b.job?.request));
  const wait = b.job?.state === "pending" && req?.state !== "running";
  return (
    <div className="bot-none">
      <BotFace face={b.face} size={104} live mood={wait ? "idle" : b.ready ? "happy" : "busy"} />
      <b>{wait ? t("等你批准@@会话") : b.ready ? t("{name} 建好了", { name: b.name }) : t("正在建 {name}", { name: b.name })}</b>
      <span className="muted">{wait ? t("新建是一条普通请求，批准以后开始。") : main ? t("大约一分钟。建好以后直接带你去和它聊。") : t("一般十几秒。建好以后直接带你去和它聊。")}</span>
      {wait ? req && canApproveHere(req) ? <button className="btn primary" onClick={() => approveHere(req, { quiet: true })}><Check />{t("批准@@按钮")}</button> : <Link className="btn primary" to={"/requests/" + b.job!.request}>{t("去批准")}</Link>
        : <span className="bot-bar"><i /></span>}
    </div>
  );
}
