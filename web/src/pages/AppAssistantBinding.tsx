// 两边入口共用一套选择、预览和审批流程。只传应用密钥名，不读出密钥。
import { useEffect, useState } from "react";
import { useNavigate } from "react-router-dom";
import { ArrowLeftRight, Bot, ChevronLeft, KeyRound, Link2, Loader2, Network, RefreshCw, TriangleAlert, Unlink } from "lucide-react";
import { api, type BindingBody, type BindingPeer, type BindingView, type MemoryCheck } from "../api";
import { AliasOf } from "../HostAlias";
import { Select } from "../controls";
import { useT, ts } from "../i18n";
import { afterSubmit } from "../quick";
import { fail, useStore } from "../store";
import { LevelBadge, Modal } from "../ui";
import { VerifyCancelled, withVerify } from "../verify";
import { PlanPreview } from "./AppBackupCopy";
import { PeerPicker } from "./AppPeerPicker";
import { remoteAddress } from "./AppResourceKeys";

type Instance = { host: string; instance: string };
type Source = Instance & { aleph: boolean; onClose: () => void };
const message = (e: unknown) => e instanceof Error ? e.message : String(e);

function Endpoint({ at, aleph }: { at: Instance; aleph: boolean }) {
  return <div className="binding-end">
    {aleph ? <Network /> : <Bot />}
    <div><strong>{at.instance}</strong><span>{at.host} <AliasOf host={at.host} /></span></div>
  </div>;
}

function routeLabel(route: BindingPeer["route"], t: ReturnType<typeof useT>) {
  return route === "docker" ? t("同机 Docker 专网") : route === "tunnel" ? t("跨主机隧道")
    : route === "manual" ? t("需填写 Hermes 的 HTTPS 地址") : "HTTPS";
}

export function AssistantBinding(source: Source) {
  const { host, instance, aleph, onClose } = source;
  const t = useT();
  const hosts = useStore((s) => s.hosts);
  const names = [host, ...hosts.map((h) => h.name).filter((n) => n !== host)].join(",");
  const [view, setView] = useState<BindingView>();
  const [error, setError] = useState("");
  const [loading, setLoading] = useState(true);
  const [revision, refresh] = useState(0);
  const [choice, choose] = useState<BindingPeer>();
  const [unlink, setUnlink] = useState(false);
  useEffect(() => {
    let active = true;
    setView(undefined); setError(""); setLoading(true); choose(undefined); setUnlink(false);
    void (async () => {
      // 先查本机，不必等所有远端返回。网关每批都会带上本机，合并时仅保留本批主机。
      const list = names.split(",").slice(1);
      const peers: BindingPeer[] = [], offline: string[] = [];
      const first = await api.assistantBindings(host, instance, [host]);
      if (!active) return;
      const linked = first.binding?.host;
      if (linked && linked !== host && !first.problem) {
        const r = await api.assistantBindings(host, instance, [linked]);
        if (active) setView(r);
        return;
      }
      setView(first);
      if (first.binding || first.problem) return;
      peers.push(...(first.peers ?? [])); offline.push(...(first.offline ?? []));
      for (let i = 0; i < list.length && active; i += 16) {
        const batch = list.slice(i, i + 16);
        const r = await api.assistantBindings(host, instance, batch);
        if (!active) return;
        peers.push(...(r.peers ?? []).filter((p) => batch.includes(p.host)));
        offline.push(...(r.offline ?? []).filter((h) => batch.includes(h)));
        setView({ ...r, peers: [...peers], offline: [...offline] });
        if (r.binding || r.problem) break;
      }
    })().catch((e) => { if (active) setError(message(e)); })
      .finally(() => { if (active) setLoading(false); });
    return () => { active = false; };
  }, [host, instance, names, revision]);

  const binding = view?.binding;
  const other = view?.peers.find((p) => p.host === binding?.host && p.instance === binding?.instance);
  const problem = view?.problem || error || other?.reason || (binding && !other ? t("请检查实例状态和网络关联") : "");
  const back = () => { choose(undefined); setUnlink(false); };
  if (binding && unlink) return <Review source={source} target={binding} id={binding.id} back={back} />;
  if (!binding && choice && !view?.problem) return <Review source={source} target={choice} peer={choice} back={back} />;
  const title = aleph ? t("绑定 Hermes") : t("绑定 Aleph");
  const items = (view?.peers ?? []).map((peer) => ({
    host: peer.host, name: peer.instance, disabled: !!peer.reason || !!peer.bound,
    note: ts(peer.reason) || (peer.bound ? t("已绑定") : routeLabel(peer.route, t)), pick: () => choose(peer),
  }));
  return <Modal title={title} onClose={onClose} footer={<>
    <button type="button" className={binding ? "btn ghost icon" : "btn ghost"} disabled={loading} onClick={() => refresh(revision + 1)}
      title={t("刷新")} aria-label={t("刷新")}>
      <RefreshCw className={loading ? "spin" : ""} />{!binding && t("刷新")}
    </button>
    {binding && <button className="btn danger" disabled={!!problem || loading} onClick={() => setUnlink(true)}><Unlink />{t("解除绑定")}</button>}
    <button className="btn" onClick={onClose}>{t("关闭")}</button>
  </>}>
    <div className="binding">
      <div className="binding-pair">
        <Endpoint at={source} aleph={aleph} />
        {binding && <><ArrowLeftRight /><Endpoint at={binding} aleph={!aleph} /></>}
      </div>
      {binding && <div className="binding-status"><span className={"badge " + (problem ? "warn" : "ok")}><Link2 />{t("已绑定")}</span></div>}
      {problem && <div className="note warn"><TriangleAlert /><span>{ts(problem)}</span></div>}
      {!binding && !view?.problem && <>
        <p>{t("选择对方实例，预览双向绑定。资源权限仍需在 Aleph 中按助手授权。")}</p>
        <PeerPicker showHosts actions icon={aleph ? <Bot /> : <Network />} local={host} label={title}
          items={items} loading={loading} offline={view?.offline} />
      </>}
    </div>
  </Modal>;
}

function Review({ source, target, id, peer, back }: {
  source: Source; target: Instance; id?: string; peer?: BindingPeer; back: () => void;
}) {
  const t = useT();
  const nav = useNavigate();
  const manual = peer?.route === "manual";
  const autoKey = !manual && peer?.key && !peer.key.startsWith("aleph-res-") ? peer.key : "";
  const [key, setKey] = useState(autoKey);
  const [picking, setPicking] = useState(!autoKey);
  const [url, setURL] = useState("");
  const [ack, confirm] = useState(false);
  const [options, setOptions] = useState<string[]>();
  const [keyError, setKeyError] = useState("");
  const [review, setReview] = useState<{ stamp: string; check?: MemoryCheck; error?: string }>();
  const [busy, setBusy] = useState(false);
  useEffect(() => {
    if (!peer || !picking) return;
    let active = true;
    api.appSecrets().then(({ secrets }) => {
      if (active) setOptions(secrets.map((x) => x.name).filter((s) => !s.startsWith("aleph-res-")));
    }).catch((e) => { if (active) setKeyError(message(e)); });
    return () => { active = false; };
  }, [peer, picking]);

  const validURL = !manual || remoteAddress(url + "/agent-resources");
  // 服务端还会重新推导路由并核对这两个地址，预览后重配了反代或隧道需重新选择。
  const remote = peer && peer.route !== "docker";
  const hermesURL = manual ? url : peer?.hermesURL;
  const ready = peer ? !!key && validURL && (!manual || ack) && (!remote || (!!hermesURL && !!peer.alephURL)) : !!id;
  const body: BindingBody = {
    host: source.host, instance: source.instance, peerHost: target.host, peer: target.instance, preview: true,
    ...(peer ? { op: "bind", key, route: peer.route, ...(remote ? { alephURL: peer.alephURL, hermesURL } : {}) } : { op: "unbind", id }),
  };
  // 换地址、密钥或实例后，上一份预览即刻失效。迟到的响应不能放行另一组参数。
  const stamp = ready ? JSON.stringify(body) : "";
  useEffect(() => {
    setReview(undefined);
    if (!stamp) return;
    let active = true;
    api.setAssistantBinding(JSON.parse(stamp)).then(({ check }) => {
      if (active) setReview({ stamp, check });
    }).catch((e) => { if (active) setReview({ stamp, error: message(e) }); });
    return () => { active = false; };
  }, [stamp]);
  const current = review?.stamp === stamp ? review : undefined;
  const check = current?.check;
  const error = keyError || current?.error || (current && !check?.steps?.length ? t("未取得绑定预览，请返回重试。") : "");
  const submit = async () => {
    if (busy || !ready || !check?.steps?.length) return;
    setBusy(true);
    try {
      const r = await withVerify(() => api.setAssistantBinding({ ...body, preview: false }));
      if (!r.request) throw new Error(t("未收到审批请求，请检查活动记录。"));
      source.onClose();
      await afterSubmit(nav, [r.request], { watch: true });
    } catch (e) { if (!(e instanceof VerifyCancelled)) fail(e); } finally { setBusy(false); }
  };
  return <Modal title={peer ? t("双向绑定") : t("解除绑定")} onClose={() => { if (!busy) source.onClose(); }}
    footer={<>
      <button className="btn" disabled={busy} onClick={back}><ChevronLeft />{t("返回")}</button>
      <button className={peer ? "btn primary" : "btn danger"} disabled={busy || !ready || !check?.steps?.length} onClick={submit}>
        {busy ? <Loader2 className="spin" /> : peer ? <Link2 /> : <Unlink />}{t("提交审批")}
      </button>
    </>}>
    <div className="binding">
      <div className="binding-pair">
        <Endpoint at={source} aleph={source.aleph} /><ArrowLeftRight /><Endpoint at={target} aleph={!source.aleph} />
      </div>
      {peer && <div className="binding-status"><span className="badge neutral">{routeLabel(peer.route, t)}</span></div>}
      {remote && <dl className="binding-routes">
        <dt>Aleph</dt><dd className="mono">{peer.alephURL}</dd>
        {!manual && <><dt>Hermes</dt><dd className="mono">{peer.hermesURL}</dd></>}
      </dl>}
      {manual && <div className="field">
        <p>{t("手填时，HTTPS 地址和接口密钥必须与 Aleph 里已保存的 Hermes 连接一致。")}</p>
        <label htmlFor="binding-url">{t("Hermes 接口地址")}</label>
        <input id="binding-url" className="input mono" type="url" disabled={busy} value={url}
          autoComplete="off" spellCheck={false} placeholder="https://" aria-invalid={!!url && !validURL}
          onChange={(e) => { setURL(e.target.value.trim()); setKey(""); confirm(false); }} />
        <span className={"hint" + (url && !validURL ? " crit-text" : "")}>{t("填写 HTTPS 根地址，不含路径、参数或末尾的斜杠。")}</span>
      </div>}
      {peer && <div className="field">
        {!picking ? <div className="binding-key"><KeyRound />{t("Hermes 接口密钥")}<span className="mono">{autoKey}</span>
          <button className="btn sm" disabled={busy} onClick={() => { setPicking(true); setKey(""); }}>{t("选择密钥")}</button>
        </div> : <>
          <label htmlFor="binding-key">{t("Hermes 接口密钥")}</label>
          <Select id="binding-key" mono disabled={!validURL || busy || !options?.length} value={key}
            placeholder={t("选择密钥")} options={(options ?? []).map((s) => ({ label: s, value: s }))} onChange={setKey} />
          {options?.length === 0 && <span className="hint">{t("请先在“凭据”中保存此 Hermes 的接口密钥。")}</span>}
        </>}
        {manual && <label className="check"><input type="checkbox" disabled={!validURL || busy} checked={ack} onChange={(e) => confirm(e.target.checked)} />
          {t("我确认此地址属于选中的 Hermes 实例。")}</label>}
      </div>}
      {!peer && <p>{t("请先在 Aleph 撤销相关助手授权。解除绑定后会恢复原有地址设置。")}</p>}
      <div className="note warn"><TriangleAlert /><span>{t("将重建 Aleph 和 Hermes 两个容器，请等助手完成回复。")}</span></div>
      {error && <div className="note crit"><TriangleAlert /><span>{ts(error)}</span></div>}
      {ready && !current && <span className="hint"><Loader2 className="spin" size={14} /> {t("正在准备…")}</span>}
      {!!check?.steps?.length && <details className="app-details mem-steps binding-preview">
        <summary><LevelBadge level={check.level} label /> {t("要执行的步骤（{n}）", { n: check.steps.length })}</summary>
        <PlanPreview steps={check.steps} level={check.level} />
      </details>}
    </div>
  </Modal>;
}
