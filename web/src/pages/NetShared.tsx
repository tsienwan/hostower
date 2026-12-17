// 网络页各部分共用的小组件：预览并提交的弹窗、请求进度链接、端口输入和几个格式化函数。
import { useState } from "react";
import { Link, useNavigate } from "react-router-dom";
import { RefreshCw, ShieldAlert } from "lucide-react";
import { type NetPort, type NetSite, type Preview, type Req, type AppPlanResult, type SiteKind } from "../api";
import { backAfterApproval, fail } from "../store";
import { Modal } from "../ui";
import { Select } from "../controls";
import { PreviewPanel } from "../shared";
import { useT } from "../i18n";
import { afterSubmit } from "../quick";

export const portText = (p: NetPort) => `${p.port}/${p.proto}`;

/** 预览 + 提交的通用弹窗：先看判级和实际命令，再提交，提交后跳到请求页。 */
export function PlanDialog({ title, send, onClose, children, ready = true }: {
  title: string; send: (preview: boolean) => Promise<AppPlanResult>; onClose: () => void; children: React.ReactNode; ready?: boolean;
}) {
  const t = useT();
  const nav = useNavigate();
  const [preview, setPreview] = useState<AppPlanResult | null>(null);
  const [err, setErr] = useState("");
  const [busy, setBusy] = useState(false);
  const pv: Preview | null = preview?.targets ? { level: preview.level!, targets: preview.targets } : null;
  const doPreview = async () => {
    setBusy(true); setErr("");
    try { setPreview(await send(true)); } catch (e) { setErr(e instanceof Error ? e.message : String(e)); setPreview(null); } finally { setBusy(false); }
  };
  const submit = async () => {
    setBusy(true);
    try {
      const r = await send(false);
      const reqs = Array.isArray(r.requests) ? r.requests : [];
      onClose();
      await afterSubmit(nav, reqs);
    } catch (e) { fail(e); } finally { setBusy(false); }
  };
  return (
    <Modal wide title={title} onClose={onClose}
      footer={<><button className="btn" onClick={onClose}>{t("取消")}</button>
        <button className="btn" onClick={doPreview} disabled={busy || !ready}>{t("预览")}</button>
        <button className="btn primary" onClick={submit} disabled={busy || !preview?.targets}>{t("提交")}</button></>}>
      {/* 和弹窗正文一样的竖向间距：包了一层之后，正文的 gap 管不到里面的各个字段。 */}
      <div className="col" style={{ gap: 16 }} onChange={() => setPreview(null)}>{children}</div>
      <div className="section-title">{t("判级预览")}</div>
      {!preview && !err ? <div className="muted" style={{ fontSize: 12.5 }}>{t("点“预览”，看每台主机上实际要执行的命令和风险等级。预览没有任何副作用。")}</div> : <PreviewPanel preview={pv} error={err} />}
      {preview?.targets && <details className="app-details"><summary>{t("实际要执行的命令")}</summary><pre className="code" style={{ marginTop: 8 }}>{preview.targets[0].command}</pre></details>}
    </Modal>
  );
}

/**
 * 这台主机上还在等批准或执行中的请求里，意图符合 match 的最新一条。
 * 意图是服务端的固定写法（internal/gateway/network.go）。有它时不再给“安装”按钮，免得重复提交。
 */
export function activeReq(reqs: Req[], host: string, match: (intent: string) => boolean): Req | null {
  let latest: Req | null = null;
  for (const r of reqs) {
    if (r.state !== "pending" && r.state !== "running") continue;
    if (r.targets.length !== 1 || r.targets[0].host !== host || !match(r.intent)) continue;
    if (!latest || r.createdAt > latest.createdAt) latest = r;
  }
  return latest;
}

/** 代替“安装”按钮：显示请求走到哪一步，点了去看这条请求。 */
export function ReqLink({ req, running, name }: { req: Req; running: string; name?: string }) {
  const t = useT();
  return (
    <Link className="btn sm" to={`/requests/${req.id}`} state={backAfterApproval}>
      {req.state === "pending" ? <ShieldAlert /> : <RefreshCw className="spin" />}
      {name ? name + " · " : ""}{req.state === "pending" ? t("等待批准") : running}
    </Link>
  );
}

export function PortInput({ value, onChange }: { value: NetPort; onChange: (p: NetPort) => void }) {
  const t = useT();
  return (
    <div className="row" style={{ gap: 6 }}>
      <input className="input mono" style={{ width: 120 }} inputMode="numeric" aria-label={t("端口")} value={value.port || ""} placeholder="3001"
        onChange={(e) => onChange({ ...value, port: Number(e.target.value.replace(/\D/g, "")) || 0 })} />
      <div style={{ width: 100 }}><Select value={value.proto} onChange={(v) => onChange({ ...value, proto: v as "tcp" | "udp" })} options={[{ value: "tcp", label: "TCP" }, { value: "udp", label: "UDP" }]} /></div>
    </div>
  );
}

type T = ReturnType<typeof useT>;

export function kindLabel(t: T, k: SiteKind) {
  return k === "static" ? t("静态目录") : k === "redirect" ? t("跳转") : t("反向代理");
}

export function TLSBadge({ site }: { site: NetSite }) {
  const t = useT();
  switch (site.tls) {
    case "auto": return <span className="badge ok">{t("自动证书")}</span>;
    case "le": return <span className="badge ok">Let&apos;s Encrypt</span>;
    case "internal": return <span className="badge warn">{t("自签证书")}</span>;
    case "custom": return <span className="badge accent">{t("已有证书")}</span>;
    default: return <span className="badge neutral">{t("只用 HTTP")}</span>;
  }
}

/** 把秒数写成“1 小时”“10 分钟”这样的说法。 */
export function span(t: T, sec: number) {
  if (sec % 86400 === 0) return t("{n} 天", { n: sec / 86400 });
  if (sec % 3600 === 0) return t("{n} 小时", { n: sec / 3600 });
  if (sec % 60 === 0) return t("{n} 分钟", { n: sec / 60 });
  return t("{n} 秒", { n: sec });
}

export function Check({ checked, onChange, children }: { checked: boolean; onChange: (v: boolean) => void; children: React.ReactNode }) {
  return <label className="check"><input type="checkbox" checked={checked} onChange={(e) => onChange(e.target.checked)} />{children}</label>;
}

export const numIn = (v: string) => Number(v.replace(/\D/g, "")) || 0;

/** 主机清单里的地址去掉账号和端口，只留主机部分；本机、IPv6 和空地址不算（转发目标只收 IPv4 和主机名）。 */
/**
 * 防火墙有没有放行 TCP 端口 port（没启用防火墙算放行）。规则是检测时读到的原样写法：80、80/tcp、80,443/tcp、8000:8100/tcp、http、https。
 * 和服务端的 netcfg.portOpen 一致：添加站点时“同时放行”要不要显示，看的就是它。
 */
export function portOpen(fw: { tool: string; rules: string[] }, port: number): boolean {
  if (fw.tool !== "ufw" && fw.tool !== "firewalld") return true;
  const svc = port === 80 ? "http" : port === 443 ? "https" : "";
  return fw.rules.some((raw) => {
    const r = raw.toLowerCase();
    if (svc && r === svc) return true;
    const [ports, proto] = r.split("/");
    if (proto && proto !== "tcp") return false;
    return ports.split(",").some((p) => {
      const [lo, hi] = p.split(/[:-]/);
      const a = Number(lo), b = hi === undefined ? a : Number(hi);
      return Number.isInteger(a) && Number.isInteger(b) && lo !== "" && a <= port && port <= b;
    });
  });
}

export function hostOnly(addr: string): string {
  let a = addr.trim().slice(addr.lastIndexOf("@") + 1);
  if ((a.match(/:/g) ?? []).length > 1 || a.startsWith("[")) return "";
  a = a.split(":")[0].toLowerCase();
  return !a || a === "localhost" || a.startsWith("127.") ? "" : a;
}

/** 是不是 Tailscale 分配的地址（100.64 到 100.127 开头的那一段）。 */
export function inTailnet(addr: string): boolean {
  const m = /^100\.(\d+)\.\d+\.\d+$/.exec(addr);
  return !!m && Number(m[1]) >= 64 && Number(m[1]) <= 127;
}
