// Fail2ban 的设置对话框，以及站点和 Fail2ban 的日志查看。
import { useCallback, useEffect, useRef, useState } from "react";
import { RefreshCw, TriangleAlert } from "lucide-react";
import { api, type F2BConfig, type NetSite, type NetworkView } from "../api";
import { Modal } from "../ui";
import { ts, useT } from "../i18n";
import { Check, PlanDialog, numIn } from "./NetShared";

/** 安装 Fail2ban 或改它的设置：时长按分钟填。 */
export function F2BDialog({ host, data, onClose }: { host: string; data: NetworkView; onClose: () => void }) {
  const t = useT();
  const st = data.status;
  const f2b = st.fail2ban;
  const init: F2BConfig = f2b.config ?? { bantime: 3600, findtime: 600, maxretry: 5, ignore: [], jails: ["sshd"] };
  const [ban, setBan] = useState(Math.round(init.bantime / 60));
  const [find, setFind] = useState(Math.round(init.findtime / 60));
  const [retry, setRetry] = useState(init.maxretry);
  const [ignore, setIgnore] = useState(init.ignore.join("\n"));
  const [jails, setJails] = useState<string[]>(init.jails);
  const toggle = (j: string, on: boolean) => setJails(on ? [...jails, j] : jails.filter((x) => x !== j));
  const config: F2BConfig = { bantime: ban * 60, findtime: find * 60, maxretry: retry, ignore: ignore.split(/[\s,]+/).filter(Boolean), jails };
  const install = !f2b.installed;
  return (
    <PlanDialog title={install ? t("在 {host} 上安装 Fail2ban", { host }) : t("{host} 上的 Fail2ban 设置", { host })} onClose={onClose} ready={ban > 0 && find > 0 && retry > 0}
      send={(preview) => api.hostFail2ban(host, { action: install ? "install" : "config", config, preview })}>
      <div className="form-grid">
        <div className="field"><label htmlFor="f2b-retry">{t("失败几次就封")}</label>
          <input id="f2b-retry" className="input mono" inputMode="numeric" value={retry || ""} onChange={(e) => setRetry(numIn(e.target.value))} /></div>
        <div className="field"><label htmlFor="f2b-find">{t("统计时间窗口（分钟）")}</label>
          <input id="f2b-find" className="input mono" inputMode="numeric" value={find || ""} onChange={(e) => setFind(numIn(e.target.value))} /></div>
        <div className="field"><label htmlFor="f2b-ban">{t("封禁时长（分钟）")}</label>
          <input id="f2b-ban" className="input mono" inputMode="numeric" value={ban || ""} onChange={(e) => setBan(numIn(e.target.value))} /></div>
      </div>
      <div className="field"><label>{t("防护项")}</label>
        <div className="col" style={{ gap: 6 }}>
          <Check checked={jails.includes("sshd")} onChange={(v) => toggle("sshd", v)}>{t("SSH 登录（sshd，端口 {port}）", { port: st.sshPort })}</Check>
          {st.nginx.installed && <Check checked={jails.includes("nginx-http-auth")} onChange={(v) => toggle("nginx-http-auth", v)}>{t("Nginx 密码验证失败（nginx-http-auth）")}</Check>}
          {st.nginx.installed && <Check checked={jails.includes("nginx-botsearch")} onChange={(v) => toggle("nginx-botsearch", v)}>{t("扫描漏洞路径的机器人（nginx-botsearch）")}</Check>}
        </div>
      </div>
      <div className="field"><label htmlFor="f2b-ignore">{t("白名单（每行一个 IP 或网段）")}</label>
        <textarea id="f2b-ignore" className="textarea lines" rows={3} value={ignore} onChange={(e) => setIgnore(e.target.value)} spellCheck={false} placeholder={"192.0.2.10\n198.51.100.0/24"} />
        <span className="hint">{st.clientIp ? t("本机回环地址和 Hostower 的来源地址 {ip} 会自动加进去，不用填。", { ip: st.clientIp }) : t("本机回环地址会自动加进去，不用填。")}</span>
      </div>
      {install && !f2b.authLog && st.family === "debian" && <p className="hint">{t("这台主机没有 /var/log/auth.log，会让 Fail2ban 从 systemd 的日志里读 SSH 登录记录（顺带装 python3-systemd）。")}</p>}
      <div className="note"><TriangleAlert /><span>{install
        ? t("顺序是：先写好配置 → 安装 → 检查配置 → 启动。Fail2ban 改的是防火墙规则，这是高危操作，批准时要重新验证身份。")
        : t("改之前备份原来的设置，检查不通过就换回去。Fail2ban 改的是防火墙规则，这是高危操作，批准时要重新验证身份。")}</span></div>
    </PlanDialog>
  );
}

/** 看站点或 Fail2ban 的日志（最后 200 行，按纯文本显示）。site 为空时看 Fail2ban 的。 */
export function LogDialog({ host, site, onClose }: { host: string; site?: NetSite; onClose: () => void }) {
  const t = useT();
  const [kind, setKind] = useState<"access" | "error">("access");
  const [text, setText] = useState<string | null>(null);
  const [err, setErr] = useState("");
  // 切换日志种类或刷新时，先发出的请求可能后回来：只认最后一次的结果。
  const seq = useRef(0);
  const load = useCallback(() => {
    const n = ++seq.current;
    setText(null); setErr("");
    api.hostNetLog(host, site ? { kind, server: site.server, address: site.address } : { kind: "fail2ban" })
      .then((r) => { if (n === seq.current) setText(r.text); })
      .catch((e) => { if (n === seq.current) setErr(e instanceof Error ? e.message : String(e)); });
  }, [host, site, kind]);
  useEffect(() => { load(); }, [load]);
  return (
    <Modal wide="xl" title={site ? t("{addr} 的日志", { addr: site.address }) : t("Fail2ban 日志")} onClose={onClose}
      footer={<><button className="btn" onClick={load}><RefreshCw />{t("刷新")}</button><button className="btn primary" onClick={onClose}>{t("关闭")}</button></>}>
      {site && <div className="seg" role="tablist">
        <button role="tab" aria-selected={kind === "access"} className={kind === "access" ? "on" : ""} onClick={() => setKind("access")}>{t("访问日志")}</button>
        <button role="tab" aria-selected={kind === "error"} className={kind === "error" ? "on" : ""} onClick={() => setKind("error")}>{t("错误日志")}</button>
      </div>}
      {err ? <div className="note crit"><TriangleAlert /><span>{ts(err)}</span></div>
        : text === null ? <div className="muted">{t("加载中…")}</div>
        : text.trim() === "" ? <div className="muted">{t("没有内容（这个站点可能还没有访问，或者是旧版本添加的站点，没有单独的日志）。")}</div>
        : <pre className="code" style={{ maxHeight: "60vh", overflow: "auto" }}>{text}</pre>}
    </Modal>
  );
}

/**
 * 对外监听的端口：按“来源”分组的一张表。第一行是主机进程（SSH / 面板的端口带锁），其后每个直接发布到所有地址的容器一行。
 * 每条信息只出现一次：卡片头给出总数和“绕过防火墙”的数量，警告只有一句，表里的端口一律是中性的小标签；
 * 有风险的容器行用图标加文字标出来（不只靠颜色）。
 */
