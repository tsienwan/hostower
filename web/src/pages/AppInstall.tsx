// 应用的安装对话框：选主机、填参数和密钥，预览后生成安装请求。
import { useCallback, useEffect, useState } from "react";
import { Link, useNavigate } from "react-router-dom";
import { Eye, RefreshCw, Search, ShieldAlert, TriangleAlert } from "lucide-react";
import { api, isCliApp, type AIConfig, type AppInstallTarget, type AppItem, type AppParam, type AppPlanResult, type Preview } from "../api";
import { fail, toast, useStore } from "../store";
import { LevelBadge, Modal } from "../ui";
import { Select } from "../controls";
import { PreviewPanel } from "../shared";
import { DockerSetup } from "../DockerSetup";
import { ts, useT } from "../i18n";
import { afterSubmit } from "../quick";
import { AIConfigForm, AppIcon, ParamInput, SecretField, fill, paramShown, usedValues } from "./AppShared";
import { AliasText, hostNamed } from "../HostAlias";
import { AdapterSettings } from "./AppSearchAdapter";
import { validAdapterURL } from "./AppResourceKeys";
import { withVerify } from "../verify";

// ---------- 安装 ----------

interface Row { host: string; instance: string; params: Record<string, string>; secrets: Record<string, string> }

export function InstallDialog({ app, initialHost, onClose }: { app: AppItem; initialHost?: string; onClose: () => void }) {
  const t = useT();
  const nav = useNavigate();
  const hosts = useStore((s) => s.hosts);
  const owner = useStore((s) => s.boot?.user?.role === "owner");
  const params = app.params ?? [];
  const adapter = app.name === "aleph-search";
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
    return { host: h, instance: isCliApp(app.type) ? app.name : r.instance.trim(), ...usedValues(params, r.params, r.secrets), version: app.type === "npm" ? version.trim() : undefined, ai: withAI ? ai : undefined };
  });
  const body = { app: app.name, targets };
  const key = JSON.stringify(body);
  // 内容变了，之前的预览就作废。
  useEffect(() => { setPreview(null); setError(""); }, [key]);

  const changeHosts = (next: string[]) => {
    if (adapter) {
      if (busy) return;
      setCommon({ host: "", instance: app.name, params: defaults, secrets: {} });
      setPicked(next.slice(-1));
      return;
    }
    // 同名实例在不同主机上代表不同的使用人，不能随主机选择复制授权目标。
    if (app.name === "prowlarr") setCommon((v) => ({ ...v, params: { ...v.params, aleph: "", remote_aleph: "", search_url: "" } }));
    setPicked(next);
  };
  const toggle = (h: string) => changeHosts(picked.includes(h) ? picked.filter((x) => x !== h) : [...picked, h]);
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
      const r = await (adapter ? withVerify(() => api.appInstall(body)) : api.appInstall(body));
      const reqs = Array.isArray(r.requests) ? r.requests : [];
      if (r.error) toast(ts(r.error), "err");
      // 请求已经建好：关掉安装窗口，免得看起来像没开始、又点一次提交；批准后直接到请求页看安装进度。
      if (reqs.length > 0) onClose();
      await afterSubmit(nav, reqs, { watch: true });
    } catch (e) { fail(e); } finally { setBusy(false); setSending(false); }
  };
  // 每台主机分别设置过的，密钥还空着的也填上。
  const pickSecret = (name: string, v: string) => {
    setCommon((c) => ({ ...c, secrets: { ...c.secrets, [name]: v } }));
    setRows((rs) => Object.fromEntries(Object.entries(rs).map(([h, r]) => [h, { ...r, secrets: { ...r.secrets, [name]: r.secrets[name] || v } }])));
  };

  const shownHosts = hosts.filter((h) => !hostQuery.trim() || hostNamed(h, hostQuery.trim().toLowerCase()) || h.tags.some((x) => x.includes(hostQuery.trim())));
  const pv: Preview | null = preview?.targets ? { level: preview.level!, targets: preview.targets } : null;
  const groups = typeof preview?.requests === "number" ? preview.requests : 0;
  // 现在用得上的参数：分别设置时，只要有一台用得上就列出来，用不上的那几格空着。
  const eachOn = each && picked.length > 1;
  const used = params.filter((p) => (eachOn ? picked.some((h) => paramShown(p, rowOf(h).params)) : paramShown(p, common.params)));
  const plain = used.filter((p) => p.type !== "secret");
  const secretParams = used.filter((p) => p.type === "secret");

  // 监听地址可以选主机的隧道地址：每台主机不一样，所以只在装到一台、或者每台分别设置时列出来。
  const paramInput = (p: AppParam, value: string, onChange: (v: string) => void, id: string, host?: string) =>
    <ParamInput p={p} id={id} host={host} inner={app.private} value={value} onChange={onChange} />;
  const secretInput = (p: AppParam, value: string, onChange: (v: string) => void, id: string) =>
    <Select id={id} mono value={value} placeholder={t("选择密钥")} onChange={onChange}
      options={[...(p.optional ? [{ value: "", label: t("不设") }] : []), ...known.map((k) => ({ value: k, label: k }))]} />;

  return (
    <Modal wide="xl" title={t("安装 {app}", { app: ts(app.title) })} onClose={() => { if (!adapter || !busy) onClose(); }}
      footer={<>
        <button className="btn" disabled={adapter && busy} onClick={onClose}>{t("取消")}</button>
        <button className="btn" onClick={doPreview} disabled={busy || picked.length === 0 || (adapter && (!owner || !common.secrets.key || (!!common.params.public_url && !validAdapterURL(common.params.public_url))))}><Eye />{t("预览")}</button>
        <button className="btn primary" onClick={submit} disabled={busy || !preview?.targets || noDocker || (adapter && !owner)} title={noDocker ? t("有主机还没装 Docker") : undefined}>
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
        <label>{adapter ? t("选择主机") : t("安装到哪些主机")}<span className="muted num" style={{ marginLeft: 6 }}>{picked.length > 0 ? t("已选 {n} 台", { n: picked.length }) : ""}</span></label>
        <div className="row" style={{ gap: 6 }}>
          <div className="search grow"><Search /><input className="input" placeholder={t("按主机名或标签筛选")} aria-label={t("按主机名或标签筛选")} value={hostQuery} onChange={(e) => setHostQuery(e.target.value)} /></div>
          {!adapter && <button className="btn sm" onClick={() => changeHosts([...new Set([...picked, ...shownHosts.map((h) => h.name)])])}>{t("全选")}</button>}
          <button className="btn sm" onClick={() => changeHosts([])} disabled={picked.length === 0 || (adapter && busy)}>{t("清空")}</button>
        </div>
        <div className="app-hosts">
          {shownHosts.map((h) => (
            <label key={h.name} className={"app-host" + (picked.includes(h.name) ? " on" : "")}>
              <input type={adapter ? "radio" : "checkbox"} name={adapter ? "adapter-host" : undefined} disabled={adapter && busy} checked={picked.includes(h.name)} onChange={() => toggle(h.name)} />
              <span className="grow host-names"><span className="mono ellipsis">{h.name}</span><AliasText alias={h.alias} /></span>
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
            <span className="hint">{t("默认安装应用目录里验证过的版本。填 latest 可改用 npm 上标为 latest 的版本。如果系统的 Node.js 或 npm 不符合目录要求，会在用户目录安装经校验的 Node.js（含 npm），不改系统版本。")}</span>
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
      {adapter ? <AdapterSettings key={picked[0] ?? ""} host={picked[0] ?? ""} params={params} instance={common.instance} values={common.params}
        secret={common.secrets.key ?? ""} known={known} onKnown={setKnown} busy={busy} onBusy={setBusy}
        onInstance={(instance) => setCommon((r) => ({ ...r, instance }))}
        onValue={(k, v) => setCommon((r) => ({ ...r, params: { ...r.params, [k]: v } }))}
        onSecret={(v) => setCommon((r) => ({ ...r, secrets: { key: v } }))} />
        : isCliApp(app.type) ? (app.ai && (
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
                  {paramInput(p, common.params[p.name] ?? "", (v) => setCommon({ ...common, params: { ...common.params, [p.name]: v } }), "app-p-" + p.name, picked.length === 1 ? picked[0] : undefined)}
                  {p.hint && <span className="hint">{ts(p.hint)}</span>}
                </div>
              ))}
              {secretParams.map((p) => (
                <SecretField key={p.name} p={p} id={"app-s-" + p.name} instance={common.instance || app.name} value={common.secrets[p.name] ?? ""} onChange={(v) => pickSecret(p.name, v)}
                  known={known} onKnown={setKnown} empty={p.optional ? t("不设") : undefined} />
              ))}
              {secretParams.length > 0 && <div className="field" style={{ gridColumn: "1 / -1" }}><span className="hint">{t("值不会出现在命令和审计里：执行时由塔台写进主机上只有登录账号可读的 .env 文件。")}</span></div>}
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
                        {plain.map((p) => <td key={p.name}>{paramShown(p, r.params) && paramInput(p, r.params[p.name] ?? "", (v) => updateRow(h, (x) => ({ ...x, params: { ...x.params, [p.name]: v } })), `app-${h}-${p.name}`, h)}</td>)}
                        {secretParams.map((p) => <td key={p.name}>{paramShown(p, r.params) && secretInput(p, r.secrets[p.name] ?? "", (v) => updateRow(h, (x) => ({ ...x, secrets: { ...x.secrets, [p.name]: v } })), `app-${h}-s-${p.name}`)}</td>)}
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
