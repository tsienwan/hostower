// 给别的应用（比如 Aleph）开启 Agent 的接口服务：那个应用在浏览器里生成接口密钥，
// 打开这一页（/link/agent?kind=哪种Agent&from=它的地址），密钥经浏览器的跨窗口消息交过来，不进网址、不经过它的服务器。
// 所有者确认来源、选实例和监听地址后，这里把密钥存成应用密钥，再提交普通请求（照常判级、审批）：
// 容器版走“修改设置”（换掉安装参数里的接口密钥和监听地址，重建容器），命令行版走 /apps/agentapi（写进它的 .env，重启网关）。
// 结果只回给 from 那个地址，里面没有密钥。
//
// 消息格式（v 为 1）：
//   本页 → 打开它的页面：{ type: "hostower.agent.ready", v, kind }        所有者点了“允许”以后发一次
//   打开它的页面 → 本页：{ type: "hostower.agent.key", v, key }           来源必须等于 from
//   本页 → 打开它的页面：{ type: "hostower.agent.result", v, ok, error?, kind, host?, instance?, bind?, port?, url? }
import { useEffect, useMemo, useRef, useState } from "react";
import { useNavigate } from "react-router-dom";
import { Check, KeyRound, Link2, LoaderCircle, ShieldAlert, TriangleAlert, X } from "lucide-react";
import { api, type AppInstalled, type Req } from "../api";
import { fail, useStore } from "../store";
import { Select } from "../controls";
import { afterSubmit } from "../quick";
import { useT } from "../i18n";
import { ResourceLink } from "./ResourceLink";
import { ParamInput } from "./AppShared";

const V = 1;
const KEY_RE = /^[A-Za-z0-9._~-]{32,256}$/;
const DONE: Req["state"][] = ["done", "failed", "denied", "rejected", "expired", "cancelled", "interrupted"];
type AppWay = { mode: "compose" | "cli"; secret?: string; params?: Record<string, string>; login?: { param: string; env: string } };

/** 能开启接口服务的 Agent：每种列出对应的应用，以及它是容器版（改安装参数）还是命令行版（写 .env）。
 *  容器版的 secret 是装接口密钥的那个安装参数，params 是一并要改的参数；port 是命令行版的默认端口。
 *  login：param 是打开网页端的那个参数（值为 on），env 是网页端单独的登录密码；没单独设时登录密码就是接口密钥，会跟着换。 */
const KINDS: Record<string, { title: string; port: string; apps: Record<string, AppWay> }> = {
  hermes: { title: "Hermes Agent", port: "8642", apps: { "hermes-docker": { mode: "compose", secret: "api_key", login: { param: "webapp", env: "HERMES_WEB_PASSWORD" } }, "hermes-agent": { mode: "cli" } } },
  openclaw: { title: "OpenClaw", port: "18789", apps: { "openclaw-docker": { mode: "compose", secret: "token", params: { api: "on" } }, openclaw: { mode: "cli" } } },
};

type Result = { ok: boolean; error?: string; host?: string; instance?: string; bind?: string; port?: string; url?: string };

/** from 只能是一个干净的来源：https，或者开发时的本机 http；不带路径、参数和账号。 */
export function linkOrigin(raw: string | null): string | null {
  if (!raw) return null;
  try {
    const u = new URL(raw);
    const local = u.hostname === "localhost" || u.hostname === "127.0.0.1" || u.hostname === "[::1]";
    if (u.protocol !== "https:" && !(u.protocol === "http:" && local)) return null;
    if (u.username || u.password || u.origin !== raw.replace(/\/$/, "")) return null;
    return u.origin;
  } catch { return null; }
}

/** kind 必须写明，而且是认识的；否则返回 null。 */
export function linkKind(raw: string | null): string | null {
  return raw && Object.prototype.hasOwnProperty.call(KINDS, raw) ? raw : null;
}

/** 应用密钥名：agent-api.主机.实例，只留小写字母、数字、点、下划线、连字符。 */
export function linkSecretName(host: string, instance: string): string {
  return ("agent-api." + host + "." + instance).toLowerCase().replace(/[^a-z0-9._-]/g, "-").slice(0, 60);
}

type Slot = { host: string; rec: AppInstalled } & AppWay;

export default function AgentLinkPage() {
  const query = new URLSearchParams(location.search);
  return query.get("kind") === "aleph-resources"
    ? <ResourceLink from={linkOrigin(query.get("from"))} />
    : <AgentApiLink />;
}

function AgentApiLink() {
  const t = useT();
  const nav = useNavigate();
  const owner = useStore((s) => s.boot?.user?.role === "owner");
  const q = useMemo(() => new URLSearchParams(location.search), []);
  const from = useMemo(() => linkOrigin(q.get("from")), [q]);
  const rawKind = q.get("kind");
  const kind = useMemo(() => linkKind(rawKind), [rawKind]);
  const agent = kind ? KINDS[kind].title : "";
  const opener = typeof window !== "undefined" ? (window.opener as Window | null) : null;
  const [step, setStep] = useState<"confirm" | "key" | "form" | "running" | "done">("confirm");
  const [result, setResult] = useState<Result | null>(null);
  const keyRef = useRef("");
  const [slots, setSlots] = useState<Slot[] | null>(null);
  const [pick, setPick] = useState("");
  const [bind, setBind] = useState("");
  const defaultPort = kind ? KINDS[kind].port : "";
  const [port, setPort] = useState(defaultPort);
  const [busy, setBusy] = useState(false);

  const send = (msg: object) => { if (opener && from) opener.postMessage({ v: V, kind: kind ?? rawKind ?? "", ...msg }, from); };
  const finish = (r: Result) => { setResult(r); setStep("done"); send({ type: "hostower.agent.result", ...r }); };

  // 不认识的 Agent：直接告诉发起方（只说一次），不收密钥。
  const told = useRef(false);
  useEffect(() => {
    if (from && opener && !kind && !told.current) { told.current = true; finish({ ok: false, error: "unsupported" }); }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);

  // 收密钥：只认 from 发来的、格式对的；收到一次就不再收。
  useEffect(() => {
    if (step !== "key" || !from) return;
    const onMsg = (e: MessageEvent) => {
      if (e.origin !== from || e.source !== opener) return;
      const d = e.data as { type?: string; v?: number; key?: unknown } | null;
      if (!d || d.type !== "hostower.agent.key" || d.v !== V) return;
      if (typeof d.key !== "string" || !KEY_RE.test(d.key)) { finish({ ok: false, error: "bad-key" }); return; }
      keyRef.current = d.key;
      setStep("form");
    };
    window.addEventListener("message", onMsg);
    send({ type: "hostower.agent.ready" });
    const timer = window.setTimeout(() => { if (!keyRef.current) finish({ ok: false, error: "no-key" }); }, 15000);
    return () => { window.removeEventListener("message", onMsg); window.clearTimeout(timer); };
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [step, from]);

  const choose = (s: Slot | undefined) => {
    setBind(s?.rec.params?.bind ?? "127.0.0.1");
    setPort(s?.mode === "compose" ? s.rec.params?.port ?? defaultPort : defaultPort);
  };

  // 列出各台主机上这种 Agent 的实例（容器版和命令行版都算）。
  useEffect(() => {
    if (step !== "form" || slots || !kind) return;
    (async () => {
      try {
        const hs = (await api.hosts()).hosts.map((h) => h.name);
        const all = await api.appsInstalledAll(hs);
        const got: Slot[] = [];
        for (const ha of all) for (const r of ha.installed ?? []) {
          const m = KINDS[kind].apps[r.app];
          if (m && r.known && !r.movedTo) got.push({ host: ha.host, rec: r, ...m });
        }
        setSlots(got);
        if (got.length > 0) { setPick(got[0].host + "/" + got[0].rec.instance); choose(got[0]); }
      } catch (e) { fail(e); setSlots([]); }
    })();
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [step, slots, kind]);

  const slot = slots?.find((s) => s.host + "/" + s.rec.instance === pick);
  const portOK = /^\d{1,5}$/.test(port) && +port >= 1 && +port <= 65535;

  const submit = async () => {
    if (!slot || !keyRef.current) return;
    setBusy(true);
    try {
      const name = linkSecretName(slot.host, slot.rec.instance);
      await api.putAppSecret(name, keyRef.current);
      const r = slot.mode === "compose"
        ? await api.appConfigure({ host: slot.host, instance: slot.rec.instance, params: { ...slot.params, bind }, secrets: { [slot.secret ?? "api_key"]: name } })
        : await api.appAgentAPI({ host: slot.host, instance: slot.rec.instance, bind, port, secret: name });
      const reqs = Array.isArray(r.requests) ? r.requests : [];
      if (reqs.length !== 1) throw new Error(r.error || t("没有生成请求"));
      setStep("running");
      await afterSubmit(nav, reqs);
      watch(reqs[0].id, slot, bind, port);
    } catch (e) { fail(e); } finally { setBusy(false); }
  };

  // 等请求结束：批准、执行都在面板里照常进行，这里只看结果。
  const watch = (id: string, s: Slot, b: string, p: string) => {
    const tick = async () => {
      try {
        const rq = await api.request(id);
        if (!DONE.includes(rq.state)) { window.setTimeout(tick, 2000); return; }
        keyRef.current = "";
        if (rq.state !== "done") { finish({ ok: false, error: rq.state, host: s.host, instance: s.rec.instance }); return; }
        const url = b === "0.0.0.0" ? undefined : "http://" + b + ":" + p;
        finish({ ok: true, host: s.host, instance: s.rec.instance, bind: b, port: p, url });
      } catch { window.setTimeout(tick, 4000); }
    };
    tick();
  };

  const deny = () => { finish({ ok: false, error: "denied" }); };

  let body: React.ReactNode;
  if (!from) body = <div className="note crit"><TriangleAlert /><span>{t("这个链接缺少发起方的地址，或者地址不合规：请从发起的应用里重新打开。")}</span></div>;
  else if (!opener) body = <div className="note warn"><TriangleAlert /><span>{t("没找到打开这一页的窗口：请回到 {from}，在那里重新点一次。如果刚才要先登录，登录以后也要重新点一次。", { from })}</span></div>;
  else if (!kind) body = <div className="note warn"><TriangleAlert /><span>{t("不认识要开启的 Agent（{kind}），已经告诉 {from}。", { kind: rawKind ?? "", from })}</span></div>;
  else if (!owner) body = <div className="note crit"><ShieldAlert /><span>{t("只有所有者能做这件事。")}</span></div>;
  else if (step === "confirm") body = (
    <div className="col" style={{ gap: 14 }}>
      <div className="link-who"><Link2 /><div><b className="mono">{from}</b><span className="muted">{t("请求在一台主机上开启 {agent} 的接口服务，并换成它生成的接口密钥。", { agent })}</span></div></div>
      <div className="note warn"><ShieldAlert /><span>{t("拿到接口密钥就能让 {agent} 执行命令。只在这个地址是你自己的应用时才允许。", { agent })}</span></div>
      <div className="row link-actions"><button className="btn" onClick={deny}><X />{t("拒绝")}</button><button className="btn primary" onClick={() => setStep("key")}><Check />{t("允许")}</button></div>
    </div>
  );
  else if (step === "key") body = <div className="empty sm"><LoaderCircle className="spin" />{t("正在等 {from} 交来接口密钥…", { from })}</div>;
  else if (step === "form") body = !slots ? <div className="empty sm"><LoaderCircle className="spin" />{t("正在查各台主机上的 {agent}…", { agent })}</div> : (
    <div className="col" style={{ gap: 14 }}>
      <div className="note ok"><KeyRound /><span>{t("已收到接口密钥。它只存成这个实例的应用密钥，不会显示，也不会出现在命令和审计里。")}</span></div>
      {slots.length === 0 ? (
        <div className="note warn"><TriangleAlert /><span>{t("还没有装 {agent}：先在“应用”里装一个。", { agent })}</span></div>
      ) : (
        <>
          <div className="field"><label htmlFor="al-inst">{t("实例")}</label>
            <Select id="al-inst" mono value={pick} onChange={(v) => { setPick(v); choose(slots.find((x) => x.host + "/" + x.rec.instance === v)); }}
              options={slots.map((s) => ({ value: s.host + "/" + s.rec.instance, label: s.rec.instance + " · " + s.host, hint: s.mode === "compose" ? t("容器版") : t("命令行版") }))} />
          </div>
          <div className="field"><label htmlFor="al-bind">{t("监听地址")}</label>
            <ParamInput p={{ name: "bind", title: "", type: "bind" }} id="al-bind" host={slot?.host} value={bind} onChange={setBind} />
            <span className="hint">{t("发起的应用要能访问到这个地址。在另一台主机上时选隧道地址；不要选所有网卡。")}</span>
          </div>
          {slot?.mode === "cli" && (
            <div className="field"><label htmlFor="al-port">{t("端口")}</label>
              <input id="al-port" className="input mono" inputMode="numeric" value={port} onChange={(e) => setPort(e.target.value.trim())} aria-invalid={!portOK} />
            </div>
          )}
          {kind === "openclaw" && <div className="note warn"><TriangleAlert /><span>{t("会换掉网关令牌：控制界面和已经连着这个网关的别的客户端都要用新令牌重新登录。新令牌在 {from} 那里，Hostower 不会显示它。", { from })}</span></div>}
          {slot?.login && slot.rec.params?.[slot.login.param] === "on" && !slot.rec.envs?.includes(slot.login.env) && (
            <div className="note warn"><TriangleAlert /><span>{t("网页端没有单独的登录密码，用的就是接口密钥：换了以后，要用 {from} 生成的新密钥才能登录，Hostower 不会显示它。提交前后都可以在“已安装”的“修改设置”里单独设一个网页端登录密码。", { from })}</span></div>
          )}
          <div className="hint">{slot?.mode !== "cli"
            ? t("提交后会换掉接口密钥并重建容器，正在进行的对话会中断。请求照常判级，在面板里批准后执行。")
            : kind === "openclaw"
              ? t("提交后会把网关的监听地址、端口和令牌写进 ~/.openclaw/openclaw.json、打开聊天接口，再重启网关（没装成服务时在后台起一个，主机重启后不会自己起来），正在进行的对话会中断。请求照常判级，在面板里批准后执行。")
              : t("提交后会把接口服务的设置写进 ~/.hermes/.env 并重启它的网关，正在进行的对话会中断。请求照常判级，在面板里批准后执行。")}</div>
          <div className="row link-actions"><button className="btn" onClick={deny}><X />{t("取消")}</button><button className="btn primary" onClick={submit} disabled={busy || !slot || !bind || !portOK}><Check />{t("提交")}</button></div>
        </>
      )}
    </div>
  );
  else if (step === "running") body = <div className="empty sm"><LoaderCircle className="spin" />{t("等这个请求批准和执行完…")}</div>;
  else body = result?.ok
    ? <div className="note ok"><Check /><span>{t("接口服务已开启：{addr}。结果已经告诉 {from}，可以关掉这个窗口了。", { addr: (result.bind ?? "") + ":" + (result.port ?? ""), from })}</span></div>
    : <div className="note warn"><TriangleAlert /><span>{result?.error === "denied" ? t("已拒绝，已经告诉 {from}。", { from }) : t("没有完成（{why}），已经告诉 {from}。", { why: result?.error ?? "", from })}</span></div>;

  return (
    <div className="page link-page">
      <div className="topbar"><h1>{agent ? t("开启 {agent} 接口服务", { agent }) : t("开启 Agent 接口服务")}</h1></div>
      <div className="card"><div className="card-body col" style={{ gap: 14 }}>
        {body}
        {step === "done" && kind && <div className="row link-actions"><button className="btn" onClick={() => window.close()}>{t("关闭窗口")}</button></div>}
      </div></div>
    </div>
  );
}
