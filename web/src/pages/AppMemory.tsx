// “已安装 → 记忆”：长期记忆服务（Hindsight）里有谁、每人记了多少、接着哪些 Hermes，以及加人、换密钥、移除、清空、接上和断开。
// 页面上只有名字、数量、时间和大小，没有任何人的记忆内容，也没有密钥。只有所有者用得到。
// 每个操作都是一个普通的分步请求（服务端 gateway/appmemoryops.go），照常判级、审批；要重启的先给人看一遍步骤。
import { useCallback, useEffect, useMemo, useState, type ReactNode } from "react";
import { Link, useNavigate } from "react-router-dom";
import { Activity, Bot, Brain, ChevronLeft, Clock3, Database, Eraser, KeyRound, ListRestart, Loader, Play, Plug, RefreshCw, TriangleAlert, Undo2, Unplug, UserMinus, UserPlus, Wrench } from "lucide-react";
import { api, type MemoryBody, type MemoryCheck, type MemoryHermes, type MemoryLink, type MemoryOp, type MemoryPerson, type MemoryView, type Req } from "../api";
import { AliasText, hostNamed } from "../HostAlias";
import { cached, remember } from "../cache";
import { MoreMenu, Select } from "../controls";
import { afterSubmit, autoL1 } from "../quick";
import { fail, getState, toast, useRequestFinished, useStore } from "../store";
import { Empty, Modal, ago, bytes } from "../ui";
import { VerifyCancelled, withVerify } from "../verify";
import { ts, useT } from "../i18n";
import { PlanPreview } from "./AppBackupCopy";

type T = ReturnType<typeof useT>;
type At = { host: string; instance: string };
/** 要先看一眼再提交的操作；relink 是地址变了以后重新接上（服务端的 connect）。 */
type AskOp = "readd" | "rotate" | "remove" | "clear" | "repair" | "disconnect" | "forget" | "relink";
type Sub = { op: "add" } | { op: "connect"; person: MemoryPerson } | { op: AskOp; person?: MemoryPerson; link?: MemoryLink };

const where = (l: At) => `${l.instance} · ${l.host}`;
const sizeNames = ["少@@记忆", "适中@@记忆", "多@@记忆"];
const sizeOptions = (t: T, sizes: number[]) => sizes.map((n, i) => ({ value: String(n), label: sizeNames[i] ? t(sizeNames[i]) : String(n) }));

/** 是不是在管这个 Hindsight 的请求（和服务端 memoryRequest 的认法一样）。 */
const isMine = (r: Req, at: At) => !!r.snippet?.startsWith(`app-memory:${at.instance}@`)
  && r.targets.some((x) => x.host === at.host && x.command.includes(`/.hostower/apps/${at.instance}"`));

/** 没做成的原因：没成功的那一步最后一行“hostower: …”；没有就用面板自己记的错误。 */
function reasonOf(r: Req): string {
  const bad = r.targets.find((x) => x.state === "failed" || x.state === "error");
  const line = bad?.output.split("\n").map((x) => x.trim()).filter((x) => x.startsWith("hostower: ")).pop();
  return line ? line.slice("hostower: ".length) : bad?.error ?? "";
}

export function AppMemoryDialog({ host, instance, title, onClose }: At & { title: string; onClose: () => void }) {
  const t = useT();
  const nav = useNavigate();
  const at = useMemo(() => ({ host, instance }), [host, instance]);
  const key = `memory:${host}/${instance}`;
  const [v, setV] = useState<MemoryView | null>(() => cached<MemoryView>(key) ?? null);
  const [error, setError] = useState("");
  const [sub, setSub] = useState<Sub | null>(null);
  const [sending, setSending] = useState(false);

  const load = useCallback(() => {
    api.appMemory(host, instance).then((r) => { setV(remember(key, r)); setError(""); })
      .catch((e) => setError(e instanceof Error ? e.message : String(e)));
  }, [host, instance, key]);
  useEffect(() => {
    load();
    const timer = setInterval(() => { if (!document.hidden) load(); }, 30_000);
    return () => clearInterval(timer);
  }, [load]);
  useRequestFinished(load);

  // 没做完的和上一个没做成的：请求列表是实时的，比 30 秒一次的状态快。
  const reqs = useStore((s) => s.requests);
  const mine = reqs.filter((r) => isMine(r, at)).sort((a, b) => b.createdAt.localeCompare(a.createdAt));
  const going = mine.find((r) => r.state === "pending" || r.state === "running");
  const told = v?.busy ? reqs.find((r) => r.id === v.busy) : undefined;
  const busy = going?.id ?? (v?.busy && !told?.finishedAt ? v.busy : "");
  const last = mine[0];
  const failed = last && last.state === "failed" && Date.now() - Date.parse(last.finishedAt ?? last.createdAt) < 86400_000 ? last : undefined;

  /** stay：几秒钟就好的，留在这里看（内容是提示，可以空着）；别的批准后跳到请求页看进度，返回时还是这一页。 */
  const send = async (b: Omit<MemoryBody, "host" | "instance">, opts: { stay?: string } = {}) => {
    setSending(true);
    try {
      const r = await withVerify(() => api.appMemorySet({ ...at, ...b }));
      setSub(null);
      if (r.request) await afterSubmit(nav, [r.request], opts.stay === undefined ? { watch: true } : { stay: true });
      // 还要自己点一次批准的，先不说已经开始。
      if (opts.stay && autoL1() && !getState().paused) toast(opts.stay);
    } catch (e) { if (!(e instanceof VerifyCancelled)) fail(e); } finally { setSending(false); }
  };
  const start = async () => {
    setSending(true);
    try {
      const r = await api.appAction({ action: "start", targets: [at] });
      await afterSubmit(nav, Array.isArray(r.requests) ? r.requests : []);
    } catch (e) { fail(e); } finally { setSending(false); }
  };

  if (sub && v) {
    const back = () => setSub(null);
    if (sub.op === "add") return <AddPerson names={v.people.map((p) => p.name)} busy={sending} onBack={back} onClose={onClose} onSubmit={(name) => send({ op: "add", name })} />;
    if (sub.op === "connect") return <Connect at={at} person={sub.person} sizes={v.sizes} busy={sending} onBack={back} onClose={onClose} onSubmit={(link, size) => send({ op: "connect", person: sub.person.id, link, size })} />;
    return <Ask at={at} op={sub.op} person={sub.person} link={sub.link} busy={sending} onBack={back} onClose={onClose}
      onSubmit={(b) => send(b, b.op === "forget" ? { stay: "" } : {})} />;
  }

  const unread = v?.state === "offline" || v?.state === "unreadable";
  const down = v?.state === "stopped" || v?.state === "missing";
  // 现在不能动的原因：写在禁用的按钮上。
  const hold = busy ? t("等上一个操作做完") : down ? t("等 Hindsight 启动了再试") : "";
  const wait = hold || (v?.keysOff ? t("先点“修好”") : v?.state !== "ok" ? t("等 Hindsight 正常了再接") : "");
  const full = !!v && v.people.length >= v.max;
  const blank = !!v && !unread && v.people.length === 0;
  const off = sending || !!hold;
  const people = v ? [...v.people].sort((a, b) => Number(!!a.gone) - Number(!!b.gone)) : [];
  const addButton = (cls: string) => <button className={cls} disabled={off || full} title={hold || (full ? t("最多 {n} 个人，移除了的也算", { n: v!.max }) : undefined)} onClick={() => setSub({ op: "add" })}><UserPlus />{t("加一个人")}</button>;

  return (
    <Modal wide title={t("{name} 的记忆", { name: title })} onClose={onClose}
      footer={<>
        {v && !unread && !blank && addButton("btn primary mem-add")}
        <button className="btn ghost" onClick={onClose}>{t("关闭")}</button>
      </>}>
      <div className="mem">
        {error && <div className="note crit"><TriangleAlert /><span>{ts(error)}</span></div>}
        {!v ? !error && <div className="mem-state muted"><RefreshCw size={14} className="spin" />{t("正在看它的状态…")}</div> : <>
          {!unread && <State v={v} at={at} busy={busy} off={sending} onRepair={() => setSub({ op: "repair" })} onStart={start} />}
          {failed && !busy && !unread && <Failed key={failed.id} r={failed} />}
          {v.state === "offline" ? <Empty icon={<TriangleAlert />} title={t("现在连不上 {host}", { host })}>{t("等它恢复了，这里会自己更新。")}</Empty>
            : v.state === "unreadable" ? <Empty icon={<TriangleAlert />} title={t("名单读不出来")}>{t("先不要改：看看 {host} 上这个文件是不是写坏了：{file}", { host, file: `~/.hostower/apps/${instance}/config.json` })}</Empty>
            : blank ? <Empty icon={<Brain />} title={t("还没有人")}><p>{t("先加一个人，再把这个人的 Hermes 接上。每个人的记忆分开存，互相看不到。")}</p>{addButton("btn primary")}</Empty>
            : <div className="mem-list">
                {people.map((p) => <Person key={p.id} p={p} sizes={v.sizes} off={off} hold={hold} wait={wait} live={v.state === "ok" && !v.keysOff}
                  onAsk={(op, link) => setSub({ op, person: p, link })} onConnect={() => setSub({ op: "connect", person: p })}
                  onRetry={() => send({ op: "retry", person: p.id }, { stay: t("正在重新整理，过一会儿回来看") })}
                  onSize={(l, size) => {
                    // 先显示新选的；做完以后重新读到的也是它，没做成就变回去。
                    setV({ ...v, people: v.people.map((x) => x.id !== p.id ? x : { ...x, links: x.links.map((y) => y === l ? { ...y, size } : y) }) });
                    void send({ op: "size", person: p.id, link: { host: l.host, instance: l.instance }, size }, { stay: t("新开的对话按新的来，正在聊的可能要过一阵子") });
                  }} />)}
              </div>}
        </>}
      </div>
    </Modal>
  );
}

/** 服务统计和个人记忆分开，异常时优先显示处理办法。 */
function State({ v, at, busy, off, onRepair, onStart }: { v: MemoryView; at: At; busy: string; off: boolean; onRepair: () => void; onStart: () => void }) {
  const t = useT();
  if (busy) return <div className="mem-state"><Loader size={14} className="spin" /><span>{t("有一个操作还没做完")}</span><Link className="btn sm" to={`/requests/${busy}`}>{t("看进度")}</Link></div>;
  if (v.keysOff) return <div className="mem-state"><span className="dot warn" /><span>{t("密钥对不上了，接着的 Hermes 可能记不了东西")}</span><button className="btn sm" disabled={off} onClick={onRepair}><Wrench />{t("修好")}</button></div>;
  switch (v.state) {
    case "starting": return <div className="mem-state"><span className="dot warn" /><span>{t("正在启动，第一次要几分钟")}</span></div>;
    case "unhealthy": return <div className="mem-state"><span className="dot crit" /><span>{t("不正常：连续几次没有回应")}</span><Link className="btn sm" to={`/containers?host=${encodeURIComponent(at.host)}`}>{t("去看日志")}</Link></div>;
    case "stopped": return <div className="mem-state"><span className="dot" /><span>{t("已停止，接着的 Hermes 想不起以前的事")}</span><button className="btn sm" disabled={off} onClick={onStart}><Play />{t("启动")}</button></div>;
    case "missing": return <div className="mem-state"><span className="dot crit" /><span>{t("没找到容器：在“已安装”里打开“修改设置”，提交一次就会重新建好")}</span></div>;
    default: return v.at ? (
      <dl className="mem-summary">
        <div><dt><Activity />Hindsight</dt><dd><span className="dot ok" />{t("正常")}</dd></div>
        <div><dt><Database />{t("占用空间@@记忆")}</dt><dd>{bytes(v.bytes ?? 0)}</dd></div>
        <div><dt><Clock3 />{t("统计更新@@记忆")}</dt><dd>{ago(v.at)}</dd></div>
      </dl>
    ) : <div className="mem-state"><span className="dot ok" /><span>{t("正常 · 这次没读到数字")}</span></div>;
  }
}

/** 上一个操作没做成：说清是哪个、为什么；做成下一个就不显示了。 */
function Failed({ r }: { r: Req }) {
  const t = useT();
  const [why, setWhy] = useState<string | null>(null);
  useEffect(() => {
    let on = true;
    api.request(r.id).then((x) => { if (on) setWhy(reasonOf(x)); }).catch(() => { if (on) setWhy(""); });
    return () => { on = false; };
  }, [r.id]);
  return (
    <div className="note crit mem-fail"><TriangleAlert /><div>
      <b>{t("没做成：{what}", { what: ts(r.intent) })}</b>
      <span>{why === null ? t("正在看原因…") : why ? ts(why) : t("到请求里看输出")}</span>
    </div><Link className="btn sm" to={`/requests/${r.id}`}>{t("看详情")}</Link></div>
  );
}

function Person({ p, sizes, off, hold, wait, live, onAsk, onConnect, onRetry, onSize }: {
  p: MemoryPerson; sizes: number[]; off: boolean; hold: string; wait: string; live: boolean;
  onAsk: (op: AskOp, link?: MemoryLink) => void; onConnect: () => void; onRetry: () => void; onSize: (l: MemoryLink, size: number) => void;
}) {
  const t = useT();
  const c = p.count, left = c ? Math.max(c.todo, c.queue) : 0;
  const connected = p.links.length > 0;
  const count = !c ? t("数字还没读到") : c.n > 0 ? t("{n} 条记忆", { n: c.n.toLocaleString() }) : t("还没有记忆");
  return (
    <section className={"mem-card" + (p.gone ? " gone" : "")}>
      <div className="mem-head">
        <div className="mem-title">
          <b>{p.name}</b>
          {connected && !p.gone && <button className="btn ghost sm mem-connect" disabled={off || !!wait} title={wait || undefined} onClick={onConnect}><Plug />{t("再接一个 Hermes")}</button>}
        </div>
        <div className="mem-meta">
          <span>{count}</span>
          {connected && <span>{t("关联 {n} 个 Hermes", { n: p.links.length })}</span>}
          {!!c?.n && <span>{bytes(c.bytes)}</span>}
          {!!c?.last && <span>{t("最近记忆 {when}", { when: ago(c.last * 1000) })}</span>}
          {p.gone && <span>{t("已移除，记忆还在")}</span>}
        </div>
        <MoreMenu label={t("{name}：更多操作", { name: p.name })} disabled={off} items={[
          !p.gone && { icon: <KeyRound />, label: p.rotating ? t("接着换密钥") : t("换密钥"), disabled: !live, onClick: () => onAsk("rotate") },
          { icon: <Eraser />, label: t("清空记忆"), danger: true, onClick: () => onAsk("clear") },
          !p.gone && { icon: <UserMinus />, label: t("移除"), danger: true, onClick: () => onAsk("remove") },
        ]} />
      </div>
      {p.gone ? <button className="btn sm mem-connect" disabled={off} title={hold || undefined} onClick={() => onAsk("readd")}><Undo2 />{t("加回来")}</button>
        : !connected && (
          <div className="mem-no-link">
            <span>{t("还没接 Hermes")}</span>
            <button className="btn sm mem-connect" disabled={off || !!wait} title={wait || undefined} onClick={onConnect}><Plug />{t("接上 Hermes")}</button>
          </div>
        )}
      {left > 0 && <div className="mem-num">{t("还有 {n} 条在整理", { n: left })}</div>}
      {p.rotating && <div className="mem-num">{t("密钥换到一半，新旧两把都能用")}</div>}
      {!!c?.bad && <div className="mem-bad"><TriangleAlert /><span>{t("{n} 条没记住或没整理好", { n: c.bad })}</span>
        <button className="btn sm" disabled={off || !live} title={hold || undefined} onClick={onRetry}><ListRestart />{t("重新整理")}</button></div>}
      {connected && <div className="mem-connections">{p.links.map((l) => (
        <div key={l.host + "/" + l.instance} className="mem-link">
          <div className="mem-name"><Bot /><div><span>{l.instance}</span><small>{l.host}</small></div></div>
          {l.state === "ok" ? <span className="mem-acts">
              <button className="btn icon ghost" disabled={off || !!wait} title={wait || t("重新接上")} aria-label={t("重新接上 {name}", { name: where(l) })} onClick={() => onAsk("relink", l)}><RefreshCw /></button>
              <span className="mem-size"><label htmlFor={`mem-${l.host}-${l.instance}`}>{t("每轮带")}</label>
                <Select id={`mem-${l.host}-${l.instance}`} value={String(l.size)} disabled={off} options={sizeOptions(t, sizes)} onChange={(s) => { if (Number(s) !== l.size) onSize(l, Number(s)); }} /></span>
              <button className="btn ghost sm mem-disconnect" disabled={off} title={hold || undefined} onClick={() => onAsk("disconnect", l)}><Unplug />{t("断开")}</button>
            </span>
            : <span className="mem-acts"><span className="mem-warn"><TriangleAlert />{l.state === "moved" ? t("Hindsight 的地址变了") : l.state === "stopped" ? t("请先在“已安装”里启动这个 Hermes，再断开。") : l.state === "offline" ? t("现在连不上这台主机") : t("找不到这个 Hermes 了")}</span>
              {l.state === "moved" ? <>
                <button className="btn sm" disabled={off || !!wait} title={wait || undefined} onClick={() => onAsk("relink", l)}><Plug />{t("重新接上")}</button>
                <button className="btn ghost sm mem-disconnect" disabled={off} title={hold || undefined} onClick={() => onAsk("disconnect", l)}><Unplug />{t("断开")}</button>
              </>
                : l.state !== "stopped" && <button className="btn sm" disabled={off} title={hold || undefined} onClick={() => onAsk("forget", l)}>{t("去掉记录")}</button>}
            </span>}
        </div>
      ))}</div>}
    </section>
  );
}

function AddPerson({ names, busy, onBack, onClose, onSubmit }: { names: string[]; busy: boolean; onBack: () => void; onClose: () => void; onSubmit: (name: string) => void }) {
  const t = useT();
  const [name, setName] = useState("");
  const said = name.trim(), taken = names.includes(said), ok = !!said && !taken && !busy;
  return (
    <Modal title={t("加一个人")} onClose={onClose}
      footer={<>
        <button className="btn" onClick={onBack}><ChevronLeft />{t("返回")}</button>
        <button className="btn primary" disabled={!ok} onClick={() => onSubmit(said)}><UserPlus />{t("加上")}</button>
      </>}>
      <form className="field" onSubmit={(e) => { e.preventDefault(); if (ok) onSubmit(said); }}>
        <label htmlFor="mem-name">{t("名字")}</label>
        <input id="mem-name" className="input" value={name} maxLength={20} autoFocus autoComplete="off" spellCheck={false} aria-invalid={taken} onChange={(e) => setName(e.target.value)} />
        <span className={"hint" + (taken ? " crit-text" : "")}>{taken ? t("换一个名字，这个已经有了") : t("只用来认人，密钥由面板生成。Hindsight 会重启一次，约一两分钟。")}</span>
      </form>
    </Modal>
  );
}

/** 向服务端要这一步的预览；body 换了就重新要。 */
function useCheck(body: MemoryBody | null) {
  const [check, setCheck] = useState<MemoryCheck | null>(null);
  const [error, setError] = useState("");
  const key = body ? JSON.stringify(body) : "";
  useEffect(() => {
    setCheck(null); setError("");
    if (!key) return;
    let on = true;
    api.appMemorySet({ ...(JSON.parse(key) as MemoryBody), preview: true }).then((r) => { if (on) setCheck(r.check ?? null); })
      .catch((e) => { if (on) setError(e instanceof Error ? e.message : String(e)); });
    return () => { on = false; };
  }, [key]);
  return { check, error };
}

/** 要执行的步骤：默认收起；做不了时在同一处说明原因。 */
function Steps({ check, error }: { check: MemoryCheck | null; error: string }) {
  const t = useT();
  if (error) return <div className="note crit"><TriangleAlert /><span>{ts(error)}</span></div>;
  if (!check) return <div className="muted mem-prep"><RefreshCw size={13} className="spin" />{t("正在准备…")}</div>;
  return <details className="app-details mem-steps"><summary>{t("要执行的步骤（{n}）", { n: check.steps.length })}</summary><PlanPreview steps={check.steps} level={check.level} /></details>;
}

function Ask({ at, op, person: p, link: l, busy, onBack, onClose, onSubmit }: {
  at: At; op: AskOp; person?: MemoryPerson; link?: MemoryLink; busy: boolean; onBack: () => void; onClose: () => void; onSubmit: (b: Omit<MemoryBody, "host" | "instance">) => void;
}) {
  const t = useT();
  const [typed, setTyped] = useState("");
  const [ack, setAck] = useState(false);
  const name = p?.name ?? "", n = p?.links.length ?? 0, many = p?.count?.n ?? 0;
  const real: MemoryOp = op === "relink" ? "connect" : op;
  const body = { op: real, person: p?.id, link: l && { host: l.host, instance: l.instance } };
  const { check, error } = useCheck({ ...at, ...body });
  const says: Record<AskOp, { title: string; say: string; label: string; icon: ReactNode; danger?: boolean }> = {
    readd: { title: t("把 {name} 加回来", { name }), say: t("会给 {name} 生成一把新密钥，Hindsight 重启一次，约一两分钟。以前的记忆都还在，Hermes 要重新接。", { name }), label: t("加回来"), icon: <Undo2 /> },
    rotate: { title: t("给 {name} 换密钥", { name }), say: n > 0
      ? t("会给 {name} 生成新密钥，并把接着的 {n} 个 Hermes 一起换好，它们会各重启一次。全部换好以后旧密钥才作废。", { name, n })
      : t("会给 {name} 生成新密钥，Hindsight 重启一次，旧密钥马上作废。", { name }), label: p?.rotating ? t("接着换密钥") : t("换密钥"), icon: <KeyRound /> },
    remove: { title: t("移除 {name}", { name }), say: n > 0
      ? t("{name} 的 Hermes 会先断开，密钥作废。记忆还留着，以后可以加回来；要连记忆一起删，用“清空记忆”。", { name })
      : t("{name} 的密钥会作废。记忆还留着，以后可以加回来；要连记忆一起删，用“清空记忆”。", { name }), label: t("移除"), icon: <UserMinus />, danger: true },
    clear: { title: t("清空 {name} 的记忆", { name }), say: [many > 0
      ? t("{name} 的 {n} 条记忆会全部删掉，不能恢复（以前做过的备份里还有）。Hindsight 会停几分钟，这期间别人也记不了。", { name, n: many })
      : t("{name} 的记忆会全部删掉，不能恢复（以前做过的备份里还有）。Hindsight 会停几分钟，这期间别人也记不了。", { name }),
      p?.gone && t("清空以后，{name} 也会从名单里去掉。", { name })].filter(Boolean).join(" "), label: t("清空"), icon: <Eraser />, danger: true },
    repair: { title: t("修好密钥"), say: t("会把每个人的密钥重新写一遍，再把接着的 Hermes 重新接好。Hindsight 和这些 Hermes 会各重启一次。"), label: t("修好"), icon: <Wrench /> },
    disconnect: { title: t("断开 {name}", { name: l ? where(l) : "" }), say: t("断开后这个 Hermes 不再记，也想不起以前的事。已经记住的不会丢。Hermes 会重启一次。"), label: t("断开"), icon: <Unplug />, danger: true },
    forget: { title: t("去掉 {name} 的记录", { name: l ? where(l) : "" }), say: t("同机时会退出这个 Hermes 的容器网络。不会清除 Hermes 里的设置，跨主机仍可能访问记忆。请随后给 {name} 换密钥，其他关联实例会一起更新。", { name }), label: t("去掉记录"), icon: <Unplug />, danger: true },
    relink: { title: t("重新接上 {name}", { name: l ? where(l) : "" }), say: t("会把新地址写进这个 Hermes，再重启它一次。已经记住的不受影响。"), label: t("重新接上"), icon: <Plug /> },
  };
  const s = says[op], ok = !!check && !busy && (op !== "clear" || typed.trim() === name) && (op !== "forget" || ack);
  return (
    <Modal title={s.title} onClose={onClose}
      footer={<>
        <button className="btn" onClick={onBack}><ChevronLeft />{t("返回")}</button>
        <button className={"btn " + (s.danger ? "danger" : "primary")} disabled={!ok} onClick={() => onSubmit({ ...body, name: op === "clear" ? typed.trim() : undefined })}>{s.icon}{s.label}</button>
      </>}>
      <p className="ask-say">{s.say}</p>
      {op === "relink" && <div className="hint">{t("如果记忆插件不可用，批准后会从官方来源重新安装。")}</div>}
      {op === "forget" && <label className="check"><input type="checkbox" checked={ack} onChange={(e) => setAck(e.target.checked)} />
        <span>{t("我知道，去掉记录不会撤销密钥。")}</span></label>}
      {op === "clear" && (
        <div className="field"><label htmlFor="mem-typed">{t("输入 {name} 确认", { name })}</label>
          <input id="mem-typed" className="input" value={typed} autoFocus autoComplete="off" spellCheck={false} onChange={(e) => setTyped(e.target.value)} /></div>
      )}
      <Changes check={check} />
      <Steps check={check} error={error} />
    </Modal>
  );
}

/** 另外会动到什么：改监听地址，和一起改好的别的 Hermes。 */
function Changes({ check }: { check: MemoryCheck | null }) {
  const t = useT();
  if (!check?.bind) return null;
  return <div className="hint">{t("Hindsight 会改成监听两台主机之间的隧道地址 {addr}，自己也重启一次。", { addr: check.bind })}
    {!!check.relink && " " + t("已经接着的 {n} 个 Hermes 会一起改好，各重启一次。", { n: check.relink })}</div>;
}

function Connect({ at, person, sizes, busy, onBack, onClose, onSubmit }: {
  at: At; person: MemoryPerson; sizes: number[]; busy: boolean; onBack: () => void; onClose: () => void; onSubmit: (link: At, size: number) => void;
}) {
  const t = useT();
  const [v, setV] = useState<MemoryView | null>(null);
  const [error, setError] = useState("");
  const [pick, setPick] = useState("");
  const [search, setSearch] = useState("");
  const hosts = useStore((s) => s.hosts);
  const [size, setSize] = useState(String(sizes[1] ?? sizes[0]));
  const load = useCallback(() => {
    api.appMemory(at.host, at.instance, true).then((r) => {
      setV(r); setError("");
      const can = (r.hermes ?? []).filter((h) => h.state === "ok");
      if (can.length === 1) setPick(can[0].host + "/" + can[0].instance);
    }).catch((e) => setError(e instanceof Error ? e.message : String(e)));
  }, [at]);
  useEffect(load, [load]);
  const names = useMemo(() => new Map(hosts.map((h) => [h.name, h])), [hosts]);
  const groups = useMemo(() => {
    const q = search.trim().toLowerCase();
    const match = (name: string) => {
      const host = names.get(name);
      return !q || (host ? hostNamed(host, q) : name.toLowerCase().includes(q));
    };
    const byHost = new Map<string, MemoryHermes[]>();
    for (const h of v?.hermes ?? []) {
      if (!match(h.host) && !h.instance.toLowerCase().includes(q)) continue;
      if (!byHost.has(h.host)) byHost.set(h.host, []);
      byHost.get(h.host)!.push(h);
    }
    for (const host of v?.offline ?? []) if (match(host)) byHost.set(host, []);
    return [...byHost].sort(([a, x], [b, y]) =>
      Number(b === at.host) - Number(a === at.host) || Number(!x.length) - Number(!y.length) || a.localeCompare(b));
  }, [at.host, names, search, v]);
  const chosen = groups.flatMap(([, rows]) => rows).find((h) => h.state === "ok" && h.host + "/" + h.instance === pick);
  const link = chosen && { host: chosen.host, instance: chosen.instance };
  const { check, error: cerr } = useCheck(link ? { ...at, op: "connect", person: person.id, link, size: Number(size) } : null);
  const none = !!v && !v.hermes?.length && !v.offline?.length;
  return (
    <Modal title={t("给 {name} 接上 Hermes", { name: person.name })} onClose={onClose}
      footer={<>
        <button className="btn" onClick={onBack}><ChevronLeft />{t("返回")}</button>
        {!none && <button className="btn primary" disabled={busy || !check || !link} onClick={() => onSubmit(link!, Number(size))}><Plug />{t("接上")}</button>}
      </>}>
      {error && <div className="note crit"><TriangleAlert /><span>{ts(error)}</span></div>}
      {none ? <Empty icon={<Bot />} title={t("还没有能接的 Hermes")}><p>{t("要先在应用目录里装一个 Hermes Agent (Docker)。")}</p>
          {!!v.offline?.length && <p>{t("现在连不上 {hosts}，上面的 Hermes 没有列出来。", { hosts: v.offline.join(t("、")) })}</p>}
          <Link className="btn primary" to="/apps?tab=catalog">{t("去应用目录")}</Link></Empty> : <>
        <div className="field">
          <label className="mem-label" htmlFor="mem-search" id="mem-which">Hermes</label>
          <input id="mem-search" className="input" type="search" placeholder={t("搜索主机名、别名或容器名")} value={search} onChange={(e) => setSearch(e.target.value)} />
          <div className="mem-pick" role="radiogroup" aria-labelledby="mem-which">
            {!v ? !error && <div className="muted"><RefreshCw size={13} className="spin" />{t("正在看各台主机上有哪些 Hermes…")}</div> : !groups.length ? <div className="muted">{t("没有匹配的容器")}</div>
              : groups.map(([host, rows]) => <div key={host} className="mem-group" role="group" aria-label={host}>
              <div className="mem-group-head">
                <b>{host}</b><AliasText alias={names.get(host)?.alias} />
                <span>{!rows.length ? t("离线") : host === at.host ? t("同机@@记忆") : t("跨主机@@记忆")}</span>
              </div>
              {rows.map((h) => {
              const k = h.host + "/" + h.instance;
              return (
                <label key={k} className={"check" + (h.state === "ok" ? "" : " no")}>
                  <input type="radio" name="mem-hermes" checked={pick === k} disabled={h.state !== "ok" || busy} onChange={() => setPick(k)} />
                  <span className="mono path">{h.instance}</span>
                  {h.state !== "ok" && <span className="mem-why">{h.state === "linked" ? (h.other ? t("接着另一个 Hindsight（{where}）", { where: h.other }) : t("接着 {name}", { name: h.person ?? "" }))
                    : h.state === "stopped" ? t("没在运行") : h.state === "offline" ? t("读不到它的网络")
                    : <>{t("这两台主机之间还没有隧道")} <Link to={`/hosts/${encodeURIComponent(at.host)}?tab=network`}>{t("去网络页")}</Link></>}</span>}
                </label>
              );
              })}
            </div>)}
          </div>
          {v?.hermes?.some((h) => h.host !== at.host) && <span className="hint">{t("跨主机请先配对 WireGuard，或让两台主机加入同一个 Tailscale 网络。请只在隧道内放行 Hindsight 端口。")}</span>}
        </div>
        <div className="field">
          <span className="mem-label" id="mem-how">{t("每轮带多少")}</span>
          <div><div className="seg" role="radiogroup" aria-labelledby="mem-how">
            {sizeOptions(t, sizes).map((o) => <button key={o.value} role="radio" aria-checked={size === o.value} className={size === o.value ? "on" : ""} disabled={busy} onClick={() => setSize(o.value)}>{o.label}</button>)}
          </div></div>
          <span className="hint">{t("带得越多，记得越全，每次对话也越长。")}</span>
        </div>
        <div className="hint">{person.links.length
          ? t("新接入的 Hermes 和它的智能体将与已关联的实例共用 {name} 的记忆和密钥。不同的人请各用一个 Hermes 实例。", { name: person.name })
          : t("这个 Hermes 和里面的智能体会共用 {name} 的记忆。不同的人请各用一个 Hermes 实例。", { name: person.name })}</div>
        <div className="hint">{t("会装上记忆插件并重启这个 Hermes。第一次要下载约 100 MB，装好占约 1.7 GB，得等一两分钟。")}</div>
        <Changes check={check} />
        {link ? <Steps check={check} error={cerr} /> : <div className="muted mem-prep">{v ? t("选一个 Hermes 再接") : ""}</div>}
      </>}
    </Modal>
  );
}
