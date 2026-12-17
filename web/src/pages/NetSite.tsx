// 站点：使用指南、添加和修改站点的对话框，以及应用页用的“给这个应用加站点”。
import { useEffect, useState } from "react";
import { Link } from "react-router-dom";
import { BookOpen, ExternalLink, TriangleAlert } from "lucide-react";
import { api, type NetSite, type NetworkView, type SiteForm, type SiteKind, type SiteServer, type SiteTLS } from "../api";
import { useStore } from "../store";
import { Modal } from "../ui";
import { Select } from "../controls";
import { cached, remember } from "../cache";
import { ts, useT } from "../i18n";
import { Check, PlanDialog, hostOnly, inTailnet, numIn, portOpen } from "./NetShared";

/** 站点卡片里的使用指南：选哪个、怎么加站点、证书、怎么卸载。 */
export function SiteGuide({ nginx }: { nginx: boolean }) {
  const t = useT();
  return (
    <details className="app-details net-guide" style={{ marginTop: 12 }}>
      <summary><BookOpen size={14} style={{ verticalAlign: -2, marginRight: 6 }} />{t("使用指南")}</summary>
      <div className="col" style={{ gap: 10, marginTop: 10 }}>
        <h3 className="guide-h">{t("用域名访问这台主机上的服务")}</h3>
        <ol className="guide-steps">
          <li>{t("先到域名服务商那里加一条 A 记录（有 IPv6 再加 AAAA），指向这台主机的公网地址。")}</li>
          <li>{t("装 Caddy 或 Nginx（每台主机只装一个）。拿不定主意就选 Caddy：证书自动申请、自动续期，不用管。")}</li>
          <li>{t("在防火墙和云服务商的安全组里放行 80 和 443 端口：申请证书和对外提供 HTTPS 都要用到。")}</li>
          <li>{t("点“添加站点”，填域名，选“转发到哪里”：本机端口、静态目录，或者跳转。服务本身只监听 127.0.0.1 就行，不用对外开放。")}</li>
          <li>{t("打开域名看一下。证书第一次申请要几秒到一分钟；打不开时点站点后面的“看日志”。")}</li>
        </ol>
        <h3 className="guide-h">{t("常见用法")}</h3>
        <ul className="guide-steps">
          <li>{t("转发到别的主机：两台主机用 WireGuard 或 Tailscale 连起来以后，“转发到哪里”可以选对方的隧道地址，对方的服务不用对公网开放。")}</li>
          <li>{t("和别的程序共用 443：比如代理工具要按 SNI 分流时，让它占 443，把不认识的域名转给 Caddy 或 Nginx 监听的另一个端口（例如 8443）。这需要在主机上手动改配置。")}</li>
          {nginx && <li>{t("Nginx 的证书由 certbot 管：下面的“证书”卡片可以演练续期和手动续期，它每天自动检查两次。")}</li>}
        </ul>
        <div className="hint">{t("卸载：点“卸载”会停止服务、删掉软件包，站点随之停止。默认把配置留在主机上，以后重装还能接着用；勾上“连配置一起删”才会删掉配置目录。")}</div>
      </div>
    </details>
  );
}

/** 添加站点；给了 edit 就是修改这个站点：地址和服务器不变，其余按原来的样子填好。 */
export function SiteDialog({ host, data, port: preset, edit, onClose }: { host: string; data: NetworkView; port: number; edit?: NetSite; onClose: () => void }) {
  const t = useT();
  const st = data.status;
  const servers: SiteServer[] = [...(st.caddy.installed ? ["caddy" as const] : []), ...(st.nginx.installed ? ["nginx" as const] : [])];
  // 修改时把原来的目标拆回表单：反向代理是“地址:端口”，静态目录和跳转整个就是目标。
  const oldUp = edit?.kind === "proxy" ? /^(.*):(\d+)$/.exec(edit.target) : null;
  const oldRemote = oldUp && oldUp[1] !== "127.0.0.1" ? oldUp[1] : "";
  const oldAuth = edit?.auth ? /^(.*):(\d+)$/.exec(edit.auth) : null;
  const [f, setF] = useState<SiteForm>(edit ? {
    server: edit.server, address: edit.address, kind: edit.kind, port: oldUp ? Number(oldUp[2]) : 0, upstream: oldRemote,
    dir: edit.kind === "static" ? edit.target : "", url: edit.kind === "redirect" ? edit.target : "", tls: edit.tls,
    // 原来就是 Let's Encrypt 的站点，协议当初已经同意过。
    email: "", agree: edit.tls === "le", cert: "", key: "", maxBody: edit.maxBody ?? 0, hsts: !!edit.hsts, keepHttp: !!edit.keepHttp, perm: !!edit.perm,
    auth: !!edit.auth, authUpstream: oldAuth && oldAuth[1] !== "127.0.0.1" ? oldAuth[1] : "", authPort: oldAuth ? Number(oldAuth[2]) : 9091, bypass: edit.bypass ?? [],
  } : {
    server: servers[0] ?? "caddy", address: "", kind: "proxy", port: preset || 0, upstream: "", dir: "", url: "", tls: servers[0] === "nginx" ? "le" : "auto",
    email: "", agree: false, cert: "", key: "", maxBody: 100, hsts: false, keepHttp: false, perm: false,
    auth: false, authUpstream: "", authPort: 9091, bypass: [],
  });
  const set = (p: Partial<SiteForm>) => setF((o) => ({ ...o, ...p }));
  // 反向代理也可以转发到另一台主机：用这台当入口（线路好），去访问那台上的服务。清单里别的主机直接列出来选。
  // 那台主机加入了 Tailscale，或者和这台用 WireGuard 连着（这次打开页面后看过它的网络页，内存里有它的状态）时，
  // 把它的内网地址排在前面：那一段是加密的。WireGuard 只列这台主机的网卡上已经有它当对端的那块。
  const myWG = st.wireguard.ifaces.filter((i) => i.up).flatMap((i) => i.peers.map((p) => p.publicKey));
  const others = useStore((s) => s.hosts).filter((h) => h.name !== host).flatMap((h) => {
    const a = hostOnly(h.addr), ns = cached<NetworkView>("net:" + h.name)?.status, tn = ns?.tailscale;
    const ip = tn?.state === "Running" ? tn.ips.find((x) => x.startsWith("100.")) : undefined;
    const wg = ns?.wireguard?.ifaces.find((i) => i.up && myWG.includes(i.publicKey))?.address.replace(/\/\d+$/, "");
    return [...(ip ? [{ name: `${h.name} · Tailscale`, addr: ip }] : []), ...(wg ? [{ name: `${h.name} · WireGuard`, addr: wg }] : []), ...(a ? [{ name: h.name, addr: a }] : [])];
  });
  const [where, setWhere] = useState<"local" | "host" | "custom">(() => !oldRemote ? "local" : others.some((o) => o.addr === oldRemote) ? "host" : "custom");
  const [authWhere, setAuthWhere] = useState<"local" | "host" | "custom">(() => !f.authUpstream ? "local" : others.some((o) => o.addr === f.authUpstream) ? "host" : "custom");
  const [bypassText, setBypassText] = useState(() => f.bypass.join("\n"));
  const remote = f.kind === "proxy" && where !== "local" ? f.upstream.trim() : "";
  const viaTS = inTailnet(remote);
  // 转到这台主机 WireGuard 对端的隧道地址（对端“允许的地址”里正好是它）时，两台之间这一段也是加密的。
  const viaWG = !!remote && st.wireguard.ifaces.some((i) => i.up && i.peers.some((p) => p.allowedIps.some((a) => a.replace(/\/(32|128)$/, "") === remote)));
  // 给一个现成的端口：常见的备用 HTTPS 端口里第一个没人在监听的。
  const sparePort = [8443, 2053, 2083, 2087, 2096, 9443, 10443].find((p) => !st.listen.some((l) => l.port === p)) ?? 8443;
  const taken443 = st.listen.some((l) => l.port === 443 && l.proc && l.proc !== f.server);
  // “对外端口”一栏：一打开就显示默认值；443 被别的程序占着时直接填上一个空闲的。地址里自己写了端口的，以地址里的为准。
  const [pubText, setPubText] = useState(() => String(taken443 && !(st.sniRoute && f.server === "caddy") ? sparePort : 443));
  const typed = f.address.trim().toLowerCase();
  const typedPort = /:(\d+)$/.exec(typed)?.[1] ?? "";
  const pub = Number(typedPort || pubText) || 0;
  const hasPort = !!typedPort || (pub > 0 && pub !== 443 && pub !== 80);
  const ipOnly = /^\d{1,3}(\.\d{1,3}){3}$/.test(typed);
  const ip = ipOnly || /^\d{1,3}(\.\d{1,3}){3}:\d+$/.test(typed);
  const tlsOptions: { value: SiteTLS; label: string; hint?: string }[] = f.server === "caddy"
    ? [...(ip ? [] : [{ value: "auto" as const, label: t("自动申请（Let's Encrypt / ZeroSSL）"), hint: t("推荐") }]),
       { value: "internal", label: t("Caddy 自签证书") }, { value: "custom", label: t("用已有的证书") }, { value: "http", label: t("只用 HTTP") }]
    : [...(ip || hasPort ? [] : [{ value: "le" as const, label: t("Let's Encrypt 自动申请"), hint: t("推荐") }]),
       { value: "custom", label: t("用已有的证书") }, { value: "http", label: t("只用 HTTP") }];
  // 地址或服务器变了，原来的方式不能用时换成第一个能用的。
  const tls = tlsOptions.some((o) => o.value === f.tls) ? f.tls : tlsOptions[0].value;
  // 发给服务端的地址：端口不是这种站点的默认端口（HTTPS 443、只用 HTTP 80）时才写进去；IP 必须带端口。
  const addr = typedPort || !typed || !pub || (!ipOnly && pub === (tls === "http" ? 80 : 443)) ? typed : `${typed}:${pub}`;
  const target = f.kind === "proxy" ? f.port > 0 && (where === "local" || !!f.upstream.trim()) : f.kind === "static" ? !!f.dir.trim() : !!f.url.trim();
  // 需要登录：只用在 HTTPS 的域名上（登录状态只在 HTTPS 下、按域名通用），跳转站点用不着。
  const authAllowed = f.kind !== "redirect" && tls !== "http" && !ip;
  const auth = f.auth && authAllowed;
  const authReady = !auth || (f.authPort > 0 && (authWhere === "local" || !!f.authUpstream.trim()));
  const ready = !!addr && target && authReady && (tls !== "le" || f.agree) && (tls !== "custom" || (!!f.cert.trim() && !!f.key.trim()));
  // 站点要监听的端口：地址里写了就是它，否则 HTTPS 是 443、只用 HTTP 是 80。看得到是别的程序占着它时直接说明白。
  const sitePort = pub || (tls === "http" ? 80 : 443);
  // 443 由 nginx 按域名分流、其中一路转给本机 Caddy：域名站点放在 Caddy 的端口上，并把域名加进分流表，外面照常从 443 访问。
  const sni = st.sniRoute;
  const viaSni = !edit && !!sni && f.server === "caddy" && !!typed && !ip && !typedPort && sitePort === sni.port && tls !== "http";
  const sniKnown = viaSni && sni!.names.includes(typed);
  const holder = viaSni ? undefined : st.listen.find((l) => l.port === sitePort && l.proc && l.proc !== f.server);
  const setPub = (v: string) => { if (typedPort) set({ address: typed.slice(0, -typedPort.length - 1) }); setPubText(v); };
  const suggested = typed && sitePort !== sparePort ? `${typedPort ? typed.slice(0, -typedPort.length - 1) : typed}:${sparePort}` : "";
  const busy443 = !holder && !viaSni && tls !== "http" && !hasPort && st.listen.some((l) => l.port === 443) && !st.sites.some((x) => x.server === f.server && x.tls !== "http") && !(f.server === "caddy" && st.caddy.active);
  // 修改时只能选不换对外端口的 HTTPS 方式（地址里没写端口时，只用 HTTP 是 80、HTTPS 是 443）。
  const samePort = (v: SiteTLS) => !edit || !!typedPort || (v === "http") === (edit.tls === "http");
  // 防火墙还没放行站点要用的端口（申请证书的 HTTPS 站点在 443 上时还要 80）：给一个“同时放行”，和添加站点并成一个请求。
  const fwNeed = edit || viaSni || !sitePort ? [] : ((tls === "auto" || tls === "le") && sitePort === 443 ? [80, 443] : [sitePort]).filter((p) => !portOpen(st.firewall, p));
  const [openFw, setOpenFw] = useState(true);
  // 添加前在面板这边查一下域名解析到哪里：不是这台主机的地址时提醒（主机在 NAT 后面时可能误报，只是提醒）。
  const myAddrs = [...new Set([...(st.publicAddrs ?? []), hostOnly(useStore((s) => s.hosts).find((h) => h.name === host)?.addr ?? "")])].filter(Boolean);
  const [dns, setDns] = useState<{ name: string; addrs?: string[]; error?: string } | null>(null);
  const dnsName = !edit && typed && !ip && !typedPort ? typed : "";
  useEffect(() => {
    if (!dnsName || !/^[a-z0-9-]+(\.[a-z0-9-]+)+$/.test(dnsName)) { setDns(null); return; }
    const timer = setTimeout(() => {
      api.dnsLookup(dnsName).then((r) => setDns({ name: dnsName, addrs: r.addrs }), (e) => setDns({ name: dnsName, error: e instanceof Error ? e.message : String(e) }));
    }, 600);
    return () => clearTimeout(timer);
  }, [dnsName]);
  const dnsNow = dns && dns.name === dnsName ? dns : null;
  const dnsElsewhere = !!dnsNow?.addrs?.length && !!myAddrs.length && !dnsNow.addrs.some((a) => myAddrs.includes(a));
  const send = (preview: boolean) => api.hostSites(host, { action: edit ? "update" : "add", ...f, address: edit ? edit.address : viaSni ? typed : addr, viaSni, tls, openFirewall: fwNeed.length > 0 && openFw, dir: f.dir.trim(), url: f.url.trim(), cert: f.cert.trim(), key: f.key.trim(), email: f.email.trim(),
    auth, authUpstream: authWhere === "local" ? "" : f.authUpstream.trim(), bypass: auth ? bypassText.split("\n").map((x) => x.trim()).filter(Boolean) : [], keepHttp: f.keepHttp && !auth, preview });
  return (
    <PlanDialog title={edit ? t("修改站点 {addr}", { addr: edit.address }) : t("在 {host} 上添加站点", { host })} onClose={onClose} ready={ready} send={send}>
      <div className="form-grid">
        {!edit && servers.length > 1 && <div className="field"><label>{t("用哪个服务器")}</label>
          <Select value={f.server} onChange={(v) => set({ server: v as SiteServer })} options={servers.map((s) => ({ value: s, label: s === "nginx" ? "Nginx" : "Caddy" }))} /></div>}
        <div className="field"><label>{t("站点类型")}</label>
          <Select value={f.kind} onChange={(v) => set({ kind: v as SiteKind })} options={[
            { value: "proxy", label: t("反向代理"), hint: t("转发到本机端口") }, { value: "static", label: t("静态目录") }, { value: "redirect", label: t("跳转"), hint: t("跳到别的网址") }]} /></div>
        <div className="field"><label htmlFor="site-addr">{t("访问地址")}</label>
          <input id="site-addr" className="input mono" value={f.address} disabled={!!edit} onChange={(e) => set({ address: e.target.value })} placeholder="app.example.com" spellCheck={false} />
          <span className="hint">{edit ? t("地址（域名和对外端口）改不了：要换的话另加一个站点，再撤下这个。") : t("域名要先解析到这台主机，才能申请证书。也可以写 IP。")}</span>
        </div>
        {!edit && <div className="field"><label htmlFor="site-pub">{t("对外端口")}</label>
          <input id="site-pub" className="input mono" inputMode="numeric" value={typedPort || pubText} onChange={(e) => setPub(e.target.value.replace(/\D/g, "").slice(0, 5))} placeholder={tls === "http" ? "80" : "443"} />
          <span className="hint">{t("浏览器访问这个站点用的端口，由 {server} 监听。默认 443（只用 HTTP 时是 80）；被别的程序占着就换一个。", { server: f.server === "nginx" ? "Nginx" : "Caddy" })}</span>
        </div>}
        {f.kind === "proxy" && <div className="field"><label>{t("转发到哪里")}</label>
          <Select value={where === "host" ? f.upstream : where} onChange={(v) => {
            if (v === "local") { setWhere("local"); set({ upstream: "" }); } else if (v === "custom") { setWhere("custom"); set({ upstream: "" }); } else { setWhere("host"); set({ upstream: v }); }
          }} options={[{ value: "local", label: t("这台主机"), hint: "127.0.0.1" }, ...others.map((o) => ({ value: o.addr, label: o.name, hint: o.addr })), { value: "custom", label: t("其他地址…") }]} /></div>}
        {f.kind === "proxy" && where === "custom" && <div className="field"><label htmlFor="site-up">{t("目标地址")}</label>
          <input id="site-up" className="input mono" value={f.upstream} onChange={(e) => set({ upstream: e.target.value })} placeholder="192.0.2.20" spellCheck={false} />
          <span className="hint">{t("IPv4 地址或主机名，不带协议和端口。")}</span></div>}
        {f.kind === "proxy" && <div className="field"><label htmlFor="site-port">{where === "local" ? t("转发到本机端口") : t("转发到端口")}</label>
          <input id="site-port" className="input mono" inputMode="numeric" value={f.port || ""} onChange={(e) => set({ port: numIn(e.target.value) })} placeholder="3001" />
          <span className="hint">{where === "local" ? t("转发到 127.0.0.1 的这个端口，比如应用市场里装的应用的端口。支持 WebSocket。") : t("那台主机上服务监听的端口。支持 WebSocket。")}</span></div>}
        {f.kind === "static" && <div className="field"><label htmlFor="site-dir">{t("网站目录")}</label>
          <input id="site-dir" className="input mono" value={f.dir} onChange={(e) => set({ dir: e.target.value })} placeholder="/var/www/site" spellCheck={false} />
          <span className="hint">{t("要在 /var/www、/srv、/opt 或 /home 下面，不能是隐藏目录。目录里的文件会公开给所有人。")}</span></div>}
        {f.kind === "redirect" && <div className="field"><label htmlFor="site-url">{t("跳转到")}</label>
          <input id="site-url" className="input mono" value={f.url} onChange={(e) => set({ url: e.target.value })} placeholder="https://www.example.com" spellCheck={false} /></div>}
        <div className="field"><label>HTTPS</label>
          <Select value={tls} onChange={(v) => {
            set({ tls: v as SiteTLS });
            // 端口还是默认值时跟着换：只用 HTTP 是 80，HTTPS 是 443。
            if (v === "http" && pubText === "443") setPubText("80");
            if (v !== "http" && pubText === "80") setPubText("443");
          }} options={tlsOptions.filter((o) => samePort(o.value))} />
          <span className="hint">{tls === "auto" ? t("Caddy 自动申请证书并在到期前续期。")
            : tls === "le" ? t("先以 HTTP 开站，用 certbot 从 80 端口验证域名、申请证书，再换成 HTTPS。certbot 会在到期前自动续期。")
            : tls === "internal" ? t("浏览器会提示证书不受信任，适合内网或测试。")
            : tls === "custom" ? t("证书由你自己负责续期，换了证书后要重载服务。")
            : t("不加密：密码等内容会明文传输。")}</span>
        </div>
      </div>
      {tls === "le" && <div className="form-grid">
        <div className="field"><label htmlFor="site-mail">{t("联系邮箱（可选）")}</label>
          <input id="site-mail" className="input mono" value={f.email} onChange={(e) => set({ email: e.target.value })} placeholder="ops@example.com" spellCheck={false} />
          <span className="hint">{t("Let's Encrypt 用它发到期和安全通知；不填也能申请。")}</span></div>
        <div className="field"><label>&nbsp;</label>
          <Check checked={f.agree} onChange={(v) => set({ agree: v })}>{t("我同意 Let's Encrypt 的订户协议")}</Check>
          <a className="hint" href="https://letsencrypt.org/repository/" target="_blank" rel="noreferrer noopener">letsencrypt.org/repository <ExternalLink size={11} /></a></div>
      </div>}
      {tls === "custom" && <div className="form-grid">
        <div className="field"><label htmlFor="site-cert">{t("证书文件")}</label>
          <input id="site-cert" className="input mono" value={f.cert} onChange={(e) => set({ cert: e.target.value })} placeholder="/etc/ssl/certs/app.pem" spellCheck={false} /></div>
        <div className="field"><label htmlFor="site-key">{t("私钥文件")}</label>
          <input id="site-key" className="input mono" value={f.key} onChange={(e) => set({ key: e.target.value })} placeholder="/etc/ssl/private/app.key" spellCheck={false} />
          <span className="hint">{t("主机上的路径（/etc/ssl、/etc/letsencrypt、/etc/pki 等下面）。只写进配置，Hostower 不读私钥。")}</span></div>
      </div>}
      <div className="field"><label>{t("选项")}</label>
        <div className="col" style={{ gap: 6 }}>
          {f.kind !== "redirect" && <div className="row" style={{ gap: 8 }}><span className="dim">{t("请求体上限")}</span>
            <input className="input mono" style={{ width: 90 }} inputMode="numeric" aria-label={t("请求体上限")} value={f.maxBody || ""} onChange={(e) => set({ maxBody: numIn(e.target.value) })} placeholder="0" /><span className="dim">MB</span>
            <span className="hint">{t("上传大文件时调大；留空用服务器的默认值。")}</span></div>}
          {tls !== "http" && !auth && <Check checked={f.keepHttp} onChange={(v) => set({ keepHttp: v })}>{t("同时允许 HTTP 访问（不自动跳到 HTTPS）")}</Check>}
          {tls !== "http" && <Check checked={f.hsts} onChange={(v) => set({ hsts: v })}>{t("开启 HSTS（浏览器之后只用 HTTPS 访问，开了不容易撤回）")}</Check>}
          {f.kind === "redirect" && <Check checked={f.perm} onChange={(v) => set({ perm: v })}>{t("永久跳转（301，浏览器会记住）")}</Check>}
        </div>
      </div>
      {f.kind !== "redirect" && <div className="field"><label>{t("需要登录")}</label>
        <div className="col" style={{ gap: 6 }}>
          <Check checked={auth} onChange={(v) => authAllowed && set({ auth: v })}>{t("先经统一登录（Authelia）：没登录的访问会跳到登录页")}</Check>
          {!authAllowed && <span className="hint">{t("要用域名和 HTTPS 才能打开：登录状态只在 HTTPS 下、按域名通用。")}</span>}
          {authAllowed && !auth && <span className="hint">{t("适合自己没有登录、或登录不够安全的应用（比如 3x-ui 的面板）。要先在应用目录装好 Authelia。")}</span>}
        </div></div>}
      {auth && <div className="form-grid">
        <div className="field"><label>{t("Authelia 在哪里")}</label>
          <Select value={authWhere === "host" ? f.authUpstream : authWhere} onChange={(v) => {
            if (v === "local") { setAuthWhere("local"); set({ authUpstream: "" }); } else if (v === "custom") { setAuthWhere("custom"); set({ authUpstream: "" }); } else { setAuthWhere("host"); set({ authUpstream: v }); }
          }} options={[{ value: "local", label: t("这台主机"), hint: "127.0.0.1" }, ...others.map((o) => ({ value: o.addr, label: o.name, hint: o.addr })), { value: "custom", label: t("其他地址…") }]} />
          <span className="hint">{t("每个请求都要先问它一次，放在同一台主机或经 Tailscale 最好。它在别的主机上时，那边的监听地址要是 0.0.0.0。")}</span></div>
        {authWhere === "custom" && <div className="field"><label htmlFor="site-authup">{t("Authelia 的地址")}</label>
          <input id="site-authup" className="input mono" value={f.authUpstream} onChange={(e) => set({ authUpstream: e.target.value })} placeholder="192.0.2.20" spellCheck={false} />
          <span className="hint">{t("IPv4 地址或主机名，不带协议和端口。")}</span></div>}
        <div className="field"><label htmlFor="site-authport">{t("Authelia 的端口")}</label>
          <input id="site-authport" className="input mono" inputMode="numeric" value={f.authPort || ""} onChange={(e) => set({ authPort: numIn(e.target.value) })} placeholder="9091" /></div>
        <div className="field"><label htmlFor="site-bypass">{t("不用登录的路径（一行一个，可不填）")}</label>
          <textarea id="site-bypass" className="textarea lines mono" rows={3} value={bypassText} onChange={(e) => setBypassText(e.target.value)} placeholder={"/sub/\n/dav/"} spellCheck={false} />
          <span className="hint">{t("给客户端或别人用的地址：3x-ui 的订阅链接、OpenList 的 WebDAV 和分享链接等。以 / 结尾的放行它下面的全部；不以 / 结尾的放行它自己和它下面的全部。")}</span></div>
      </div>}
      {auth && <div className="note"><TriangleAlert /><span>{t("这个站点的域名要和 Authelia 登录页的域名在同一个上一级域名下（比如都在 example.com 下），登录状态才能通用。用户信息（Remote-User 等）会转给后面的应用；客户端自己带的同名请求头会被去掉。")}</span></div>}
      {remote && viaTS && st.tailscale.state !== "Running" && <div className="note crit"><TriangleAlert /><span>{t("{addr} 是 Tailscale 的内网地址，而这台主机还没有连上 Tailscale 网络，转发不过去：先在这一页的 Tailscale 卡片里加入网络。", { addr: remote })}</span></div>}
      {remote && viaTS && <div className="note"><TriangleAlert /><span>{t("流量会先到这台主机，再经 Tailscale 转到 {addr}：上传和下载都算这台主机的流量。两台主机之间这一段是加密的，那台主机的端口不用对公网开放；它上面的服务不能只监听 127.0.0.1。", { addr: remote })}</span></div>}
      {remote && viaWG && <div className="note"><TriangleAlert /><span>{t("流量会先到这台主机，再经 WireGuard 转到 {addr}：上传和下载都算这台主机的流量。两台主机之间这一段是加密的，那台主机的端口不用对公网开放；它上面的服务要监听在隧道地址上（或 0.0.0.0），不能只监听 127.0.0.1。", { addr: remote })}</span></div>}
      {remote && !viaTS && !viaWG && <div className="note warn"><TriangleAlert /><span>{t("流量会先到这台主机，再转到 {addr}：上传和下载都算这台主机的流量。两台主机之间这一段是明文 HTTP；那台主机上的服务不能只监听 127.0.0.1，端口要让这台主机连得上，建议在那台主机的防火墙里只对这台主机的 IP 放行。", { addr: remote })}</span></div>}
      {viaSni && <div className="note"><span>{sniKnown
        ? t("{port} 端口由 nginx 按域名分流，{file} 里已经把 {domain} 转给这台主机 Caddy 的 {caddy} 端口：站点会放在 {caddy} 上，分流表不用改。外面照常用 https://{domain} 访问。", { port: sni!.port, file: sni!.file, domain: typed, caddy: sni!.caddy })
        : t("{port} 端口由 nginx 按域名分流，已有 {n} 个域名转给这台主机 Caddy 的 {caddy} 端口。站点会放在 {caddy} 上，并在 {file} 的分流表里加一行 {domain}（只加这一行，改之前留备份，nginx -t 不通过就放回）；撤下站点时一起删掉这一行。外面照常用 https://{domain} 访问。", { port: sni!.port, n: sni!.names.length, file: sni!.file, domain: typed, caddy: sni!.caddy })}</span></div>}
      {holder && <div className="note crit"><TriangleAlert /><span>{t("{port} 端口已经被 {proc} 占用，这样添加会失败。把“对外端口”换成别的（比如 {example}），或者先把那个程序改到别的端口。", { port: sitePort, proc: holder.proc!, example: sparePort })}
        {suggested && !edit && <><br /><button type="button" className="btn sm" style={{ marginTop: 6 }} onClick={() => setPub(String(sparePort))}>{t("改用 {address}", { address: suggested })}</button></>}</span></div>}
      {fwNeed.length > 0 && <div className="note warn"><TriangleAlert /><span>
        {t("这台主机的防火墙（{tool}）还没放行 {ports}：外面连不上这个站点，证书也申请不下来。", { tool: st.firewall.tool, ports: fwNeed.map((p) => p + "/tcp").join("、") })}
        <br /><Check checked={openFw} onChange={setOpenFw}>{t("同时在防火墙上放行 {ports}（和添加站点在同一个请求里，改防火墙要按高危批准）", { ports: fwNeed.map((p) => p + "/tcp").join("、") })}</Check></span></div>}
      {dnsNow?.addrs && dnsNow.addrs.length === 0 && <div className="note warn"><TriangleAlert /><span>{t("{domain} 还没有解析记录：先在域名服务商那里加一条指向这台主机的 A 记录，再添加站点，否则证书申请不下来。", { domain: dnsNow.name })}</span></div>}
      {dnsElsewhere && <div className="note warn"><TriangleAlert /><span>{t("{domain} 现在解析到 {addrs}，不是这台主机的地址（{mine}）：证书可能申请不下来，访问也到不了这里。刚改的解析要等一会儿才生效；主机在 NAT 或 CDN 后面时这条提醒可能不准。", { domain: dnsNow!.name, addrs: dnsNow!.addrs!.join("、"), mine: myAddrs.join("、") })}</span></div>}
      {busy443 && <div className="note warn"><TriangleAlert /><span>{t("443 端口已经有程序在监听（比如 3x-ui 的 Xray）：HTTPS 站点可能起不来。")}</span></div>}
      {edit && tls === "custom" && <div className="note"><span>{t("证书和私钥的路径要重新填一遍：Hostower 不记它们。")}</span></div>}
      <p className="hint">{edit
        ? t("新配置写在原来的站点文件上，先留一份改之前的，再校验配置（caddy validate / nginx -t），通过才重载；校验或重载不过会自动恢复成修改前的配置，原来的站点不受影响。")
        : t("写入一个单独的站点文件，先校验配置（caddy validate / nginx -t），通过才重载；校验不过会自动撤下，不影响已有的站点。")}</p>
    </PlanDialog>
  );
}

export function AppSiteDialog({ host, port, onClose }: { host: string; port: number; onClose: () => void }) {
  const t = useT();
  const [data, setData] = useState<NetworkView | null>(() => cached<NetworkView>("net:" + host) ?? null);
  const [error, setError] = useState("");
  useEffect(() => {
    api.hostNetwork(host).then((r) => setData(remember("net:" + host, r))).catch((e) => setError(e.message));
  }, [host]);
  const st = data?.status;
  const ok = !!st && (st.caddy.installed || st.nginx.installed) && (st.root || (st.sudo && !st.noNewPrivs));
  if (data && ok) return <SiteDialog host={host} data={data} port={port} onClose={onClose} />;
  const netUrl = `/hosts/${encodeURIComponent(host)}?tab=network&port=${port}`;
  return (
    <Modal title={t("用域名访问（反向代理）")} onClose={onClose}
      footer={<><button className="btn" onClick={onClose}>{t("取消")}</button>
        {st && <Link className="btn primary" to={netUrl} onClick={onClose}>{t("去主机的网络页")}</Link>}</>}>
      {error ? <div className="note crit"><TriangleAlert /><span>{ts(error)}</span></div>
        : !st ? <div className="empty">{t("加载中…")}</div>
        : !(st.caddy.installed || st.nginx.installed)
          ? <div className="note warn"><TriangleAlert /><span>{t("这台主机上还没有 Caddy 或 Nginx。先在主机的网络页里装一个，再回来添加站点。")}</span></div>
          : <div className="note warn"><TriangleAlert /><span>{t("添加站点需要 root 权限，这台主机的登录账号没有。")}</span></div>}
    </Modal>
  );
}
