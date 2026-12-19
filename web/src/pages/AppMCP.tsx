// 一键把 Agent（Hermes Agent、OpenClaw 的脚本版和容器版，Claude Code、Codex）接到 Hostower 的 MCP 入口。
// 面板签发令牌、存成凭据，再提交一个普通请求把地址和令牌写进 Agent；令牌不显示、不进命令和审计。
import { useCallback, useEffect, useState } from "react";
import { Link, useNavigate } from "react-router-dom";
import { Eye, Plug, Unplug } from "lucide-react";
import { api, type AppItem, type AppPlanResult, type MCPToken, type Preview } from "../api";
import { fail } from "../store";
import { Modal, stamp } from "../ui";
import { Select } from "../controls";
import { PreviewPanel } from "../shared";
import { afterSubmit } from "../quick";
import { VerifyCancelled, withVerify } from "../verify";
import { ts, useT } from "../i18n";
import { AppIcon } from "./AppShared";

/** 和服务端一样的令牌名：主机名.实例名，不合规的字符换成短横线，最长 40 个字符。 */
export function mcpTokenName(host: string, instance: string): string {
  return (host + "." + instance).replace(/[^A-Za-z0-9._-]/g, "-").slice(0, 40);
}

export function AppMCPDialog({ host, instance, app, onClose }: { host: string; instance: string; app?: AppItem; onClose: () => void }) {
  const t = useT();
  const nav = useNavigate();
  const name = mcpTokenName(host, instance);
  const [token, setToken] = useState<MCPToken | null | undefined>(undefined);
  const [days, setDays] = useState("90");
  const [mode, setMode] = useState<"connect" | "disconnect">("connect");
  const [preview, setPreview] = useState<AppPlanResult | null>(null);
  const [perr, setPerr] = useState("");
  const [busy, setBusy] = useState(false);

  const load = useCallback(() => {
    api.mcpTokens().then((v) => setToken(v.tokens.find((x) => x.name === name && x.linked) ?? null)).catch((e) => { setToken(null); fail(e); });
  }, [name]);
  useEffect(() => { load(); }, [load]);
  useEffect(() => { setPreview(null); setPerr(""); }, [mode]);

  const body = { host, instance, days: Number(days), disconnect: mode === "disconnect" };
  const doPreview = async () => {
    setBusy(true); setPerr("");
    try { setPreview(await api.appMCP({ ...body, preview: true })); } catch (e) { setPerr(e instanceof Error ? e.message : String(e)); } finally { setBusy(false); }
  };
  const submit = async () => {
    setBusy(true);
    try {
      const r = mode === "connect" ? await withVerify(() => api.appMCP(body)) : await api.appMCP(body);
      onClose();
      await afterSubmit(nav, Array.isArray(r.requests) ? r.requests : []);
    } catch (e) { if (!(e instanceof VerifyCancelled)) fail(e); } finally { setBusy(false); }
  };
  const pv: Preview | null = preview?.targets ? { level: preview.level!, targets: preview.targets } : null;
  const expired = !!token?.expiresAt && new Date(token.expiresAt).getTime() < Date.now();

  return (
    <Modal wide title={t("把 {name} 接入 Hostower", { name: ts(app?.title) || instance })} onClose={onClose}
      footer={<>
        <button className="btn" onClick={onClose}>{t("取消")}</button>
        <button className="btn" onClick={doPreview} disabled={busy || token === undefined}><Eye />{t("预览")}</button>
        <button className={"btn " + (mode === "disconnect" ? "danger" : "primary")} onClick={submit} disabled={busy || !preview?.targets}>
          {mode === "disconnect" ? <><Unplug />{t("断开")}</> : <><Plug />{token ? t("重新接入") : t("接入")}</>}
        </button>
      </>}>
      <div className="row" style={{ gap: 12 }}>
        {app && <AppIcon app={app} size={36} />}
        <div className="grow" style={{ minWidth: 0 }}>
          <div style={{ fontWeight: 600 }}>{ts(app?.title) || instance} <span className="muted mono" style={{ fontWeight: 400 }}>{instance} · {host}</span></div>
          <div className="hint">{t("面板给它签发一个 MCP 令牌，把 Hostower 的地址写进它的配置、令牌写进只有登录账号能读的文件，最后试连一次。之后它能查看主机、提交请求：每条命令照常判级，按主机的档位决定要不要等你批准，L3 永远要你当场验证。令牌不会显示出来，也不会出现在命令和审计里。")}</div>
        </div>
      </div>

      <div className="setting-row">
        <div>
          <div className="setting-name">{t("现在的状态")}</div>
          <div className="setting-desc">
            {token === undefined ? t("加载中…")
              : token ? [t("已接入，令牌 {name}", { name: token.name }),
                expired ? t("已过期") : token.expiresAt ? t("{time} 到期", { time: stamp(token.expiresAt) }) : t("永久有效"),
                token.lastUsedAt ? t("最后使用 {time}", { time: stamp(token.lastUsedAt) }) : t("还没用过")].join(" · ")
              : t("还没接入")}
          </div>
        </div>
        {token && (
          <Select value={mode} disabled={busy} onChange={(v) => setMode(v as "connect" | "disconnect")} options={[
            { value: "connect", label: t("重新接入（换一个新令牌）") }, { value: "disconnect", label: t("断开") },
          ]} />
        )}
      </div>

      {mode === "connect" ? (
        <div className="setting-row">
          <div>
            <div className="setting-name">{t("令牌有效期")}</div>
            <div className="setting-desc">{t("到期后它就连不上了，到时候再接入一次。接入要先验证身份。")}</div>
          </div>
          <Select value={days} disabled={busy} onChange={setDays} options={[
            { value: "30", label: t("{n} 天", { n: 30 }) }, { value: "90", label: t("{n} 天", { n: 90 }) },
            { value: "365", label: t("{n} 天", { n: 365 }) }, { value: "0", label: t("永久") },
          ]} />
        </div>
      ) : (
        <div className="note warn"><Unplug /><span>{t("断开会马上吊销令牌，再提交一个请求把它配置里的 Hostower 和存着的令牌删掉。")}</span></div>
      )}

      <div className="hint">
        {t("要不要等你批准由主机的档位决定，在 ")}<Link to="/settings?tab=security" style={{ color: "var(--accent)" }} onClick={onClose}>{t("设置 → 安全 → 主机的档位")}</Link>{t(" 里改。")}
      </div>

      <div className="section-title">{t("判级预览")}</div>
      {!preview && !perr ? <div className="muted" style={{ fontSize: 12.5 }}>{t("点“预览”，看每台主机上实际要执行的命令和风险等级。预览没有任何副作用。")}</div> : <PreviewPanel preview={pv} error={perr} />}
      {preview?.targets && (
        <details className="app-details"><summary>{t("要执行的命令")}</summary><pre className="code" style={{ marginTop: 8 }}>{preview.targets[0].command}</pre></details>
      )}
    </Modal>
  );
}
