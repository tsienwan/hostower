// 给别的应用（比如 Aleph）开启容器版 Hermes Agent 的接口服务：那个应用在浏览器里生成接口密钥，
// 打开这一页（/link/hermes?from=它的地址），密钥经浏览器的跨窗口消息交过来，不进网址、不经过它的服务器。
// 所有者确认来源、选实例和监听地址后，这里把密钥存成应用密钥，再走普通的“修改设置”请求（照常判级、审批）。
// 结果只回给 from 那个地址，里面没有密钥。
//
// 消息格式（v 为 1）：
//   本页 → 打开它的页面：{ type: "hostower.hermes.ready", v }             所有者点了“允许”以后发一次
//   打开它的页面 → 本页：{ type: "hostower.hermes.key", v, key }           来源必须等于 from
//   本页 → 打开它的页面：{ type: "hostower.hermes.result", v, ok, error?, host?, instance?, bind?, port?, url? }
import { useEffect, useMemo, useRef, useState } from "react";
import { useNavigate } from "react-router-dom";
import { Check, KeyRound, Link2, LoaderCircle, ShieldAlert, TriangleAlert, X } from "lucide-react";
import { api, type AppInstalled, type Req } from "../api";
import { fail, useStore } from "../store";
import { Select } from "../controls";
import { afterSubmit } from "../quick";
import { useT } from "../i18n";
import { ParamInput } from "./AppShared";

const V = 1;
const APP = "hermes-docker";
const KEY_RE = /^[A-Za-z0-9._~-]{32,256}$/;
const DONE: Req["state"][] = ["done", "failed", "denied", "rejected", "expired", "cancelled", "interrupted"];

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

/** 应用密钥名：hermes-api.主机.实例，只留小写字母、数字、点、下划线、连字符。 */
export function linkSecretName(host: string, instance: string): string {
  return ("hermes-api." + host + "." + instance).toLowerCase().replace(/[^a-z0-9._-]/g, "-").slice(0, 60);
}

type Slot = { host: string; rec: AppInstalled };

export default function HermesLinkPage() {
  const t = useT();
  const nav = useNavigate();
  const owner = useStore((s) => s.boot?.user?.role === "owner");
  const from = useMemo(() => linkOrigin(new URLSearchParams(location.search).get("from")), []);
  const opener = typeof window !== "undefined" ? (window.opener as Window | null) : null;
  const [step, setStep] = useState<"confirm" | "key" | "form" | "running" | "done">("confirm");
  const [result, setResult] = useState<Result | null>(null);
  const keyRef = useRef("");
  const [slots, setSlots] = useState<Slot[] | null>(null);
  const [others, setOthers] = useState(0);
  const [pick, setPick] = useState("");
  const [bind, setBind] = useState("");
  const [busy, setBusy] = useState(false);

  const send = (msg: object) => { if (opener && from) opener.postMessage({ v: V, ...msg }, from); };
  const finish = (r: Result) => { setResult(r); setStep("done"); send({ type: "hostower.hermes.result", ...r }); };

  // 收密钥：只认 from 发来的、格式对的；收到一次就不再收。
  useEffect(() => {
    if (step !== "key" || !from) return;
    const onMsg = (e: MessageEvent) => {
      if (e.origin !== from || e.source !== opener) return;
      const d = e.data as { type?: string; v?: number; key?: unknown } | null;
      if (!d || d.type !== "hostower.hermes.key" || d.v !== V) return;
      if (typeof d.key !== "string" || !KEY_RE.test(d.key)) { finish({ ok: false, error: "bad-key" }); return; }
      keyRef.current = d.key;
      setStep("form");
    };
    window.addEventListener("message", onMsg);
    send({ type: "hostower.hermes.ready" });
    const timer = window.setTimeout(() => { if (!keyRef.current) finish({ ok: false, error: "no-key" }); }, 15000);
    return () => { window.removeEventListener("message", onMsg); window.clearTimeout(timer); };
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [step, from]);

  // 列出各台主机上的容器版 Hermes。
  useEffect(() => {
    if (step !== "form" || slots) return;
    (async () => {
      try {
        const hs = (await api.hosts()).hosts.map((h) => h.name);
        const all = await api.appsInstalledAll(hs);
        const got: Slot[] = [];
        let cli = 0;
        for (const ha of all) for (const r of ha.installed ?? []) {
          if (r.app === APP && r.known && !r.movedTo) got.push({ host: ha.host, rec: r });
          else if (r.app === "hermes-agent") cli++;
        }
        setSlots(got); setOthers(cli);
        if (got.length > 0) { setPick(got[0].host + "/" + got[0].rec.instance); setBind(got[0].rec.params?.bind ?? "127.0.0.1"); }
      } catch (e) { fail(e); setSlots([]); }
    })();
  }, [step, slots]);

  const slot = slots?.find((s) => s.host + "/" + s.rec.instance === pick);
  const port = slot?.rec.params?.port ?? "8642";

  const submit = async () => {
    if (!slot || !keyRef.current) return;
    setBusy(true);
    try {
      const name = linkSecretName(slot.host, slot.rec.instance);
      await api.putAppSecret(name, keyRef.current);
      const r = await api.appConfigure({ host: slot.host, instance: slot.rec.instance, params: { bind }, secrets: { api_key: name } });
      const reqs = Array.isArray(r.requests) ? r.requests : [];
      if (reqs.length !== 1) throw new Error(r.error || t("没有生成请求"));
      setStep("running");
      await afterSubmit(nav, reqs);
      watch(reqs[0].id, slot);
    } catch (e) { fail(e); } finally { setBusy(false); }
  };

  // 等请求结束：批准、执行都在面板里照常进行，这里只看结果。
  const watch = (id: string, s: Slot) => {
    const tick = async () => {
      try {
        const q = await api.request(id);
        if (!DONE.includes(q.state)) { window.setTimeout(tick, 2000); return; }
        keyRef.current = "";
        if (q.state !== "done") { finish({ ok: false, error: q.state, host: s.host, instance: s.rec.instance }); return; }
        const url = bind === "0.0.0.0" ? undefined : "http://" + bind + ":" + port;
        finish({ ok: true, host: s.host, instance: s.rec.instance, bind, port, url });
      } catch { window.setTimeout(tick, 4000); }
    };
    tick();
  };

  const deny = () => { finish({ ok: false, error: "denied" }); };

  let body: React.ReactNode;
  if (!from) body = <div className="note crit"><TriangleAlert /><span>{t("这个链接缺少发起方的地址，或者地址不合规：请从发起的应用里重新打开。")}</span></div>;
  else if (!opener) body = <div className="note warn"><TriangleAlert /><span>{t("没找到打开这一页的窗口：请回到 {from}，在那里重新点一次。如果刚才要先登录，登录以后也要重新点一次。", { from })}</span></div>;
  else if (!owner) body = <div className="note crit"><ShieldAlert /><span>{t("只有所有者能做这件事。")}</span></div>;
  else if (step === "confirm") body = (
    <div className="col" style={{ gap: 14 }}>
      <div className="link-who"><Link2 /><div><b className="mono">{from}</b><span className="muted">{t("请求在一台主机上开启 Hermes Agent 的接口服务，并换成它生成的接口密钥。")}</span></div></div>
      <div className="note warn"><ShieldAlert /><span>{t("拿到接口密钥就能让 Hermes Agent 执行命令。只在这个地址是你自己的应用时才允许。")}</span></div>
      <div className="row link-actions"><button className="btn" onClick={deny}><X />{t("拒绝")}</button><button className="btn primary" onClick={() => setStep("key")}><Check />{t("允许")}</button></div>
    </div>
  );
  else if (step === "key") body = <div className="empty sm"><LoaderCircle className="spin" />{t("正在等 {from} 交来接口密钥…", { from })}</div>;
  else if (step === "form") body = !slots ? <div className="empty sm"><LoaderCircle className="spin" />{t("正在查各台主机上的 Hermes Agent…")}</div> : (
    <div className="col" style={{ gap: 14 }}>
      <div className="note ok"><KeyRound /><span>{t("已收到接口密钥。它只存成这个实例的应用密钥，不会显示，也不会出现在命令和审计里。")}</span></div>
      {slots.length === 0 ? (
        <div className="note warn"><TriangleAlert /><span>{others > 0 ? t("只找到脚本安装的 Hermes Agent，它还不能这样开启接口服务：请改装容器版，或者按 Hermes 的文档手动配置。") : t("还没有装容器版的 Hermes Agent：先在“应用”里装一个。")}</span></div>
      ) : (
        <>
          <div className="field"><label htmlFor="hl-inst">{t("实例")}</label>
            <Select id="hl-inst" mono value={pick} onChange={(v) => { setPick(v); const s = slots.find((x) => x.host + "/" + x.rec.instance === v); setBind(s?.rec.params?.bind ?? "127.0.0.1"); }}
              options={slots.map((s) => ({ value: s.host + "/" + s.rec.instance, label: s.rec.instance + " · " + s.host, hint: (s.rec.params?.bind ?? "") + ":" + (s.rec.params?.port ?? "") }))} />
          </div>
          <div className="field"><label htmlFor="hl-bind">{t("监听地址")}</label>
            <ParamInput p={{ name: "bind", title: "", type: "bind" }} id="hl-bind" host={slot?.host} value={bind} onChange={setBind} />
            <span className="hint">{t("发起的应用要能访问到这个地址。在另一台主机上时选隧道地址；不要选所有网卡。")}</span>
          </div>
          <div className="hint">{t("提交后会换掉接口密钥并重建容器，正在进行的对话会中断。请求照常判级，在面板里批准后执行。")}</div>
          <div className="row link-actions"><button className="btn" onClick={deny}><X />{t("取消")}</button><button className="btn primary" onClick={submit} disabled={busy || !slot || !bind}><Check />{t("提交")}</button></div>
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
      <div className="topbar"><h1>{t("开启 Hermes 接口服务")}</h1></div>
      <div className="card"><div className="card-body col" style={{ gap: 14 }}>
        {body}
        {step === "done" && <div className="row link-actions"><button className="btn" onClick={() => window.close()}>{t("关闭窗口")}</button></div>}
      </div></div>
    </div>
  );
}
