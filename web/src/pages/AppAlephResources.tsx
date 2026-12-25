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

type Body = Parameters<typeof api.appAlephResources>[0];
type Mode = NonNullable<Body["mode"]>;

const hex = (a: Uint8Array) => Array.from(a, (v) => v.toString(16).padStart(2, "0")).join("");

export function AppAlephResources({ host, instance, local, onClose }: { host: string; instance: string; local: string[]; onClose: () => void }) {
  const t = useT();
  const nav = useNavigate();
  const [bots, setBots] = useState<BotCard[]>([]);
  const [profile, setProfile] = useState("");
  const [op, setOp] = useState<Body["op"]>("connect");
  const [source, setSource] = useState(local.length === 1 ? local[0] : "");
  const [endpoint, setEndpoint] = useState("");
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
  const scope = [host, instance, profile, source, source ? "" : endpoint.trim()].join("\n");
  const prefix = binding.scope === scope ? binding.prefix : "";
  const matching = prefix ? refs.filter((s) => s.startsWith(prefix)) : [];
  useEffect(() => {
    let active = true;
    if (crypto.subtle) crypto.subtle.digest("SHA-256", new TextEncoder().encode(scope)).then((d) => {
      if (active) setBinding({ scope, prefix: "aleph-res-" + hex(new Uint8Array(d, 0, 12)) + "-" });
    }).catch(fail);
    return () => { active = false; };
  }, [scope]);
  const body: Body = { host, instance, profile, op, ...(connect ? { mode, local: source, endpoint: source ? "" : endpoint.trim(), secret } : {}) };
  const stamp = JSON.stringify(body);
  const preview = review?.stamp === stamp ? review.result : null;
  const assistant = bots.find((b) => b.profile === profile)?.name || t("默认助手");
  const impact = op !== "check" && <div className="ares-foot"><TriangleAlert /><span>{profile ? t("只重载这位助手。它正在回复时，请稍后重试。") : t("会重启整个 Hermes 实例，请等所有助手完成回复。不同用户请分开部署。")}</span></div>;
  const testScope = t("试连验证的是助手配置，无法确认常驻会话使用的授权。接入后请新开会话试搜。");
  const modes = [
    { value: "search", title: t("仅搜索"), hint: t("只列出匹配的资源"), icon: <Search /> },
    { value: "confirm", title: t("确认后保存"), hint: t("在 Aleph 确认后下载"), icon: <ShieldCheck /> },
    { value: "auto", title: t("自动保存"), hint: t("可直接提交下载"), icon: <Zap /> },
  ] as const;
  const reset = () => { setError(""); setReview(null); setAck(false); };
  const save = async () => {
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
      <button className={"btn " + (preview && op === "disconnect" ? "danger" : "primary")} disabled={busy || (connect && (!secret || (!source && !endpoint.trim()))) || (op === "disconnect" && !ack)} onClick={next}>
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
              <Select id="ares-source" disabled={busy} value={source} onChange={(v) => { reset(); setSource(v); setSecret(""); setDraft(""); }}
                options={[...local.map((x) => ({ value: x, label: t("同机 · {name}", { name: x }) })), { value: "", label: t("填写 HTTPS 地址") }]} /></div>}
          </div>
          {connect ? <>
            {!source && <input className="input mono" aria-label={t("Aleph 地址")} value={endpoint} placeholder="https://aleph.example.com/agent-resources" spellCheck={false} autoComplete="off" disabled={busy}
              onChange={(e) => { reset(); setEndpoint(e.target.value); setSecret(""); setDraft(""); }} />}
            <div><div className="section-title">{t("与 Aleph 授权一致的权限")}</div>
              <div className="ares-modes">{modes.map((m) => <button key={m.value} disabled={busy} aria-pressed={m.value === mode}
                onClick={() => { reset(); setMode(m.value); }}>{m.icon}<span><b>{m.title}</b><small>{m.hint}</small></span>{mode === m.value && <Check />}</button>)}</div>
            </div>
            <div className="ares-key">
              <label htmlFor="ares-key"><KeyRound />{t("Aleph 资源授权密钥")}</label>
              <small>{t("在 Aleph 的资源搜索设置里，为这位助手单独授权。密钥将存为应用密钥，审批时只显示引用。")}</small>
              {!crypto.subtle && <small>{t("请通过 HTTPS 或本机回环地址打开面板")}</small>}
              {matching.length > 0 && <Select disabled={busy} value={secret} onChange={(v) => { reset(); setSecret(v); setDraft(""); }}
                options={[{ value: "", label: t("粘贴新密钥") }, ...matching.map((v) => ({ value: v, label: v }))]} />}
              {!secret && <div className="ares-input"><input id="ares-key" type="password" className="input mono" placeholder="aleph_res_…" value={draft} spellCheck={false} autoComplete="new-password" disabled={busy} onChange={(e) => setDraft(e.target.value)} />
                <button className="btn" onClick={save} disabled={busy || !prefix || (!source && !endpoint.trim()) || !/^aleph_res_[A-Za-z0-9_-]{43}$/.test(draft.trim())}>{t("保存密钥")}</button></div>}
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
