// 应用的安装对话框：选主机、填参数和密钥，预览后生成安装请求。
import { useCallback, useEffect, useState } from "react";
import { Link, useNavigate } from "react-router-dom";
import { Check, Dices, Eye, Plus, RefreshCw, Search, ShieldAlert, TriangleAlert } from "lucide-react";
import { api, isCliApp, type AIConfig, type AppInstallTarget, type AppItem, type AppParam, type AppPlanResult, type Preview } from "../api";
import { fail, toast, useStore } from "../store";
import { LevelBadge, Modal } from "../ui";
import { Select } from "../controls";
import { PreviewPanel } from "../shared";
import { DockerSetup } from "../DockerSetup";
import { ts, useT } from "../i18n";
import { afterSubmit } from "../quick";
import { AIConfigForm, AppIcon, fill } from "./AppShared";

// ---------- 安装 ----------

/** 随机生成一个只含字母和数字的密码（在浏览器里生成，保存前你能看到它）。 */
function randomSecret(n = 24) {
  const chars = "ABCDEFGHJKLMNPQRSTUVWXYZabcdefghijkmnpqrstuvwxyz23456789";
  const buf = new Uint32Array(n);
  crypto.getRandomValues(buf);
  return Array.from(buf, (x) => chars[x % chars.length]).join("");
}

interface Row { host: string; instance: string; params: Record<string, string>; secrets: Record<string, string> }

export function InstallDialog({ app, initialHost, onClose }: { app: AppItem; initialHost?: string; onClose: () => void }) {
  const t = useT();
  const nav = useNavigate();
  const hosts = useStore((s) => s.hosts);
  const owner = useStore((s) => s.boot?.user?.role === "owner");
  const params = app.params ?? [];
  const defaults = Object.fromEntries(params.filter((p) => p.type !== "secret").map((p) => [p.name, p.default ?? ""]));
  const [picked, setPicked] = useState<string[]>(() => (initialHost && hosts.some((h) => h.name === initialHost) ? [initialHost] : []));
  const [hostQuery, setHostQuery] = useState("");
  const [common, setCommon] = useState<Row>({ host: "", instance: app.name, params: defaults, secrets: {} });
  const [each, setEach] = useState(false);
  const [rows, setRows] = useState<Record<string, Row>>({});
  const [version, setVersion] = useState(app.npm?.version ?? "");
  const [known, setKnown] = useState<string[]>([]);
  const [preview, setPreview] = useState<AppPlanResult | null>(null);
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);
  const [sending, setSending] = useState(false);
  const [newSecret, setNewSecret] = useState<{ param: string; name: string; value: string } | null>(null);
  const [withAI, setWithAI] = useState(false);
  const [ai, setAI] = useState<AIConfig>({ provider: app.ai?.providers[0]?.id ?? "" });
  // 容器应用：每台选中的主机有没有 Docker 和 Compose（null 表示还在检查）。缺的时候不能提交。
  const [docker, setDocker] = useState<Record<string, boolean | null>>({});
  const noDocker = app.type === "compose" && picked.some((h) => docker[h] === false);

  const loadSecrets = useCallback(() => api.appSecrets().then((r) => setKnown(r.secrets.map((x) => x.name))).catch(() => {}), []);
  useEffect(() => { loadSecrets(); }, [loadSecrets]);

  const rowOf = (h: string): Row => (each && rows[h]) || { ...common, host: h };
  const targets: AppInstallTarget[] = picked.map((h) => {
    const r = rowOf(h);
    return { host: h, instance: isCliApp(app.type) ? app.name : r.instance.trim(), params: r.params, secrets: r.secrets, version: app.type === "npm" ? version.trim() : undefined, ai: withAI ? ai : undefined };
  });
  const body = { app: app.name, targets };
  const key = JSON.stringify(body);
  // 内容变了，之前的预览就作废。
  useEffect(() => { setPreview(null); setError(""); }, [key]);

  const toggle = (h: string) => setPicked((p) => (p.includes(h) ? p.filter((x) => x !== h) : [...p, h]));
  const setEachOn = (on: boolean) => {
    if (on) setRows(Object.fromEntries(picked.map((h) => [h, rows[h] ?? { ...common, host: h, params: { ...common.params }, secrets: { ...common.secrets } }])));
    setEach(on);
  };
  const updateRow = (h: string, patch: (r: Row) => Row) => setRows((rs) => ({ ...rs, [h]: patch(rs[h] ?? { ...common, host: h }) }));

  const doPreview = async () => {
    setBusy(true); setError("");
    try { setPreview(await api.appInstall({ ...body, preview: true })); } catch (e) { setError(e instanceof Error ? e.message : String(e)); } finally { setBusy(false); }
  };
  const submit = async () => {
    setBusy(true); setSending(true);
    try {
      const r = await api.appInstall(body);
      const reqs = Array.isArray(r.requests) ? r.requests : [];
      if (r.error) toast(ts(r.error), "err");
      // 请求已经建好：关掉安装窗口，免得看起来像没开始、又点一次提交；批准后直接到请求页看安装进度。
      if (reqs.length > 0) onClose();
      await afterSubmit(nav, reqs, { watch: true });
    } catch (e) { fail(e); } finally { setBusy(false); setSending(false); }
  };
  const saveSecret = async () => {
    if (!newSecret) return;
    try {
      await api.putAppSecret(newSecret.name, newSecret.value);
      await loadSecrets();
      setCommon((c) => ({ ...c, secrets: { ...c.secrets, [newSecret.param]: newSecret.name } }));
      setRows((rs) => Object.fromEntries(Object.entries(rs).map(([h, r]) => [h, { ...r, secrets: { ...r.secrets, [newSecret.param]: r.secrets[newSecret.param] || newSecret.name } }])));
      setNewSecret(null);
      toast(t("已保存应用密钥"));
    } catch (e) { fail(e); }
  };

  const shownHosts = hosts.filter((h) => !hostQuery.trim() || h.name.toLowerCase().includes(hostQuery.trim().toLowerCase()) || h.tags.some((x) => x.includes(hostQuery.trim())));
  const pv: Preview | null = preview?.targets ? { level: preview.level!, targets: preview.targets } : null;
  const groups = typeof preview?.requests === "number" ? preview.requests : 0;
  const plain = params.filter((p) => p.type !== "secret");
  const secretParams = params.filter((p) => p.type === "secret");

  const paramInput = (p: AppParam, value: string, onChange: (v: string) => void, id: string) =>
    p.type === "enum"
      ? <Select id={id} mono value={value} onChange={onChange} options={(p.options ?? []).map((o) => ({ value: o, label: o }))} />
      : <input id={id} className="input mono" value={value} onChange={(e) => onChange(e.target.value)} spellCheck={false} inputMode={p.type === "port" ? "numeric" : undefined} />;
  const secretInput = (_p: AppParam, value: string, onChange: (v: string) => void, id: string) =>
    <Select id={id} mono value={value} placeholder={t("选择密钥")} onChange={onChange} options={known.map((k) => ({ value: k, label: k }))} />;

  return (
    <Modal wide="xl" title={t("安装 {app}", { app: app.title })} onClose={onClose}
      footer={<>
        <button className="btn" onClick={onClose}>{t("取消")}</button>
        <button className="btn" onClick={doPreview} disabled={busy || picked.length === 0}><Eye />{t("预览")}</button>
        <button className="btn primary" onClick={submit} disabled={busy || !preview?.targets || noDocker} title={noDocker ? t("有主机还没装 Docker") : undefined}>
          {sending ? <><RefreshCw className="spin" />{t("正在提交…")}</> : t("提交")}</button>
      </>}>
      <div className="row" style={{ gap: 12, alignItems: "flex-start" }}>
        <AppIcon app={app} size={44} />
        <div className="grow" style={{ minWidth: 0 }}>
          <div className="dim">{ts(app.description || app.summary)}</div>
          {app.notes && <div className="hint" style={{ marginTop: 4 }}>{ts(fill(app.notes, common.params))}</div>}
        </div>
      </div>
      {app.permissions.length > 0 && (
        <div className="note crit"><ShieldAlert /><span>{t("这个应用需要宿主机级权限：")}{[...new Set(app.permissions.map((p) => ts(p.reason)))].join(t("；"))}{t("。批准时要重新验证身份并手动输入确认内容。")}</span></div>
      )}

      <div className="field">
        <label>{t("安装到哪些主机")}<span className="muted num" style={{ marginLeft: 6 }}>{picked.length > 0 ? t("已选 {n} 台", { n: picked.length }) : ""}</span></label>
        <div className="row" style={{ gap: 6 }}>
          <div className="search grow"><Search /><input className="input" placeholder={t("按主机名或标签筛选")} aria-label={t("按主机名或标签筛选")} value={hostQuery} onChange={(e) => setHostQuery(e.target.value)} /></div>
          <button className="btn sm" onClick={() => setPicked([...new Set([...picked, ...shownHosts.map((h) => h.name)])])}>{t("全选")}</button>
          <button className="btn sm" onClick={() => setPicked([])} disabled={picked.length === 0}>{t("清空")}</button>
        </div>
        <div className="app-hosts">
          {shownHosts.map((h) => (
            <label key={h.name} className={"app-host" + (picked.includes(h.name) ? " on" : "")}>
              <input type="checkbox" checked={picked.includes(h.name)} onChange={() => toggle(h.name)} />
              <span className="mono ellipsis">{h.name}</span>
              {!h.status.online && h.status.known && <span className="badge neutral">{t("离线")}</span>}
              {app.type === "compose" && h.tags.includes("docker") && <span className="badge neutral">docker</span>}
            </label>
          ))}
        </div>
      </div>

      {app.type === "npm" ? (
        <div className="form-grid">
          <div className="field"><label htmlFor="app-ver">{t("版本")}</label>
            <input id="app-ver" className="input mono" value={version} onChange={(e) => setVersion(e.target.value)} spellCheck={false} />
            <span className="hint">{t("默认是目录里验证过的版本；填 latest 装 npm 上最新的版本。需要 Node.js {n} 以上，系统里没有时会自动装一份校验过的 Node.js。", { n: app.npm?.node ?? 18 })}</span>
          </div>
          <div className="field"><label>{t("装到哪里")}</label>
            <div className="dim" style={{ fontSize: 13 }}>{t("登录账号自己的目录，不用 sudo：")}<span className="mono">~/.hostower/npm</span>{t("，命令放在 ")}<span className="mono">~/.local/bin/{app.npm?.bins.join(", ")}</span></div>
          </div>
        </div>
      ) : null}
      {app.type === "binary" && (
        <div className="field"><label>{t("装到哪里")}</label>
          <div className="dim" style={{ fontSize: 13 }}>{t("下载上游发布的程序（固定在这个版本上，核对 SHA-512 后才放进去），不用 sudo：")}<span className="mono">~/.local/bin/{app.binary?.bins.join(", ")}</span></div>
        </div>
      )}
      {app.type === "script" && (
        <div className="field"><label>{t("装到哪里")}</label>
          <div className="dim" style={{ fontSize: 13 }}>{t("用上游自己的安装脚本（固定在这个版本上，核对内容后才运行）装进登录账号的目录：")}<span className="mono">~/{app.script?.home}</span>{t("，命令放在 ")}<span className="mono">~/.local/bin/{app.script?.bins.join(", ")}</span></div>
        </div>
      )}
      {isCliApp(app.type) ? (app.ai && (
        <>
          <label className="check"><input type="checkbox" checked={withAI} onChange={(e) => setWithAI(e.target.checked)} />{app.ai.vault ? t("装好后直接配置访问令牌，开箱即用") : t("装好后直接配置（API Key、模型供应商），开箱即用")}</label>
          {withAI && <AIConfigForm ai={app.ai} value={ai} onChange={setAI} known={known} onKnown={setKnown} />}
          {!withAI && app.ai.login && <span className="hint">{t("也可以装好后在“已安装”里配置，或者用订阅登录。")}</span>}
        </>)
      ) : (
        <>
          <div className="row between">
            <div className="section-title">{t("参数")}</div>
            {picked.length > 1 && <label className="check"><input type="checkbox" checked={each} onChange={(e) => setEachOn(e.target.checked)} />{t("每台主机分别设置")}</label>}
          </div>
          {!each || picked.length < 2 ? (
            <div className="form-grid">
              <div className="field"><label htmlFor="app-inst">{t("实例名")}</label>
                <input id="app-inst" className="input mono" value={common.instance} onChange={(e) => setCommon({ ...common, instance: e.target.value })} spellCheck={false} />
                <span className="hint">{t("也是主机上的目录名 ~/.hostower/apps/<实例名> 和 compose 项目名。同一台主机上装第二份时换个名字。")}</span>
              </div>
              {plain.map((p) => (
                <div key={p.name} className="field"><label htmlFor={"app-p-" + p.name}>{ts(p.title)}</label>
                  {paramInput(p, common.params[p.name] ?? "", (v) => setCommon({ ...common, params: { ...common.params, [p.name]: v } }), "app-p-" + p.name)}
                  {p.hint && <span className="hint">{ts(p.hint)}</span>}
                </div>
              ))}
              {secretParams.map((p) => (
                <div key={p.name} className="field"><label htmlFor={"app-s-" + p.name}>{ts(p.title)}</label>
                  <div className="row" style={{ gap: 6 }}>
                    <div className="grow" style={{ minWidth: 0 }}>{secretInput(p, common.secrets[p.name] ?? "", (v) => setCommon({ ...common, secrets: { ...common.secrets, [p.name]: v } }), "app-s-" + p.name)}</div>
                    {owner && <button className="btn sm" onClick={() => setNewSecret({ param: p.name, name: `${common.instance || app.name}-${p.name}`.replace(/[^a-z0-9._-]/g, "-"), value: randomSecret() })}><Plus />{t("新建")}</button>}
                  </div>
                  <span className="hint">{t("值不会出现在命令和审计里：执行时由塔台写进主机上只有登录账号可读的 .env 文件。")}</span>
                </div>
              ))}
            </div>
          ) : (
            <div className="table-wrap">
              <table className="table app-each">
                <thead><tr><th>{t("主机")}</th><th>{t("实例名")}</th>{plain.map((p) => <th key={p.name}>{ts(p.title)}</th>)}{secretParams.map((p) => <th key={p.name}>{ts(p.title)}</th>)}</tr></thead>
                <tbody>
                  {picked.map((h) => {
                    const r = rowOf(h);
                    return (
                      <tr key={h}>
                        <td className="mono">{h}</td>
                        <td><input className="input mono" aria-label={t("实例名")} value={r.instance} onChange={(e) => updateRow(h, (x) => ({ ...x, instance: e.target.value }))} spellCheck={false} /></td>
                        {plain.map((p) => <td key={p.name}>{paramInput(p, r.params[p.name] ?? "", (v) => updateRow(h, (x) => ({ ...x, params: { ...x.params, [p.name]: v } })), `app-${h}-${p.name}`)}</td>)}
                        {secretParams.map((p) => <td key={p.name}>{secretInput(p, r.secrets[p.name] ?? "", (v) => updateRow(h, (x) => ({ ...x, secrets: { ...x.secrets, [p.name]: v } })), `app-${h}-s-${p.name}`)}</td>)}
                      </tr>
                    );
                  })}
                </tbody>
              </table>
            </div>
          )}
          {secretParams.length > 0 && known.length === 0 && !owner && (
            <div className="note"><TriangleAlert /><span>{t("还没有应用密钥，请所有者先到 ")}<Link to="/credentials" style={{ color: "var(--accent)" }}>{t("凭据")}</Link>{t(" 页添加。")}</span></div>
          )}
        </>
      )}

      {newSecret && (
        <div className="card app-secret">
          <div className="section-title">{t("新建应用密钥")}</div>
          <div className="form-grid">
            <div className="field"><label htmlFor="ns-name">{t("名称")}</label><input id="ns-name" className="input mono" value={newSecret.name} onChange={(e) => setNewSecret({ ...newSecret, name: e.target.value })} spellCheck={false} /></div>
            <div className="field"><label htmlFor="ns-val">{t("值")}</label>
              <div className="row" style={{ gap: 6 }}>
                <input id="ns-val" className="input mono grow" value={newSecret.value} onChange={(e) => setNewSecret({ ...newSecret, value: e.target.value })} spellCheck={false} autoComplete="off" />
                <button className="btn ghost icon sm" title={t("随机生成")} aria-label={t("随机生成")} onClick={() => setNewSecret({ ...newSecret, value: randomSecret() })}><Dices /></button>
              </div>
              <span className="hint">{t("保存后就再也读不出来了（只写不读）：需要的话现在把它记到密码管理器里。")}</span>
            </div>
          </div>
          <div className="row" style={{ justifyContent: "flex-end", gap: 6 }}>
            <button className="btn sm" onClick={() => setNewSecret(null)}>{t("取消")}</button>
            <button className="btn primary sm" onClick={saveSecret} disabled={!newSecret.name || !newSecret.value || newSecret.value.includes("'")}><Check />{t("保存")}</button>
          </div>
        </div>
      )}

      {app.type === "compose" && picked.map((h) => <DockerSetup key={h} host={h} onReady={(ok) => setDocker((d) => ({ ...d, [h]: ok }))} />)}
      <div className="section-title">{t("判级预览")}</div>
      {!preview && !error
        ? <div className="muted" style={{ fontSize: 12.5 }}>{picked.length === 0 ? t("先选择主机。") : t("点“预览”，看每台主机上实际要执行的命令和风险等级。预览没有任何副作用。")}</div>
        : <PreviewPanel preview={pv} error={error} />}
      {groups > 1 && <div className="note"><TriangleAlert /><span>{t("这几台主机选的密钥不一样，会拆成 {n} 个请求分别审批。", { n: groups })}</span></div>}
      {preview?.targets && (
        <details className="app-details">
          <summary>{t("每台主机上的命令和 compose 文件")}</summary>
          {preview.targets.map((x) => (
            <div key={x.host} style={{ marginTop: 10 }}>
              <div className="row" style={{ gap: 8, marginBottom: 4 }}><span className="mono">{x.host}</span><LevelBadge level={x.level} /></div>
              <pre className="code">{x.command}</pre>
            </div>
          ))}
        </details>
      )}
    </Modal>
  );
}
