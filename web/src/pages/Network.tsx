// 主机的网络入口：防火墙放行端口；Caddy / Nginx 站点和证书；Fail2ban；Tailscale；WireGuard；对外监听的端口。
// 这一页没有自己的执行通道：现状是只读检测，改动都变成请求，走判级和审批
// （改防火墙、Fail2ban、Tailscale 和 WireGuard 是 L2，改站点、申请和续期证书是 L1）。远端的内容（日志、证书信息）一律按纯文本显示。
import { useCallback, useEffect, useRef, useState } from "react";
import { useSearchParams } from "react-router-dom";
import { Ban, ExternalLink, FileText, Globe, KeyRound, Lock, Pencil, Play, Plus, RefreshCw, Settings2, Shield, ShieldCheck, ShieldOff, Trash2, TriangleAlert } from "lucide-react";
import { api, type NetPort, type NetSite, type NetworkView } from "../api";
import { onHost, useRequestFinished, useStore } from "../store";
import { Empty } from "../ui";
import { cached, remember } from "../cache";
import { ts, useT } from "../i18n";
import { TailscaleCard } from "./Tailscale";
import { WireGuardCard } from "./WireGuard";
import { F2BDialog, LogDialog } from "./NetFail2ban";
import { AllowDialog, PingDialog, SetupDialog } from "./NetFirewall";
import { PlanDialog, ReqLink, TLSBadge, activeReq, kindLabel, portText, span } from "./NetShared";
import { SiteDialog, SiteGuide } from "./NetSite";
import { SiteCheckButton, SiteCheckHint, SiteCheckLine } from "./SiteCheck";
import { SSHCertCard } from "./SSHCert";

/** “SSH 登录”卡片夹在防火墙和站点中间：先把它的状态读进缓存再画，免得它晚一步插进来。读不到就算了，那张卡片自己还会再读。 */
const readCert = async (host: string) => {
  if (cached("sshcert:" + host)) return;
  try { remember("sshcert:" + host, await api.hostSSHCert(host)); } catch { /* 不显示那张卡片就是了 */ }
};

export function NetworkPanel({ host }: { host: string }) {
  const t = useT();
  const [sp, setSp] = useSearchParams();
  const reqs = useStore((s) => s.requests);
  const [data, setData] = useState<NetworkView | null>(() => (cached("sshcert:" + host) ? cached<NetworkView>("net:" + host) ?? null : null));
  const [error, setError] = useState("");
  const [loading, setLoading] = useState(false);
  // 这次进来重新检测过没有：没检测完之前画的是上次的现状，改设置的表单会拿它当初值，所以按钮先禁用。
  const [fresh, setFresh] = useState(false);
  const [dialog, setDialog] = useState<null | "setup" | "allow" | "ping" | "site" | "caddy" | "nginx" | "start-caddy" | "start-nginx" | "f2b" | { remove: NetPort } | { unsite: string } | { editSite: NetSite }
    | { log: string } | { cert: "dry-run" | "renew" } | { force: string } | { unban: { jail: string; ip: string } } | { uninstall: "caddy" | "nginx" }>(null);
  const [purge, setPurge] = useState(false);
  const toF2b = useRef(false);
  // 从应用页跳过来时带着端口：直接打开“添加站点”。
  const presetPort = Number(sp.get("port")) || 0;

  const load = useCallback(() => {
    setLoading(true); setError("");
    // 先连上主机、再读登录状态：反过来的话，面板刚启动时读到的是“还没登录过”，画出来又要改。
    api.hostNetwork(host).then(async (r) => { await readCert(host); setData(remember("net:" + host, r)); setFresh(true); }).catch((e) => setError(e.message)).finally(() => setLoading(false));
  }, [host]);
  useEffect(() => { load(); }, [load]);
  // 别的页面已经读过这台主机的现状：只差登录状态，读到就能先画上次的。
  useEffect(() => {
    const last = cached<NetworkView>("net:" + host);
    if (last) readCert(host).then(() => setData((d) => d ?? last));
  }, [host]);
  // 批准后回到这一页：放行端口、改站点等执行完就重新查一遍。
  useRequestFinished(load, onHost(host));
  // 等这次重新检测完再打开：表单拿现状当初值（用哪个服务器、443 有没有被占），而且只取一次。
  useEffect(() => {
    if (presetPort && data && fresh) { setDialog("site"); const n = new URLSearchParams(sp); n.delete("port"); setSp(n, { replace: true }); }
  }, [presetPort, data, fresh, sp, setSp]);

  if (error) return <div className="note crit"><TriangleAlert /><span>{ts(error)}</span></div>;
  if (!data) return <div className="card"><div className="empty">{t("加载中…")}</div></div>;
  const st = data.status;
  const fw = st.firewall;
  const f2b = st.fail2ban;
  const keep = new Set(data.keep.map(portText));
  const root = st.root || (st.sudo && !st.noNewPrivs);
  const canRoot = root && fresh;
  const toolName = fw.tool === "ufw" ? "ufw" : fw.tool === "firewalld" ? "firewalld" : "";
  // 请求刚结束、现状还在重新检测时（loading），这几个“安装”按钮先禁用：这时页面上还是装之前的状态。
  const fwReq = activeReq(reqs, host, (i) => i.startsWith(`在 ${host} 上启用防火墙 `));
  const caddyReq = activeReq(reqs, host, (i) => i === `在 ${host} 上安装 Caddy`);
  const nginxReq = activeReq(reqs, host, (i) => i === `在 ${host} 上安装 Nginx`);
  const startReq = activeReq(reqs, host, (i) => i === `在 ${host} 上启动 Caddy` || i === `在 ${host} 上启动 Nginx`);
  const unReq = activeReq(reqs, host, (i) => i === `在 ${host} 上卸载 Caddy` || i === `在 ${host} 上卸载 Nginx`);
  // 浏览器正经这台主机上的某个站点访问面板：卸载它会让面板打不开（服务端也会拒绝）。
  const panelSite = (server: string) => st.sites.find((x) => x.server === server && x.address.toLowerCase() === location.hostname.toLowerCase());
  // 装好了但没在运行的那个（两个都装了时先看 Caddy）。
  const stopped = st.caddy.installed && !st.caddy.active ? "caddy" as const : st.nginx.installed && !st.nginx.active ? "nginx" as const : null;
  const f2bReq = activeReq(reqs, host, (i) => i === `在 ${host} 上安装 Fail2ban`);
  const webOpen = !fw.tool || ["80/tcp", "443/tcp", "80", "443", "http", "https"].some((r) => fw.rules.includes(r));

  return (
    <>
      <div className="row" style={{ justifyContent: "flex-end" }}>
        <span className="muted" style={{ fontSize: 12.5 }}>{st.os}</span>
        <button className="btn ghost icon sm" onClick={load} disabled={loading} title={t("刷新")} aria-label={t("刷新")}><RefreshCw className={loading ? "spin" : ""} /></button>
      </div>
      {!root && (st.noNewPrivs
        ? <div className="note warn"><TriangleAlert /><span>
            {t("这台主机上的命令由 Hostower 进程直接执行，而服务设置了 NoNewPrivileges（禁止提权的安全加固），所以 sudo 用不了，改不了防火墙和 Caddy。")}
            <br />{t("推荐：点右上角的“编辑”，把这台主机的连接方式改成 SSH（地址 127.0.0.1，选一条能免密 sudo 的账号的凭据）。它还是这一台，不用另外添加主机。也可以去掉服务文件里的 NoNewPrivileges=true，但那会削弱加固。")}
          </span></div>
        : <div className="note warn"><TriangleAlert /><span>{t("登录账号不是 root，也没有 sudo：改不了防火墙和 Caddy。给它配置免密 sudo，或者用 root 连接这台主机。")}</span></div>)}

      <div className="card">
        <div className="card-head wrap">
          <h2><Shield size={16} style={{ verticalAlign: -2, marginRight: 6 }} />{t("防火墙")}</h2>
          {fw.tool === "conflict" ? <span className="badge crit">{t("ufw 和 firewalld 同时启用")}</span>
            : toolName ? <span className="badge ok">{toolName} · {t("已启用")}</span>
            : fw.unknown ? <span className="badge warn">{t("读不出状态")}</span>
            : <span className="badge neutral"><ShieldOff />{t("没有启用")}</span>}
          <span className="grow" />
          {toolName && <button className="btn sm" onClick={() => setDialog("allow")} disabled={!canRoot}><Plus />{t("开放端口")}</button>}
          {!fw.tool && !fw.unknown && (fwReq ? <ReqLink req={fwReq} running={t("执行中")} /> : <button className="btn primary sm" onClick={() => setDialog("setup")} disabled={!canRoot || loading || (!fw.recommended && !fw.ufwInstalled && !fw.firewalldInstalled)}>
            <Shield />{fw.ufwInstalled || fw.firewalldInstalled ? t("启用防火墙") : t("安装并启用防火墙")}</button>)}
        </div>
        <div className="card-body">
          {fw.tool === "conflict" && <div className="note crit"><TriangleAlert /><span>{t("两个防火墙同时管规则会互相覆盖。请先在主机上停掉其中一个（比如 systemctl disable --now firewalld），Hostower 不会同时管两个。")}</span></div>}
          {fw.unknown && <div className="note warn"><TriangleAlert /><span>{t("装了 ufw，但登录账号读不出它的状态（ufw 要 root 才能查看）。给登录账号配置免密 sudo 后再刷新。")}</span></div>}
          {!fw.tool && !fw.unknown && (
            <p className="dim" style={{ margin: 0 }}>{fw.recommended
              ? t("这台主机推荐用 {tool}。安装并启用时会先放行 SSH 端口（{ssh}），再启用，不会把你锁在外面。", { tool: fw.recommended, ssh: st.sshPort })
              : fw.ufwInstalled || fw.firewalldInstalled ? t("已经装了防火墙，但没有启用。")
              : t("这台主机的系统不支持一键安装防火墙，请在主机上自己安装 ufw 或 firewalld。")}</p>
          )}
          {toolName && (fw.rules.length === 0 ? <div className="muted">{t("还没有放行任何端口。")}</div> : (
            <div className="row wrap" style={{ gap: 6 }}>
              {fw.rules.map((r) => {
                const m = /^(\d+)\/(tcp|udp)$/.exec(r);
                const locked = keep.has(r);
                return (
                  <span key={r} className="tag mono" style={{ gap: 6 }}>
                    {r}{locked && <Lock size={12} aria-label={t("SSH 或面板在用，不能关")} />}
                    {m && !locked && <button className="link-btn" title={t("关闭这个端口")} aria-label={t("关闭这个端口")} disabled={!fresh} onClick={() => setDialog({ remove: { port: Number(m[1]), proto: m[2] as "tcp" | "udp" } })}><Trash2 size={12} /></button>}
                  </span>
                );
              })}
            </div>
          ))}
          <p className="hint">{t("云服务商的安全组（控制台里的防火墙）在主机之外，Hostower 管不到；要对外开放的端口在那里也要放行。")}</p>
          <div className="ping-row">
            <span className="ping-name">{t("回应 ping")}</span>
            <span className={"badge" + (st.ping.ignored ? " ok" : "")}>{st.ping.ignored ? t("不回应") : t("回应")}</span>
            <span className="hint">{st.ping.ignored && !st.ping.managed ? t("不是 Hostower 设的：要改回去，请在主机上找到设置它的地方（/etc/sysctl.conf 或 /etc/sysctl.d）。")
              : t("设为不回应后，别人 ping 这台主机得不到应答，扫描整段地址找活着的主机时不容易被发现。")}</span>
            <button className="btn sm" onClick={() => setDialog("ping")} disabled={!canRoot || loading || (st.ping.ignored && !st.ping.managed)}>
              {st.ping.ignored ? t("恢复回应") : t("设为不回应")}</button>
          </div>
        </div>
      </div>

      <SSHCertCard host={host} />

      <div className="card">
        <div className="card-head wrap">
          <h2><Globe size={16} style={{ verticalAlign: -2, marginRight: 6 }} />{t("站点")}</h2>
          {st.caddy.installed && <span className={"badge " + (st.caddy.active ? "ok" : "warn")}>Caddy · {st.caddy.active ? t("运行中") : t("没有运行")}</span>}
          {st.nginx.installed && <span className={"badge " + (st.nginx.active ? "ok" : "warn")}>Nginx · {st.nginx.active ? t("运行中") : t("没有运行")}</span>}
          {!st.caddy.installed && !st.nginx.installed && <span className="badge neutral">{t("没有 Caddy 或 Nginx")}</span>}
          <span className="grow" />
          {startReq ? <ReqLink req={startReq} running={t("执行中")} />
            : stopped && <button className="btn sm" onClick={() => setDialog(`start-${stopped}`)} disabled={!canRoot || loading}><Play />{t("启动 {name}", { name: stopped === "caddy" ? "Caddy" : "Nginx" })}</button>}
          {(st.caddy.installed || st.nginx.installed)
            ? <>
                <button className="btn primary sm" onClick={() => setDialog("site")} disabled={!canRoot}><Plus />{t("添加站点")}</button>
                {unReq ? <ReqLink req={unReq} running={t("正在卸载…")} />
                  : (["caddy", "nginx"] as const).filter((x) => st[x].installed).map((x) => (
                    <button key={x} className="btn sm" onClick={() => { setPurge(false); setDialog({ uninstall: x }); }} disabled={!canRoot || loading}
                      title={panelSite(x) ? t("你正经这台主机上的站点 {addr} 访问面板，卸载后面板会打不开", { addr: panelSite(x)!.address }) : undefined}>
                      <Trash2 />{t("卸载 {name}", { name: x === "caddy" ? "Caddy" : "Nginx" })}</button>))}
              </>
            : caddyReq ? <ReqLink req={caddyReq} running={t("正在安装…")} name="Caddy" />
            : nginxReq ? <ReqLink req={nginxReq} running={t("正在安装…")} name="Nginx" />
            : <>
                {st.caddy.installable && <button className="btn primary sm" onClick={() => setDialog("caddy")} disabled={!canRoot || loading}><Plus />{t("安装 Caddy")}</button>}
                {st.nginx.installable && <button className="btn sm" onClick={() => setDialog("nginx")} disabled={!canRoot || loading}><Plus />{t("安装 Nginx")}</button>}
              </>}
        </div>
        <div className="card-body">
          <p className="dim" style={{ marginTop: 0 }}>{t("用域名访问这台主机上的服务：反向代理到本机端口、发布一个静态目录，或者跳转到别的网址。服务本身只监听 127.0.0.1，不用对外开放。")}</p>
          {!st.caddy.installed && !st.nginx.installed && (st.caddy.installable
            ? <p className="hint">{t("Caddy 自动申请和续期 HTTPS 证书，配置最省事；Nginx 用 Let's Encrypt（certbot）申请证书并自动续期，也可以用已有的证书。两个都要用 80 和 443 端口，每台主机只装一个。")}</p>
            : <div className="muted">{t("这台主机的系统不支持一键安装 Caddy 或 Nginx，请在主机上自己安装。")}</div>)}
          {(st.caddy.installed || st.nginx.installed) && !webOpen && <div className="note warn"><TriangleAlert /><span>{t("防火墙没有放行 80 和 443：申请证书和对外提供 HTTPS 都要用到它们。")}</span></div>}
          {st.sites.length === 0 ? ((st.caddy.installed || st.nginx.installed) && <Empty icon={<Globe />} title={t("还没有 Hostower 添加的站点")} />) : (
            <div className="table-wrap">
              <table className="table site-table">
                <thead><tr><th>{t("地址")}</th><th>{t("类型")}</th><th>{t("目标")}</th><th>HTTPS</th><th className="act">{t("操作")}</th></tr></thead>
                <tbody>
                  {st.sites.map((s) => {
                    // 443 被别的程序占着（比如 Nginx 按域名分流）时，域名站点是由它转进来的：从不带端口的地址打开。
                    // 占着 443 的程序自己也有 Hostower 站点时，它是在 443 上提供网站，不是转发，照原地址打开。
                    const m = /^([a-z0-9.-]+):(\d+)$/.exec(s.address);
                    const holder = s.tls !== "http" && m && !/^[\d.]+$/.test(m[1]) && m[2] !== "443"
                      ? st.listen.find((l) => l.port === 443 && l.proc && l.proc !== s.server)?.proc : undefined;
                    const front = holder && !st.sites.some((x) => x.server === holder) ? holder : undefined;
                    const check = data.siteWatch ? data.siteChecks[s.address] : undefined;
                    const href = `${s.tls === "http" ? "http" : "https"}://${front ? m![1] : s.address}`;
                    return (
                    <tr key={s.address}>
                      <td className="mono"><a href={href} target="_blank" rel="noreferrer noopener" style={{ color: "var(--accent)" }}
                        title={front ? t("443 端口由 {proc} 占用，按域名转到这个站点，所以从 {url} 打开", { proc: front, url: href }) : undefined}>{s.address} <ExternalLink size={12} /></a>
                        {st.caddy.installed && st.nginx.installed && <span className="muted" style={{ marginLeft: 6, fontSize: 12 }}>{s.server === "nginx" ? "Nginx" : "Caddy"}</span>}
                        {check && <SiteCheckLine check={check} />}</td>
                      <td>{kindLabel(t, s.kind)}</td>
                      <td className="mono">{s.target}{s.down && <span className="badge warn" style={{ marginLeft: 6 }}
                        title={t("这台主机上没有程序在 {addr} 监听，打开这个站点会显示 502。常见原因：应用停了，或者改过监听地址或端口（比如改成只听隧道地址）。点“修改站点”把转发目标改到应用现在监听的地址。容器关掉了 userland-proxy 时这里可能误报。", { addr: s.target })}>
                        <TriangleAlert />{t("没有程序在监听")}</span>}</td>
                      <td><TLSBadge site={s} />{s.auth && <span className="badge ok" style={{ marginLeft: 6 }} title={t("先经统一登录（Authelia {addr}）", { addr: s.auth })}><ShieldCheck />{t("需要登录")}</span>}</td>
                      <td className="act">
                        {check && <SiteCheckButton host={host} address={s.address} check={check}
                          onChange={(c) => setData((d) => d && remember("net:" + host, { ...d, siteChecks: { ...d.siteChecks, [s.address]: c } }))} />}
                        <button className="btn ghost icon sm" title={t("修改站点")} aria-label={t("修改站点")} disabled={!canRoot} onClick={() => setDialog({ editSite: s })}><Pencil /></button>
                        <button className="btn ghost icon sm" title={t("看日志")} aria-label={t("看日志")} onClick={() => setDialog({ log: s.address })}><FileText /></button>
                        <button className="btn ghost icon sm" title={t("撤下站点")} aria-label={t("撤下站点")} disabled={!fresh} onClick={() => setDialog({ unsite: s.address })}><Trash2 /></button>
                      </td>
                    </tr>
                    );
                  })}
                </tbody>
              </table>
            </div>
          )}
          <p className="hint" style={{ marginBottom: 0 }}>{t("这里只列出 Hostower 添加的站点（/etc/caddy/sites.d、/etc/nginx/conf.d/hostower-*.conf）；主机上原有的站点不受影响。")}</p>
          {st.sites.length > 0 && <SiteCheckHint on={data.siteWatch} />}
          {(st.caddy.installed || st.nginx.installed || st.caddy.installable) && <SiteGuide nginx={st.nginx.installed} />}
        </div>
      </div>

      {(st.certbot.installed || st.nginx.installed) && (
        <div className="card">
          <div className="card-head wrap">
            <h2><KeyRound size={16} style={{ verticalAlign: -2, marginRight: 6 }} />{t("证书")}</h2>
            {st.certbot.installed
              ? (st.certbot.autoRenew ? <span className="badge ok">{t("自动续期已开启")}</span> : <span className="badge warn">{t("没有自动续期")}</span>)
              : <span className="badge neutral">{t("没有 certbot")}</span>}
            <span className="grow" />
            {st.certbot.installed && <>
              <button className="btn sm" onClick={() => setDialog({ cert: "dry-run" })} disabled={!canRoot}>{t("演练续期")}</button>
              <button className="btn sm" onClick={() => setDialog({ cert: "renew" })} disabled={!canRoot}><RefreshCw />{t("续期快到期的")}</button>
            </>}
          </div>
          <div className="card-body">
            {!st.certbot.installed ? <p className="dim" style={{ margin: 0 }}>{t("给 Nginx 站点选“Let's Encrypt 自动申请”时，会顺带装上 certbot。")}</p>
              : st.certs.length === 0 ? <div className="muted">{t("还没有 certbot 管理的证书。")}</div> : (
              <div className="table-wrap">
                <table className="table">
                  <thead><tr><th>{t("证书")}</th><th>{t("域名")}</th><th>{t("到期时间")}</th><th>{t("剩余")}</th><th className="act">{t("操作")}</th></tr></thead>
                  <tbody>
                    {st.certs.map((c) => (
                      <tr key={c.name}>
                        <td className="mono">{c.name}</td>
                        <td className="mono">{c.domains.join(" ")}</td>
                        <td className="mono">{c.expiry}</td>
                        <td>{!c.valid || c.days < 0 ? <span className="badge crit">{t("已过期")}</span>
                          : <span className={"badge " + (c.days < 15 ? "warn" : "ok")}>{t("{n} 天", { n: c.days })}</span>}</td>
                        <td className="act"><button className="btn ghost sm" onClick={() => setDialog({ force: c.name })} disabled={!canRoot}>{t("强制续期")}</button></td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              </div>
            )}
            {st.certbot.installed && !st.certbot.autoRenew && <div className="note warn" style={{ marginTop: 12 }}><TriangleAlert /><span>{t("没找到 certbot 的定时续期（certbot.timer 或 /etc/cron.d/certbot）：证书到期前不会自动续期。")}</span></div>}
            <p className="hint" style={{ marginBottom: 0 }}>{t("certbot 在到期前 30 天内自动续期，续期后重载 Nginx。Caddy 站点的证书由 Caddy 自己申请和续期，不在这里列出。")}</p>
          </div>
        </div>
      )}

      {/* 从“登录记录”点“去安装”过来时地址带着 #fail2ban：数据出来后滚到这张卡片。 */}
      <div className="card" id="fail2ban" ref={(el) => { if (el && window.location.hash === "#fail2ban" && !toF2b.current) { toF2b.current = true; el.scrollIntoView({ block: "start", behavior: "smooth" }); } }}>
        <div className="card-head wrap">
          <h2><ShieldCheck size={16} style={{ verticalAlign: -2, marginRight: 6 }} />{t("Fail2ban（防暴力破解）")}</h2>
          {!f2b.installed ? <span className="badge neutral">{t("没有安装")}</span>
            : f2b.unknown ? <span className="badge warn">{t("读不出状态")}</span>
            : f2b.active ? <span className="badge ok">{t("运行中")}</span> : <span className="badge warn">{t("没有运行")}</span>}
          <span className="grow" />
          {f2b.installed
            ? <>
                <button className="btn ghost icon sm" title={t("看日志")} aria-label={t("看日志")} onClick={() => setDialog({ log: "" })}><FileText /></button>
                <button className="btn sm" onClick={() => setDialog("f2b")} disabled={!canRoot}><Settings2 />{t("设置")}</button>
              </>
            : f2bReq ? <ReqLink req={f2bReq} running={t("正在安装…")} />
            : f2b.installable && <button className="btn primary sm" onClick={() => setDialog("f2b")} disabled={!canRoot || loading}><ShieldCheck />{t("安装并启用")}</button>}
        </div>
        <div className="card-body">
          <p className="dim" style={{ marginTop: 0 }}>{t("按日志里的失败次数自动封禁来源 IP（它改的是防火墙规则）。安装、改设置、解封都是高危操作，批准时要重新验证身份。")}</p>
          {!f2b.installed && !f2b.installable && <div className="muted">{t("这台主机的系统不支持一键安装 Fail2ban，请在主机上自己安装。")}</div>}
          {f2b.unknown && <div className="note warn"><TriangleAlert /><span>{t("Fail2ban 在运行，但登录账号读不出它的状态（要 root）。给登录账号配置免密 sudo 后再刷新。")}</span></div>}
          {f2b.installed && (f2b.config
            ? <p style={{ margin: "0 0 12px" }}>{t("{find}内失败 {n} 次，封禁 {ban}。", { find: span(t, f2b.config.findtime), n: f2b.config.maxretry, ban: span(t, f2b.config.bantime) })}
                {f2b.config.ignore.length > 0 && <span className="muted"> {t("白名单：")}<span className="mono">{f2b.config.ignore.join(" ")}</span></span>}</p>
            : <p className="hint" style={{ marginTop: 0 }}>{t("现在用的是主机上原有的设置。点“设置”后由 Hostower 接管：只写 /etc/fail2ban/jail.d/hostower.local，原有的文件不动。")}</p>)}
          {f2b.jails.length > 0 && (
            <div className="table-wrap">
              <table className="table">
                <thead><tr><th>{t("防护项")}</th><th>{t("当前失败")}</th><th>{t("累计封禁")}</th><th>{t("正在封禁的 IP")}</th></tr></thead>
                <tbody>
                  {f2b.jails.map((j) => (
                    <tr key={j.name}>
                      <td className="mono">{j.name}</td>
                      <td>{j.failed}</td>
                      <td>{j.totalBanned}</td>
                      <td>{j.ips.length === 0 ? <span className="muted">{t("没有")}</span> : (
                        <div className="row wrap" style={{ gap: 6 }}>
                          {j.ips.map((ip) => (
                            <span key={ip} className="tag mono" style={{ gap: 6 }}>{ip}
                              <button className="link-btn" title={t("解封")} aria-label={t("解封 {ip}", { ip })} disabled={!canRoot} onClick={() => setDialog({ unban: { jail: j.name, ip } })}><Ban size={12} /></button>
                            </span>
                          ))}
                        </div>
                      )}</td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          )}
          {st.clientIp && <p className="hint" style={{ marginBottom: 0 }}>{t("Hostower 连这台主机用的地址 {ip} 固定在白名单里，不会被封。", { ip: st.clientIp })}</p>}
        </div>
      </div>

      <TailscaleCard host={host} data={data} canRoot={canRoot} loading={loading} reqs={reqs} activeReq={activeReq} Plan={PlanDialog} ReqLink={ReqLink} />

      <WireGuardCard host={host} data={data} canRoot={canRoot} loading={loading} reqs={reqs} activeReq={activeReq} Plan={PlanDialog} ReqLink={ReqLink} />

      <ListenCard data={data} />

      {dialog === "setup" && <SetupDialog host={host} data={data} onClose={() => setDialog(null)} />}
      {dialog === "ping" && <PingDialog host={host} hide={!st.ping.ignored} onClose={() => setDialog(null)} />}
      {dialog === "allow" && <AllowDialog host={host} tool={toolName} onClose={() => setDialog(null)} />}
      {dialog === "site" && <SiteDialog host={host} data={data} port={presetPort} onClose={() => setDialog(null)} />}
      {dialog && typeof dialog === "object" && "editSite" in dialog && <SiteDialog host={host} data={data} port={0} edit={dialog.editSite} onClose={() => setDialog(null)} />}
      {dialog === "caddy" && <PlanDialog title={t("在 {host} 上安装 Caddy", { host })} onClose={() => setDialog(null)} send={(preview) => api.hostSites(host, { action: "install-caddy", preview })}>
        <p className="dim">{t("从系统软件源安装 Caddy 并开机自启。装好后它默认在 80 端口提供一个欢迎页。")}</p></PlanDialog>}
      {dialog && typeof dialog === "object" && "remove" in dialog && (
        <PlanDialog title={t("关闭端口 {port}", { port: portText(dialog.remove) })} onClose={() => setDialog(null)} send={(preview) => api.hostFirewall(host, { action: "remove", ports: [dialog.remove], preview })}>
          <p className="dim">{t("删掉这条放行规则后，外面就连不上这个端口了。改防火墙是高危操作，批准时要重新验证身份。")}</p></PlanDialog>
      )}
      {(dialog === "start-caddy" || dialog === "start-nginx") && (() => {
        const action = dialog, name = dialog === "start-caddy" ? "Caddy" : "Nginx";
        return <PlanDialog title={t("在 {host} 上启动 {name}", { host, name })} onClose={() => setDialog(null)} send={(preview) => api.hostSites(host, { action, preview })}>
          <p className="dim">{t("{name} 没在运行时，这台主机上的站点都打不开，证书也不会申请。起不来的话，输出里会带上它最近的日志，原因多半是 80 或 443 端口被别的程序占了。", { name })}</p></PlanDialog>;
      })()}
      {dialog === "nginx" && <PlanDialog title={t("在 {host} 上安装 Nginx", { host })} onClose={() => setDialog(null)} send={(preview) => api.hostSites(host, { action: "install-nginx", preview })}>
        <p className="dim">{t("从系统软件源安装 Nginx 并开机自启。RHEL 系还会打开 SELinux 的 httpd_can_network_connect，否则反向代理会被挡住。")}</p>
        {st.listen.some((l) => l.port === 80) && <div className="note warn"><TriangleAlert /><span>{t("80 端口已经有程序在监听：Nginx 可能启动不了。")}</span></div>}</PlanDialog>}
      {dialog && typeof dialog === "object" && "uninstall" in dialog && (() => {
        const server = dialog.uninstall, name = server === "caddy" ? "Caddy" : "Nginx";
        const sites = st.sites.filter((x) => x.server === server);
        const via = panelSite(server);
        return <PlanDialog title={t("在 {host} 上卸载 {name}", { host, name })} onClose={() => setDialog(null)} ready={!via}
          send={(preview) => api.hostSites(host, { action: server === "caddy" ? "uninstall-caddy" : "uninstall-nginx", purge, preview })}>
          <p className="dim">{t("停止 {name} 并卸载它的软件包。", { name })}</p>
          {via && <div className="note crit"><TriangleAlert /><span>{t("你正经站点 {addr} 访问面板：卸载 {name} 后面板会打不开。先改用别的地址访问面板，再来操作。", { addr: via.address, name })}</span></div>}
          {sites.length > 0 && <div className="note warn"><TriangleAlert /><span>{t("这台主机上 Hostower 添加的 {n} 个站点会一起停止服务：{list}", { n: sites.length, list: sites.map((x) => x.address).join("、") })}</span></div>}
          <label className="check"><input type="checkbox" checked={purge} onChange={(e) => setPurge(e.target.checked)} />
            {server === "caddy" ? t("连配置一起删（/etc/caddy 和 Caddy 申请的证书）") : t("连配置一起删（/etc/nginx；certbot 申请的证书留着）")}</label>
          <p className="hint" style={{ margin: 0 }}>{t("不勾时配置留在主机上，以后重新安装还能接着用。")}</p>
        </PlanDialog>;
      })()}
      {dialog === "f2b" && <F2BDialog host={host} data={data} onClose={() => setDialog(null)} />}
      {dialog && typeof dialog === "object" && "unsite" in dialog && (
        <PlanDialog title={t("撤下站点 {addr}", { addr: dialog.unsite })} onClose={() => setDialog(null)} send={(preview) => api.hostSites(host, { action: "remove", address: dialog.unsite, preview })}>
          <p className="dim">{t("站点文件改名为 .removed 留在主机上（想恢复改回名字即可），然后重载服务。申请到的证书留着不动。")}</p></PlanDialog>
      )}
      {dialog && typeof dialog === "object" && "log" in dialog && <LogDialog host={host} site={st.sites.find((x) => x.address === dialog.log)} onClose={() => setDialog(null)} />}
      {dialog && typeof dialog === "object" && "cert" in dialog && (
        <PlanDialog title={dialog.cert === "dry-run" ? t("演练证书续期") : t("续期快到期的证书")} onClose={() => setDialog(null)} send={(preview) => api.hostCerts(host, { action: dialog.cert, preview })}>
          <p className="dim">{dialog.cert === "dry-run" ? t("用 Let's Encrypt 的测试环境走一遍续期流程，不换证书，用来确认自动续期能成功。") : t("只续期 30 天内到期的证书，其余的不动。")}</p></PlanDialog>
      )}
      {dialog && typeof dialog === "object" && "force" in dialog && (
        <PlanDialog title={t("强制续期 {name}", { name: dialog.force })} onClose={() => setDialog(null)} send={(preview) => api.hostCerts(host, { action: "force", name: dialog.force, preview })}>
          <p className="dim">{t("不管还剩几天都重新申请一张。Let's Encrypt 对同一组域名每周最多签发 5 次，别频繁使用。")}</p></PlanDialog>
      )}
      {dialog && typeof dialog === "object" && "unban" in dialog && (
        <PlanDialog title={t("解封 {ip}", { ip: dialog.unban.ip })} onClose={() => setDialog(null)} send={(preview) => api.hostFail2ban(host, { action: "unban", jail: dialog.unban.jail, ip: dialog.unban.ip, preview })}>
          <p className="dim">{t("从 {jail} 里解封这个地址。它再失败够次数还会被封；要一直放行就加进白名单。", { jail: dialog.unban.jail })}</p></PlanDialog>
      )}

    </>
  );
}

function ListenCard({ data }: { data: NetworkView }) {
  const t = useT();
  const st = data.status;
  const keep = new Set(data.keep.map(portText));
  // 容器 → 端口 → 协议（同一个端口的 TCP 和 UDP、IPv4 和 IPv6 合成一个标签）。
  const ctrs = new Map<string, Map<number, Set<string>>>();
  const ctrTCP = new Set<number>();
  for (const d of st.docker) {
    const m = ctrs.get(d.container) ?? new Map<number, Set<string>>();
    m.set(d.port, (m.get(d.port) ?? new Set<string>()).add(d.proto));
    ctrs.set(d.container, m);
    if (d.proto === "tcp") ctrTCP.add(d.port);
  }
  const exposed = new Set(st.docker.map((d) => `${d.port}/${d.proto}`)).size;
  const hostPorts = st.listen.filter((l) => !ctrTCP.has(l.port)).sort((a, b) => a.port - b.port);
  const rows = [...ctrs.entries()].sort((a, b) => a[0].localeCompare(b[0]));
  const protoText = (s: Set<string>) => (s.size === 1 && s.has("tcp") ? "" : "/" + [...s].sort().join("+"));
  return (
    <div className="card">
      <div className="card-head wrap">
        <h2>{t("对外监听的端口")}</h2>
        {st.listen.length > 0 && <span className="badge neutral">{t("{n} 个端口", { n: st.listen.length })}</span>}
        {exposed > 0 && <span className="badge warn"><ShieldOff />{t("{n} 个绕过防火墙", { n: exposed })}</span>}
      </div>
      <div className="card-body">
        {exposed > 0 && <div className="note warn" style={{ marginTop: 0, marginBottom: 12 }}><TriangleAlert /><span>
          {t("{n} 个容器端口直接发布在所有地址上，会绕过 ufw 和 firewalld，防火墙挡不住。只想本机或通过反向代理访问的，改成绑定 127.0.0.1。", { n: exposed })}
        </span></div>}
        {st.listen.length === 0 && rows.length === 0 ? <div className="muted">{t("没有读到（可能没有 ss 命令）。")}</div> : (
          <div className="port-table" role="table" aria-label={t("对外监听的端口")}>
            <div className="port-row head" role="row">
              <span role="columnheader">{t("来源")}</span><span role="columnheader">{t("端口")}</span><span role="columnheader">{t("状态")}</span>
            </div>
            {hostPorts.length > 0 && (
              <div className="port-row" role="row">
                <span className="src" role="cell">{t("主机进程")}</span>
                <span className="ports" role="cell">{hostPorts.map((l) => keep.has(`${l.port}/tcp`)
                  ? <span key={l.port} className="tag mono" title={l.addr}><Lock size={11} style={{ marginRight: 4 }} />{l.port} SSH/{t("面板")}</span>
                  : <span key={l.port} className="tag mono" title={l.addr}>{l.port}</span>)}</span>
                <span className="state" role="cell" />
              </div>
            )}
            {rows.map(([name, ports]) => (
              <div key={name} className="port-row" role="row">
                <span className="src mono" role="cell">{name}</span>
                <span className="ports" role="cell">{[...ports.entries()].sort((a, b) => a[0] - b[0]).map(([p, s]) => <span key={p} className="tag mono">{p}{protoText(s)}</span>)}</span>
                <span className="state" role="cell"><span className="risk"><ShieldOff size={13} />{t("绕过防火墙")}</span></span>
              </div>
            ))}
          </div>
        )}
      </div>
    </div>
  );
}

/**
 * 在应用页上直接给应用配域名：读一下这台主机的网络现状，弹出“添加站点”，端口填好应用的端口。
 * 主机上还没有 Caddy 或 Nginx（或者没有 root 权限）时，说明原因并给出去网络页的入口。
 */
