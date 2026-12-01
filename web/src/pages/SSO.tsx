// 统一登录（Authelia）的设置：登录要求、Passkey、接入的应用（OIDC 客户端），以及哪些站点走它的登录。
// 设置写进 Authelia 容器里的配置，固定按高危（L2）审批；客户端密钥只选应用密钥的名字，值不经过页面。
import { useEffect, useState } from "react";
import { Link, useNavigate } from "react-router-dom";
import { Copy, Eye, Globe, LogIn, Plus, ShieldCheck, Trash2, TriangleAlert } from "lucide-react";
import { api, type AppInstalled, type AppPlanResult, type NetSite, type Preview, type SSOClient, type SSOConfig } from "../api";
import { backAfterApproval, fail, toast, useStore } from "../store";
import { Modal } from "../ui";
import { Select } from "../controls";
import { PreviewPanel } from "../shared";
import { VerifyCancelled, withVerify } from "../verify";
import { ts, useT } from "../i18n";

const idRe = /^[a-z0-9][a-z0-9-]{1,31}$/;

/** 从显示名猜一个客户端编号：小写字母、数字和连字符。 */
function slug(name: string) {
  return name.toLowerCase().replace(/[^a-z0-9]+/g, "-").replace(/^-+|-+$/g, "").slice(0, 32);
}

export function SSODialog({ host, instance, onClose }: { host: string; instance: string; onClose: () => void }) {
  const t = useT();
  const nav = useNavigate();
  const owner = useStore((s) => s.boot?.user?.role === "owner");
  const [rec, setRec] = useState<AppInstalled | null>(null);
  const [error, setError] = useState("");
  const [cfg, setCfg] = useState<SSOConfig>({ policy: "two_factor", passkey: false, clients: [] });
  const [known, setKnown] = useState<string[]>([]);
  const [callback, setCallback] = useState("");
  const [preview, setPreview] = useState<AppPlanResult | null>(null);
  const [perr, setPerr] = useState("");
  const [busy, setBusy] = useState(false);

  useEffect(() => {
    Promise.all([api.appsInstalled([host]), api.appSecrets().catch(() => ({ secrets: [] as { name: string }[] })), api.oidc().catch(() => null)]).then(([i, sec, o]) => {
      const h = i.hosts[0];
      if (h?.error) { setError(h.error); return; }
      const r = h?.installed.find((x) => x.instance === instance);
      if (!r) { setError(t("没有找到这个实例。")); return; }
      setRec(r); setKnown(sec.secrets.map((x) => x.name)); setCallback(o?.redirectUrl ?? "");
      try {
        const c = r.config?.sso ? JSON.parse(r.config.sso) as SSOConfig : null;
        if (c) setCfg({ policy: c.policy || "two_factor", passkey: !!c.passkey, clients: c.clients ?? [], autheliaUI: !!c.autheliaUI });
      } catch { /* 读不出来就用默认值 */ }
    }).catch((e) => setError(e instanceof Error ? e.message : String(e)));
  }, [host, instance, t]);

  const body = { host, instance, config: cfg };
  const key = JSON.stringify(body);
  useEffect(() => { setPreview(null); setPerr(""); }, [key]);
  const domain = rec?.params?.domain ?? "";
  const issuer = domain ? `https://${domain}` : "";
  const parent = domain.includes(".") ? domain.slice(domain.indexOf(".") + 1) : domain;

  const setClient = (i: number, p: Partial<SSOClient>) => setCfg((c) => ({ ...c, clients: c.clients.map((x, j) => j === i ? { ...x, ...p } : x) }));
  const addClient = (x?: SSOClient) => setCfg((c) => ({ ...c, clients: [...c.clients, x ?? { id: "", name: "", redirects: [""], auth: "client_secret_basic", secret: "" }] }));
  const hasHostower = cfg.clients.some((x) => x.id === "hostower");
  const ready = cfg.clients.every((x) => idRe.test(x.id) && x.name.trim() && x.redirects.some((u) => u.trim()) && (x.auth === "none" || !!x.secret));

  const doPreview = async () => {
    setBusy(true); setPerr("");
    try { setPreview(await api.appSSO({ ...body, preview: true })); } catch (e) { setPerr(e instanceof Error ? e.message : String(e)); } finally { setBusy(false); }
  };
  const submit = async () => {
    setBusy(true);
    try {
      const r = await api.appSSO(body);
      const reqs = Array.isArray(r.requests) ? r.requests : [];
      onClose();
      if (reqs[0]) nav(`/requests/${reqs[0].id}`, { state: backAfterApproval });
    } catch (e) { fail(e); } finally { setBusy(false); }
  };
  // 把面板自己的单点登录指向这个 Authelia：签发方、客户端编号、允许的账号（安装时填的邮箱）。改登录方式要先验证身份。
  const usePanel = async () => {
    setBusy(true);
    try {
      await withVerify(() => api.saveOIDC({ enabled: true, name: "Authelia", issuer, clientId: "hostower", allowed: rec?.params?.email ? [rec.params.email] : [], secret: "", clearSecret: true }));
      toast(t("面板的单点登录已经指向 {issuer}", { issuer }));
    } catch (e) { if (!(e instanceof VerifyCancelled)) fail(e); } finally { setBusy(false); }
  };
  const copy = (s: string) => navigator.clipboard?.writeText(s).then(() => toast(t("已复制"))).catch(fail);
  const pv: Preview | null = preview?.targets ? { level: preview.level!, targets: preview.targets } : null;

  return (
    <Modal wide="xl" title={t("统一登录：{name}", { name: instance })} onClose={onClose}
      footer={<>
        <button className="btn" onClick={onClose}>{t("取消")}</button>
        <button className="btn" onClick={doPreview} disabled={busy || !rec || !ready}><Eye />{t("预览")}</button>
        <button className="btn primary" onClick={submit} disabled={busy || !preview?.targets}>{t("提交")}</button>
      </>}>
      {error && <div className="note crit"><TriangleAlert /><span>{ts(error)}</span></div>}
      {!rec && !error && <div className="muted">{t("加载中…")}</div>}
      {rec && (
        <>
          <div className="note"><ShieldCheck /><span>{t("这里的设置写进 Authelia 的配置，先在容器里校验，通过才换上并重启它；不通过就保持原样。它决定谁能登录哪些站点和应用，所以按高危操作审批。")}</span></div>
          <div className="form-grid">
            <div className="field"><label>{t("登录要求")}</label>
              <Select value={cfg.policy} onChange={(v) => setCfg({ ...cfg, policy: v as SSOConfig["policy"] })} options={[
                { value: "two_factor", label: t("两步：密码加动态码，或密码加 Passkey"), hint: t("推荐") },
                { value: "one_factor", label: t("一步：只用密码，或只用 Passkey") }]} />
              <span className="hint">{cfg.policy === "two_factor"
                ? t("每次登录都要两样东西。密码被钓走了也登不进来。")
                : t("方便，但只靠密码时，密码一旦泄露就能登进所有接入的站点和应用。")}</span></div>
            <div className="field"><label>Passkey</label>
              <label className="check"><input type="checkbox" checked={cfg.passkey} onChange={(e) => setCfg({ ...cfg, passkey: e.target.checked })} />{t("允许只用 Passkey 登录（不输用户名和密码）")}</label>
              <span className="hint">{cfg.policy === "two_factor"
                ? t("Authelia 把只用 Passkey 算作一步：登录要求是两步时，用 Passkey 登录后还要再输一次密码。")
                : t("登录要求是一步时，按一下 Passkey 就能登录。")}</span></div>
            <div className="field"><label>{t("登录界面")}</label>
              <Select value={cfg.autheliaUI ? "authelia" : "hostower"} onChange={(v) => setCfg({ ...cfg, autheliaUI: v === "authelia" })} options={[
                { value: "hostower", label: t("Hostower 设计的（分栏）"), hint: t("推荐") },
                { value: "authelia", label: t("Authelia 自带的") }]} />
              <span className="hint">{t("只换外观，登录、两步验证和会话都还是 Authelia 在处理。登录页上不显示背后是什么服务、接了哪些应用。")}</span></div>
          </div>

          <div className="section-title">{t("登录要求覆盖的域名")}</div>
          <div className="hint">{t("{parent} 和它下面的所有子域名。站点要不要先登录，在“网络”页的站点上打开“需要登录”。", { parent: parent || "—" })}</div>
          <SitesUsingAuth />

          <div className="section-title row" style={{ gap: 8 }}>
            <span className="grow">{t("接入的应用（OIDC）")}</span>
            {!hasHostower && callback.startsWith("https://") && <button className="btn sm" onClick={() => addClient({ id: "hostower", name: "Hostower", redirects: [callback], auth: "none" })}><LogIn />{t("接入这个面板")}</button>}
            <button className="btn sm" onClick={() => addClient()}><Plus />{t("添加应用")}</button>
          </div>
          {!hasHostower && callback && !callback.startsWith("https://") && <div className="hint">{t("面板的访问地址不是 HTTPS（{url}），Authelia 不接受这样的回调地址：先给面板配好 HTTPS 的访问地址，才能接入这个面板。", { url: callback })}</div>}
          <div className="hint">{t("支持 OIDC 的应用（OpenList、Open WebUI、Portainer、New API 等）在它自己的设置里填下面这些，就能跳到 Authelia 登录。具体字段名和回调地址以应用自己的文档为准。")}</div>
          {issuer && <div className="row" style={{ gap: 8, flexWrap: "wrap", margin: "6px 0" }}>
            <span className="dim">{t("签发方（Issuer）")}</span><code className="mono">{issuer}</code>
            <button className="btn ghost icon sm" aria-label={t("复制")} title={t("复制")} onClick={() => copy(issuer)}><Copy /></button>
            <span className="dim">{t("发现文档")}</span><code className="mono">{issuer}/.well-known/openid-configuration</code>
          </div>}
          {cfg.clients.length === 0 && <div className="muted" style={{ fontSize: 12.5 }}>{t("还没有接入的应用。")}</div>}
          {cfg.clients.map((x, i) => (
            <div key={i} className="card" style={{ padding: 12, marginTop: 8 }}>
              <div className="form-grid">
                <div className="field"><label htmlFor={`sso-n-${i}`}>{t("显示名")}</label>
                  <input id={`sso-n-${i}`} className="input" value={x.name} maxLength={40} onChange={(e) => setClient(i, { name: e.target.value, ...(x.id === "" || x.id === slug(x.name) ? { id: slug(e.target.value) } : {}) })} placeholder="OpenList" /></div>
                <div className="field"><label htmlFor={`sso-i-${i}`}>{t("客户端编号（Client ID）")}</label>
                  <input id={`sso-i-${i}`} className="input mono" value={x.id} maxLength={32} onChange={(e) => setClient(i, { id: e.target.value.toLowerCase() })} placeholder="openlist" spellCheck={false} />
                  {x.id && !idRe.test(x.id) && <span className="hint" style={{ color: "var(--crit)" }}>{t("小写字母、数字和连字符，2 到 32 个字符。")}</span>}</div>
                <div className="field"><label>{t("应用怎么证明自己")}</label>
                  <Select value={x.auth} onChange={(v) => setClient(i, { auth: v as SSOClient["auth"] })} options={[
                    { value: "client_secret_basic", label: t("客户端密钥（client_secret_basic）"), hint: t("多数应用") },
                    { value: "client_secret_post", label: t("客户端密钥（client_secret_post）") },
                    { value: "none", label: t("公开客户端（PKCE，不要密钥）") }]} /></div>
                {x.auth !== "none" && <div className="field"><label>{t("客户端密钥")}</label>
                  <Select mono value={x.secret ?? ""} placeholder={t("选择密钥")} onChange={(v) => setClient(i, { secret: v })} options={known.map((k) => ({ value: k, label: k }))} />
                  <span className="hint">{known.length === 0 && owner ? <>{t("还没有应用密钥，先到 ")}<Link to="/credentials" style={{ color: "var(--accent)" }}>{t("凭据")}</Link>{t(" 页添加。")}</> : t("在应用里填同一个值。它在容器里算成摘要再存，主机上不留明文。")}</span></div>}
              </div>
              <div className="field"><label htmlFor={`sso-r-${i}`}>{t("回调地址（一行一个）")}</label>
                <textarea id={`sso-r-${i}`} className="textarea lines mono" rows={2} value={x.redirects.join("\n")} onChange={(e) => setClient(i, { redirects: e.target.value.split("\n") })}
                  placeholder="https://files.example.com/api/auth/sso_callback" spellCheck={false} />
                <span className="hint">{t("应用的设置页或文档里会给出，要是 https:// 开头的完整地址。")}</span></div>
              <div className="row" style={{ gap: 8 }}>
                {x.id === "hostower" && <button className="btn sm" disabled={busy || !owner} onClick={usePanel}><LogIn />{t("把面板的单点登录指向它")}</button>}
                <span className="grow" />
                <button className="btn ghost sm" onClick={() => setCfg((c) => ({ ...c, clients: c.clients.filter((_, j) => j !== i) }))}><Trash2 />{t("移除")}</button>
              </div>
              {x.id === "hostower" && <div className="hint">{t("先提交这里的设置、批准执行，再点“把面板的单点登录指向它”：签发方填 {issuer}，客户端编号 hostower，允许的账号是安装时填的邮箱。原来的登录方式照常可用。", { issuer: issuer || "—" })}</div>}
            </div>
          ))}

          <div className="section-title">{t("判级预览")}</div>
          {!preview && !perr ? <div className="muted" style={{ fontSize: 12.5 }}>{t("点“预览”，看要执行的命令和风险等级。预览没有任何副作用。")}</div> : <PreviewPanel preview={pv} error={perr} />}
          {preview?.targets && (
            <details className="app-details"><summary>{t("要执行的命令")}</summary><pre className="code" style={{ marginTop: 8 }}>{preview.targets[0].command}</pre></details>
          )}
        </>
      )}
    </Modal>
  );
}

/** 列出所有主机上打开了“需要登录”的站点：每台主机读一次网络页的只读状态，点了才读。 */
function SitesUsingAuth() {
  const t = useT();
  const hosts = useStore((s) => s.hosts);
  const [rows, setRows] = useState<{ host: string; site: NetSite }[] | null>(null);
  const [errs, setErrs] = useState<string[]>([]);
  const [loading, setLoading] = useState(false);
  const load = async () => {
    setLoading(true);
    const out: { host: string; site: NetSite }[] = [];
    const bad: string[] = [];
    await Promise.all(hosts.map(async (h) => {
      try {
        const v = await api.hostNetwork(h.name);
        for (const s of v.status.sites) if (s.auth) out.push({ host: h.name, site: s });
      } catch { bad.push(h.name); }
    }));
    out.sort((a, b) => a.site.address.localeCompare(b.site.address));
    setRows(out); setErrs(bad.sort()); setLoading(false);
  };
  if (!rows) return <div style={{ marginTop: 6 }}><button className="btn sm" disabled={loading || hosts.length === 0} onClick={load}><Globe />{loading ? t("读取中…") : t("列出走统一登录的站点")}</button></div>;
  return (
    <div style={{ marginTop: 6 }}>
      {rows.length === 0 ? <div className="muted" style={{ fontSize: 12.5 }}>{t("还没有站点打开“需要登录”。")}</div> : (
        <table className="table">
          <thead><tr><th>{t("站点")}</th><th>{t("主机")}</th><th>{t("不用登录的路径")}</th></tr></thead>
          <tbody>{rows.map((r) => (
            <tr key={r.host + r.site.address}>
              <td className="mono"><Link to={`/hosts/${encodeURIComponent(r.host)}?tab=network`}>{r.site.address}</Link></td>
              <td>{r.host}</td>
              <td className="mono muted">{r.site.bypass?.length ? r.site.bypass.join("  ") : "—"}</td>
            </tr>))}</tbody>
        </table>)}
      {errs.length > 0 && <div className="hint">{t("这几台主机读不到：{hosts}", { hosts: errs.join("、") })}</div>}
    </div>
  );
}
