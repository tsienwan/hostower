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
import { RemoteAlephPicker } from "./AppPeerPicker";

type Body = Parameters<typeof api.appAlephResources>[0];
type Mode = NonNullable<Body["mode"]>;

const hex = (a: Uint8Array) => Array.from(a, (v) => v.toString(16).padStart(2, "0")).join("");

// 写入应用密钥前排除地址里的凭据、参数和路径变体。网关仍会独立验证地址。
function remoteAddress(value: string) {
  if (value.length > 300 || !/^https:\/\/(?:[a-zA-Z0-9.-]+|\[[0-9a-fA-F:.]+\])(?::[1-9]\d{0,4})?\/agent-resources$/.test(value)) return false;
  try {
    const { hostname } = new URL(value);
    if (hostname.startsWith("[")) return hostname !== "[::]" && hostname !== "[::1]" && !/^\[(?:fe[89ab]|ff)/.test(hostname);
    if (/^[0-9.]+$/.test(hostname)) return hostname === value.slice(8).split(/[:/]/)[0] &&
      !/^(?:127\.|169\.254\.|0\.0\.0\.0$|(?:22[4-9]|23\d)\.)/.test(hostname);
    return hostname.length <= 253 && hostname.includes(".") && !hostname.endsWith(".localhost") &&
      hostname.split(".").every((label) => /^[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?$/.test(label));
  } catch { return false; }
}

type Props = { host: string; instance: string; local: string[]; alephInstance?: string; alephUrl?: string; onClose: () => void };

export function AppAlephResources(props: Props) {
  // 安装列表会就地刷新。切到另一台主机、容器或指定的 Aleph 时，不沿用上一份草稿、密钥和预览。
  return <ResourceForm key={JSON.stringify([props.host, props.instance, props.alephInstance, props.alephUrl])} {...props} />;
}

function ResourceForm({ host, instance, local, alephInstance, alephUrl, onClose }: Props) {
  const t = useT();
  const nav = useNavigate();
  const [bots, setBots] = useState<BotCard[]>([]);
  const [profile, setProfile] = useState("");
  const [op, setOp] = useState<Body["op"]>("connect");
  const [chosen, setSource] = useState(local.length === 1 ? local[0] : "");
  const [address, setAddress] = useState("");
  const remote = alephUrl !== undefined;
  const fixed = alephInstance !== undefined;
  const conflict = remote && fixed;
  const source = remote ? "" : alephInstance ?? chosen;
  const endpoint = source ? "" : (alephUrl ?? address).trim();
  const missing = !remote && (fixed || !!source) && !local.includes(source);
  const ready = !conflict && !missing && (!!source || remoteAddress(endpoint));
  const [mode, setMode] = useState<Mode>("search");
  const [refs, setRefs] = useState<string[]>([]);
  const [binding, setBinding] = useState({ scope: "", prefix: "" });
  const [secret, setSecret] = useState("");
  const [draft, setDraft] = useState("");
  const [busy, setBusy] = useState(false);
  const [review, setReview] = useState<{ stamp: string; result: Preview } | null>(null);
  const [error, setError] = useState("");
  const [ack, setAck] = useState(false);

  useEffect(() => {
    let alive = true;
    api.crew().then(({ bots }) => {
      if (alive) setBots(bots.filter((b) => b.host === host && b.container === instance && b.ready));
    }).catch(fail);
    api.appSecrets().then(({ secrets }) => {
      if (alive) setRefs(secrets.filter((s) => s.name.startsWith("aleph-res-")).map((s) => s.name));
    }).catch(fail);
    return () => { alive = false; };
  }, [host, instance]);

  const connect = op === "connect";
  // 地址或助手变化时立即隐藏旧密钥，包含摘要尚未算完的这一帧。
  const scope = [host, instance, profile, source, endpoint].join("\n");
  const prefix = ready && binding.scope === scope ? binding.prefix : "";
  const matching = prefix ? refs.filter((s) => s.startsWith(prefix)) : [];
  useEffect(() => {
    let active = true;
    if (crypto.subtle) crypto.subtle.digest("SHA-256", new TextEncoder().encode(scope)).then((d) => {
      if (active) setBinding({ scope, prefix: "aleph-res-" + hex(new Uint8Array(d, 0, 12)) + "-" });
    }).catch(fail);
    return () => { active = false; };
  }, [scope]);
  const body: Body = { host, instance, profile, op, ...(connect ? { mode, local: source, endpoint, secret } : {}) };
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
      const name = prefix + hex(crypto.getRandomValues(new Uint8Array(8)));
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
      onClose();
      await afterSubmit(nav, Array.isArray(r.requests) ? r.requests : []);
    } catch (e) {
      if (!(e instanceof VerifyCancelled)) setError(e instanceof Error ? e.message : String(e));
    } finally { setBusy(false); }
  };
  return (
    <Modal wide title={t("接入 Aleph 资源")} onClose={onClose} footer={<>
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
        {preview ? <>
          <div className="ares-review"><CircleCheck /><div><b>{assistant}</b>
            {connect && <p>{modes.find((m) => m.value === mode)?.title} · {source || endpoint}</p>}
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
            {connect && <div className="field"><label htmlFor="ares-source">{t("Aleph 地址")}</label>
              {remote ? <output id="ares-source" className="ares-url mono">{ready ? endpoint : "—"}</output> :
                <Select id="ares-source" disabled={busy || fixed} value={source} onChange={(v) => { reset(); setSource(v); setSecret(""); setDraft(""); }}
                  options={fixed ? [{ value: source, label: t("同机 · {name}", { name: source }) }] : [...local.map((x) => ({ value: x, label: t("同机 · {name}", { name: x }) })), { value: "", label: t("远程 Aleph 或手填地址") }]} />}</div>}
          </div>
          {connect ? <>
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
            {t("我已在 Aleph 撤销这位助手的授权。这里仅移除托管配置，应用密钥请另行删除。")}</label>
            : <div className="note"><ShieldCheck /><span>{op === "check" ? <>{t("检查已托管的密钥、授权模式和可用工具，不发起搜索或下载。")}<br />{testScope}</> : t("仅在上次接入中断时，恢复之前的托管配置。")}</span></div>}
        </>}
        {!preview && impact}
        {error && <div className="note crit"><TriangleAlert /><span>{error}</span></div>}
      </div>
    </Modal>
  );
}
