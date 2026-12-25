// 接入的是 Aleph 已签发的单独授权。只把应用密钥的引用交给预览和审批。
import { useEffect, useState } from "react";
import { useNavigate } from "react-router-dom";
import { Bot, Check, CircleCheck, Eye, KeyRound, Search, ShieldCheck, TriangleAlert, Zap } from "lucide-react";
import { api, type BotCard, type Preview } from "../api";
import { Select } from "../controls";
import { useT } from "../i18n";
import { afterSubmit } from "../quick";
import { PreviewPanel } from "../shared";
import { fail } from "../store";
import { Modal } from "../ui";
import { VerifyCancelled, withVerify } from "../verify";
import { PeerPicker, RemoteAlephPicker } from "./AppPeerPicker";
import { adapterAddress, adapterScope, grantsOf, matchingGrants, remoteAddress, resourcePrefix, resourceScope, running, unhealthy, type ResourcePeer } from "./AppResourceKeys";

type Body = Parameters<typeof api.appAlephResources>[0];
type Mode = NonNullable<Body["mode"]>;

type Props = { host: string; instance: string; local: string[]; alephInstance?: string; alephUrl?: string;
  adapter?: ResourcePeer; adapters?: ResourcePeer[]; onClose: () => void; onSubmitted?: () => void };

export function AppAlephResources(props: Props) {
  // 安装列表会就地刷新。切到另一台主机、容器或指定的 Aleph 时，不沿用上一份草稿、密钥和预览。
  return <ResourceForm key={JSON.stringify([props.host, props.instance, props.alephInstance, props.alephUrl, props.adapter?.key, props.adapter?.params])} {...props} />;
}

function ResourceForm({ host, instance, local, alephInstance, alephUrl, adapter: fixedAdapter, adapters = [], onClose, onSubmitted }: Props) {
  const t = useT();
  const nav = useNavigate();
  const [bots, setBots] = useState<BotCard[]>([]);
  const [profile, setProfile] = useState("");
  const [op, setOp] = useState<Body["op"]>("connect");
  const [chosen, setSource] = useState(local.length === 1 ? local[0] :
    !local.length && adapters.length && alephInstance === undefined && alephUrl === undefined ? ":adapter" : "");
  const [adapterKey, setAdapterKey] = useState("");
  const useAdapter = !!fixedAdapter || chosen === ":adapter";
  const adapter = fixedAdapter ?? (useAdapter ? adapters.find((x) => x.key === adapterKey) : undefined);
  const target = adapter && adapterAddress(host, adapter.host, adapter.instance, adapter.params?.public_url);
  const [address, setAddress] = useState("");
  const remote = alephUrl !== undefined;
  const fixed = alephInstance !== undefined;
  const conflict = (remote && fixed) || (useAdapter && (remote || fixed));
  const source = useAdapter ? target?.local ?? "" : remote ? "" : alephInstance ?? chosen;
  const endpoint = useAdapter ? target?.endpoint ?? "" : source ? "" : (alephUrl ?? address).trim();
  const missing = !useAdapter && !remote && (fixed || !!source) && !local.includes(source);
  const ready = !conflict && !missing && (useAdapter ? !!target?.ready && !!adapter && running(adapter) : !!source || remoteAddress(endpoint));
  const [mode, setMode] = useState<Mode>("search");
  const [refs, setRefs] = useState<string[]>([]);
  const [loadingRefs, setLoadingRefs] = useState(true);
  const [binding, setBinding] = useState({ scope: "", prefix: "" });
  const [selected, setSecret] = useState("");
  const [draft, setDraft] = useState("");
  const [busy, setBusy] = useState(false);
  const [review, setReview] = useState<{ stamp: string; result: Preview } | null>(null);
  const [error, setError] = useState("");
  const [ack, setAck] = useState(false);

  useEffect(() => {
    let alive = true;
    api.crew().then(({ bots }) => {
      if (alive) setBots(bots.filter((b) => b.host === host && b.container === instance && b.ready && !!b.profile && b.profile !== "default"));
    }).catch(fail);
    api.appSecrets().then(({ secrets }) => {
      if (alive) setRefs(secrets.filter((s) => s.name.startsWith("aleph-res-")).map((s) => s.name));
    }).catch(fail).finally(() => { if (alive) setLoadingRefs(false); });
    return () => { alive = false; };
  }, [host, instance]);

  const connect = op === "connect";
  // 地址或助手变化时立即隐藏旧密钥，包含摘要尚未算完的这一帧。
  const scope = adapter ? adapterScope(adapter.host, adapter.instance, host, instance, profile, source, endpoint) :
    resourceScope(host, instance, profile, source, endpoint);
  const prefix = ready && binding.scope === scope ? binding.prefix : "";
  const matching = prefix ? refs.filter((s) => s.startsWith(prefix)) : [];
  useEffect(() => {
    let active = true;
    if (crypto.subtle) resourcePrefix(scope).then((value) => {
      if (active) setBinding({ scope, prefix: value });
    }).catch(fail);
    return () => { active = false; };
  }, [scope]);
  const grants = matchingGrants(grantsOf(adapter?.params?.grants), prefix, refs);
  const grant = grants.find((g) => g.ref === selected) ?? (grants.length === 1 ? grants[0] : undefined);
  const secret = useAdapter ? grant?.ref ?? "" : selected;
  const body: Body = { host, instance, profile, op, ...(connect ? { mode: useAdapter ? "search" : mode, local: source, endpoint, secret,
    ...(adapter ? { adapterHost: adapter.host, adapter: adapter.instance } : {}) } : {}) };
  const stamp = JSON.stringify(body);
  const valid = !conflict && (!connect || (!!secret && matching.includes(secret)));
  const preview = valid && review?.stamp === stamp ? review.result : null;
  const assistant = bots.find((b) => b.profile === profile)?.name || t("默认助手");
  const impact = op !== "check" && <div className="ares-foot"><TriangleAlert /><span>{profile ? t("只重载这位助手。它正在回复时，请稍后重试。") : t("会重启整个 Hermes 实例，请等所有助手完成回复。不同用户请分开部署。")}</span></div>;
  const testScope = t("试连验证的是助手配置，无法确认常驻会话使用的授权。接入后请新开会话试搜。");
  const modes = [
    { value: "search", title: t("仅搜索"), hint: t("只列出匹配的资源"), icon: <Search /> },
    { value: "confirm", title: t("确认后保存"), hint: t("在 Aleph 确认后下载"), icon: <ShieldCheck /> },
    { value: "auto", title: t("自动保存"), hint: t("可直接提交下载"), icon: <Zap /> },
  ] as const;
  const reset = () => { setError(""); setReview(null); setAck(false); };
  const selectAddress = (next: string) => {
    if (busy || next === address) return;
    reset();
    setAddress(next);
    setSecret("");
    setDraft("");
  };
  const save = async () => {
    if (!prefix || busy) return;
    setBusy(true);
    try {
      const name = prefix + Array.from(crypto.getRandomValues(new Uint8Array(8)), (v) => v.toString(16).padStart(2, "0")).join("");
      await api.putAppSecret(name, draft.trim());
      setDraft("");
      setRefs((old) => [name, ...old]);
      setSecret(name);
      reset();
    } catch (e) { fail(e); } finally { setBusy(false); }
  };
  const next = async () => {
    if (!valid || busy) return;
    setBusy(true);
    setError("");
    try {
      if (!preview) {
        const r = await api.appAlephResources({ ...body, preview: true });
        if (r.targets && r.level) setReview({ stamp, result: { targets: r.targets, level: r.level } });
        return;
      }
      const r = await withVerify(() => api.appAlephResources(body));
      (onSubmitted ?? onClose)();
      await afterSubmit(nav, Array.isArray(r.requests) ? r.requests : []);
    } catch (e) {
      if (!(e instanceof VerifyCancelled)) setError(e instanceof Error ? e.message : String(e));
    } finally { setBusy(false); }
  };
  return (
    <Modal wide title={fixedAdapter ? t("接入 Hermes") : t("接入 Aleph 资源")} onClose={onClose} footer={<>
      <button className="btn" disabled={busy} onClick={preview ? reset : onClose}>{preview ? t("返回") : t("取消")}</button>
      <button className={"btn " + (preview && op === "disconnect" ? "danger" : "primary")} disabled={busy || !valid || (op === "disconnect" && !ack)} onClick={next}>
        {preview ? <><Check />{t("提交审批")}</> : <><Eye />{t("预览")}</>}
      </button>
    </>}>
      <div className="ares">
        <div className="ares-top">
          <Bot /><span><b>{instance}</b><small>{host}</small></span>
          <Select disabled={busy || !!preview} value={op} onChange={(v) => { reset(); setOp(v as Body["op"]); setDraft(""); }}
            options={[{ value: "connect", label: t("接入或换钥") }, { value: "check", label: t("检查连接") }, { value: "disconnect", label: t("断开") }, { value: "recover", label: t("恢复中断的配置") }]} />
        </div>
        {!connect && (useAdapter || adapters.length > 0) && <div className="ares-foot"><TriangleAlert />
          <span>{t("此操作针对助手当前的资源连接，可能涉及其他 Aleph 或适配器。")}</span></div>}
        {preview ? <>
          <div className="ares-review"><CircleCheck /><div><b>{assistant}</b>
            {connect && <p>{adapter ? t("仅搜索") + " · " + adapter.key + " · " + grant?.name : modes.find((m) => m.value === mode)?.title} · {source || endpoint}</p>}
            <small>{t("预览只判级。批准后会从助手所在容器核对连接。")}</small>
            {(connect || op === "check") && <small>{testScope}</small>}</div></div>
          {impact}
          <PreviewPanel preview={preview} />
          <details className="app-details"><summary>{t("要执行的命令")}</summary><pre className="code">{preview.targets[0].command}</pre></details>
        </> : <>
          <div className={"ares-row" + (connect ? "" : " single")}>
            <div className="field"><label htmlFor="ares-bot">{t("助手")}</label>
              <Select id="ares-bot" disabled={busy} value={profile} onChange={(v) => { reset(); setProfile(v); setSecret(""); setDraft(""); }}
                options={[{ value: "", label: t("默认助手") }, ...bots.map((b) => ({ value: b.profile, label: b.name + " · " + b.profile }))]} /></div>
            {connect && <div className="field"><label htmlFor="ares-source">{fixedAdapter ? t("搜索适配器") : t("Aleph 地址")}</label>
              {fixedAdapter ? <output id="ares-source" className="ares-url mono">{fixedAdapter.key}</output> :
                remote ? <output id="ares-source" className="ares-url mono">{ready ? endpoint : "—"}</output> :
                <Select id="ares-source" disabled={busy || fixed} value={useAdapter ? ":adapter" : source} onChange={(v) => { reset(); setSource(v); setAdapterKey(""); setMode("search"); setAddress(""); setSecret(""); setDraft(""); }}
                  options={fixed ? [{ value: source, label: t("同机 · {name}", { name: source }) }] : [...local.map((x) => ({ value: x, label: t("同机 · {name}", { name: x }) })),
                    ...(adapters.length || useAdapter ? [{ value: ":adapter", label: t("搜索适配器") }] : []), { value: "", label: t("远程 Aleph 或手填地址") }]} />}</div>}
          </div>
          {connect && useAdapter ? <>
            {!fixedAdapter && <PeerPicker local={host} label={t("搜索适配器")} items={adapters.map((a) => {
              const to = adapterAddress(host, a.host, a.instance, a.params?.public_url);
              return { host: a.host, name: a.instance, selected: adapterKey === a.key, disabled: busy || !running(a) || !to.ready,
                note: unhealthy(a) ? t("不健康") : !running(a) ? t("未运行") : !to.ready ? t("跨主机接入需要适配器的 HTTPS 对外地址。") : to.endpoint || t("仅搜索"),
                pick: () => { reset(); setAdapterKey(a.key); setSecret(""); setDraft(""); } };
            })} />}
            {adapter && <div className="ares-key">
              <label htmlFor="ares-grant"><KeyRound />{t("助手授权")} · {t("仅搜索")}</label>
              {endpoint && ready && <small className="mono ares-url">{endpoint}</small>}
              {!crypto.subtle ? <small>{t("请通过 HTTPS 或本机回环地址打开面板")}</small> :
                !running(adapter) ? <small>{unhealthy(adapter) ? t("不健康") : t("未运行")}</small> :
                !ready ? <small>{t("跨主机接入需要适配器的 HTTPS 对外地址。")}</small> :
                loadingRefs || binding.scope !== scope ? <small>{t("正在读取…")}</small> :
                !grants.length ? <small>{t("未找到匹配的授权。请在适配器的“修改设置”中为这位助手添加授权并应用。")}</small> :
                <Select id="ares-grant" disabled={busy} value={secret} onChange={(v) => { reset(); setSecret(v); }}
                  options={grants.map((g) => ({ value: g.ref, label: g.name }))} />}
            </div>}
          </> : connect ? <>
            {missing && <div className="note crit"><TriangleAlert /><span>{t("同机的 Aleph 不可用，请检查安装与运行状态。")}</span></div>}
            {!fixed && !remote && !source && <div className="ares-remote" inert={busy}>
              <RemoteAlephPicker host={host} value={address} onChange={selectAddress} />
              <input className="input mono" aria-label={t("Aleph 地址")} value={address} placeholder="https://aleph.example.com/agent-resources" spellCheck={false} autoComplete="off" disabled={busy}
                onChange={(e) => selectAddress(e.target.value)} />
            </div>}
            {conflict ? <div className="note crit"><TriangleAlert /><span>{t("只能选择同机 Aleph 或远程地址中的一个。")}</span></div> :
              !missing && !source && !ready && <small>{t("请填写这台 Hermes 能访问的 Aleph HTTPS 地址，以 /agent-resources 结尾。")}</small>}
            <div><div className="section-title">{t("与 Aleph 授权一致的权限")}</div>
              <div className="ares-modes">{modes.map((m) => <button key={m.value} disabled={busy} aria-pressed={m.value === mode}
                onClick={() => { reset(); setMode(m.value); }}>{m.icon}<span><b>{m.title}</b><small>{m.hint}</small></span>{mode === m.value && <Check />}</button>)}</div>
            </div>
            <div className="ares-key">
              <label htmlFor={secret ? "ares-ref" : "ares-key"}><KeyRound />{t("Aleph 资源授权密钥")}</label>
              <small>{t("在 Aleph 为每位助手单独授权。共用密钥会共用权限和任务记录。不要填写 Prowlarr 的 API 密钥。审批时只显示应用密钥引用。")}</small>
              {!crypto.subtle && <small>{t("请通过 HTTPS 或本机回环地址打开面板")}</small>}
              {matching.length > 0 && <Select id="ares-ref" disabled={busy} value={secret} onChange={(v) => { reset(); setSecret(v); setDraft(""); }}
                options={[{ value: "", label: t("粘贴新密钥") }, ...matching.map((v) => ({ value: v, label: "aleph-res-…-" + v.slice(prefix.length) }))]} />}
              {!secret && <div className="ares-input"><input id="ares-key" type="password" className="input mono" placeholder="aleph_res_…" value={draft} spellCheck={false} autoComplete="new-password" disabled={busy || !ready} onChange={(e) => setDraft(e.target.value)} />
                <button className="btn" onClick={save} disabled={busy || !prefix || !/^aleph_res_[A-Za-z0-9_-]{43}$/.test(draft.trim())}>{t("保存密钥")}</button></div>}
            </div>
          </> : op === "disconnect" ? <label className="ares-ack"><input type="checkbox" checked={ack} onChange={(e) => setAck(e.target.checked)} />
            {t("我已在 Aleph 或搜索适配器撤销授权。这里仅移除助手的托管配置，应用密钥请另行删除。")}</label>
            : <div className="note"><ShieldCheck /><span>{op === "check" ? <>{t("检查已托管的密钥、授权模式和可用工具，不发起搜索或下载。")}<br />{testScope}</> : t("仅在上次接入中断时，恢复之前的托管配置。")}</span></div>}
        </>}
        {!preview && impact}
        {error && <div className="note crit"><TriangleAlert /><span>{error}</span></div>}
      </div>
    </Modal>
  );
}
