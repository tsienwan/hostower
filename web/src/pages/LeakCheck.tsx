// 泄露检测：看正在用面板的这台设备，有没有在代理之外露出真实的网络位置。
// 时区和语言是浏览器自己读的；出口地址是面板从连接上看到的；WebRTC 是浏览器向面板临时开的 STUN 端口问出来的公网地址。
// DNS 是让这台设备去解析一个随机名字，看是哪个解析器来问的面板（要所有者先把一个子域名用 NS 记录指到面板）。
// 地址、地区、运营商都是外来的内容，只按纯文本显示。
import { useEffect, useRef, useState } from "react";
import { Check, Info, RefreshCw, ShieldCheck, TriangleAlert } from "lucide-react";
import { api, type LeakDNSConfig, type LeakDNSHost, type LeakResult, type LeakStart } from "../api";
import { fail, toast, useStore } from "../store";
import { useCached } from "../cache";
import { Select } from "../controls";
import { lang, useT } from "../i18n";
import { place } from "./SpeedReport";

type Level = "ok" | "warn" | "crit" | "info";
type Row = { key: string; title: string; level: Level; text: string; detail?: string };

/** 中国大陆的时区名（香港、台湾、新加坡同样是 UTC+8，不算）。 */
const CN_ZONES = ["Asia/Shanghai", "Asia/Chongqing", "Asia/Chungking", "Asia/Harbin", "Asia/Urumqi", "PRC"];

function offsetText(min: number): string {
  const sign = min >= 0 ? "+" : "-";
  const a = Math.abs(min);
  return `UTC${sign}${Math.floor(a / 60)}${a % 60 ? ":" + String(a % 60).padStart(2, "0") : ""}`;
}

function privateAddr(ip: string): boolean {
  return /^(127\.|10\.|192\.168\.|172\.(1[6-9]|2\d|3[01])\.|169\.254\.|100\.(6[4-9]|[7-9]\d|1[01]\d|12[0-7])\.)/.test(ip) || ip === "::1" || /^f[cd]/i.test(ip) || /^fe80:/i.test(ip);
}

/** 让浏览器向面板的 STUN 端口要一次候选地址：srflx 是 STUN 看到的公网地址，host 是本机网卡地址（新浏览器一般换成 .local 名字）。 */
async function gather(port: number, dnsName = ""): Promise<{ supported: boolean; srflx: string[]; host: string[] }> {
  if (typeof RTCPeerConnection !== "function") return { supported: false, srflx: [], host: [] };
  const h = location.hostname.includes(":") ? `[${location.hostname}]` : location.hostname;
  const srflx = new Set<string>(), host = new Set<string>();
  let pc: RTCPeerConnection;
  try {
    // 第二个 STUN 地址是个随机名字：不指望它能连上，要的是浏览器去解析它的那一次 DNS 查询。
    pc = new RTCPeerConnection({ iceServers: [{ urls: `stun:${h}:${port}` }, ...(dnsName ? [{ urls: `stun:w-${dnsName}:${port}` }] : [])] });
  } catch {
    return { supported: false, srflx: [], host: [] };
  }
  await new Promise<void>((resolve) => {
    const timer = window.setTimeout(resolve, 5000);
    pc.onicecandidate = (e) => {
      if (!e.candidate) { window.clearTimeout(timer); resolve(); return; }
      const m = / (\S+) \d+ typ (\w+)/.exec(e.candidate.candidate);
      if (!m) return;
      if (m[2] === "srflx") srflx.add(m[1]);
      else if (m[2] === "host" && !m[1].endsWith(".local")) host.add(m[1]);
    };
    pc.createDataChannel("leak");
    pc.createOffer().then((o) => pc.setLocalDescription(o)).catch(() => { window.clearTimeout(timer); resolve(); });
  });
  pc.close();
  return { supported: true, srflx: [...srflx], host: [...host] };
}

/** onRead：DNS 检测的设置有了结果（读到或失败）时告诉测速页，它等着画下面几张卡片。 */
export function LeakCard({ onRead }: { onRead: () => void }) {
  const t = useT();
  const [busy, setBusy] = useState(false);
  const [rows, setRows] = useState<Row[] | null>(null);
  const owner = useStore((s) => s.boot?.user?.role === "owner");
  const hosts = useStore((s) => s.hosts);
  // 先用上次的数据把设置和表单都填好：只填设置的话，空着的表单会被当成“清空子域名”。
  const [dns, setDns] = useCached<LeakDNSConfig>("leak.dns");
  const [zone, setZone] = useState(dns?.zone ?? "");
  const [port, setPort] = useState(String(dns?.port || 53));
  const [read, setRead] = useState<"" | "ok" | "failed">(""); // 这一次读得怎么样：读到之前不能保存
  const [host, setHost] = useState("");
  const [hostBusy, setHostBusy] = useState(false);
  const [hostRes, setHostRes] = useState<{ host: string; res: LeakDNSHost } | null>(null);
  const applyDns = (c: LeakDNSConfig) => { setDns(c); setZone(c.zone); setPort(String(c.port || 53)); };
  const dirty = !!dns && (zone.trim() !== dns.zone || (Number(port) || 53) !== (dns.port || 53));
  const editing = useRef(dirty);
  editing.current = dirty;
  // 已经在改了就只更新设置，不冲掉正在填的。
  useEffect(() => { api.leakDNS().then((c) => { if (editing.current) setDns(c); else applyDns(c); setRead("ok"); }).catch((e) => { setRead("failed"); fail(e); }).finally(onRead); }, [onRead]); // eslint-disable-line react-hooks/exhaustive-deps
  const saveDns = async () => {
    try { applyDns(await api.leakDNSSet({ zone: zone.trim(), port: Number(port) || 53 })); toast(t("已保存")); } catch (e) { fail(e); }
  };
  const checkHost = async () => {
    setHostBusy(true);
    try { setHostRes({ host, res: await api.leakDNSHost(host, lang()) }); } catch (e) { fail(e); } finally { setHostBusy(false); }
  };

  const run = async () => {
    setBusy(true);
    try {
      const start: LeakStart = await api.leakStart();
      const dnsName = start.dns?.id ? `${start.dns.id}.${start.dns.zone}` : "";
      // 网页请求这条路也试一次：预解析一个随机名字（浏览器走代理时一般不会做，那样也就不会从本机发出查询）。
      const link = dnsName ? Object.assign(document.createElement("link"), { rel: "dns-prefetch", href: `//p-${dnsName}` }) : null;
      if (link) document.head.appendChild(link);
      const rtc = start.stunError && !dnsName ? { supported: true, srflx: [], host: [] } : await gather(start.port, dnsName);
      await new Promise((r) => setTimeout(r, dnsName ? 1500 : 300));
      link?.remove();
      const res: LeakResult = await api.leakResult(lang(), start.dns?.id ?? "");
      setRows(judge(start, res, rtc));
    } catch (e) {
      fail(e);
    } finally {
      setBusy(false);
    }
  };

  const judge = (start: LeakStart, res: LeakResult, rtc: { supported: boolean; srflx: string[]; host: string[] }): Row[] => {
    const out: Row[] = [];
    const ip = res.ip;
    const g = res.geo?.[ip];
    const where = (x: string) => place(res.geo?.[x]) || "";
    const at = (x: string) => (where(x) ? `${x}（${where(x)}）` : x);

    // 出口地址
    if (privateAddr(ip)) {
      out.push({ key: "ip", title: t("出口地址"), level: "info", text: t("面板看到的是本机或内网地址 {ip}，看不出这台设备从哪里上网。", { ip }) });
    } else if (!res.geo) {
      out.push({ key: "ip", title: t("出口地址"), level: "info", text: t("面板看到的来源地址是 {ip}。", { ip }), detail: t("在测速页打开节点地区查询，就能看出它在哪里。") });
    } else if (g?.cc === "CN") {
      out.push({ key: "ip", title: t("出口地址"), level: "warn", text: t("面板看到的来源地址 {ip} 在中国：访问面板没有走代理，或者代理客户端把面板的域名设成了直连。", { ip: at(ip) }),
        detail: t("网站看到的是不是这个地址取决于代理规则：被代理的网站看到的是代理的出口地址。") });
    } else {
      out.push({ key: "ip", title: t("出口地址"), level: "ok", text: t("面板看到的来源地址是 {ip}。", { ip: at(ip) }) });
    }

    // WebRTC
    const pub = [...new Set([...rtc.srflx, ...res.sources])].filter((x) => !privateAddr(x));
    const leaked = pub.filter((x) => x !== ip);
    const local = rtc.host.filter(privateAddr);
    const localNote = local.length > 0 ? t("网页还能读到这台设备的内网地址 {ips}。", { ips: local.join("、") }) : undefined;
    if (!rtc.supported) {
      out.push({ key: "rtc", title: "WebRTC", level: "ok", text: t("浏览器关掉了 WebRTC，不会从这里泄露地址。") });
    } else if (start.stunError) {
      out.push({ key: "rtc", title: "WebRTC", level: "info", text: t("面板打不开 UDP {port} 端口：{err}", { port: start.port, err: start.stunError }) });
    } else if (leaked.length > 0) {
      out.push({ key: "rtc", title: "WebRTC", level: "crit", text: t("WebRTC 暴露了 {ips}，和面板看到的来源地址不一样：网页里的脚本能拿到它。", { ips: leaked.map(at).join("、") }),
        detail: [t("在代理客户端里打开 TUN 模式让 UDP 也走代理，或者在浏览器里装防 WebRTC 泄露的扩展。"), localNote].filter(Boolean).join(" ") });
    } else if (pub.length > 0) {
      out.push({ key: "rtc", title: "WebRTC", level: localNote ? "warn" : "ok", text: t("WebRTC 拿到的公网地址也是 {ip}，没有绕开代理。", { ip }), detail: localNote });
    } else {
      out.push({ key: "rtc", title: "WebRTC", level: "info", text: t("面板的 STUN 端口没收到这台设备的请求。"),
        detail: t("可能是代理客户端拦下了 WebRTC 的 UDP（这样不会泄露），也可能是从外面连不上面板的 UDP {port} 端口：要在防火墙放行 {port}/udp。", { port: start.port })
          + (start.container ? " " + t("面板跑在容器里时，还要把 {port}/udp 映射出来（在 compose 的 ports 里加上“{port}:{port}/udp”）。", { port: start.port }) : "") });
    }

    // DNS
    const dnsPath = t("这是这台设备自己解析域名时走的路。浏览器经 HTTP 或 SOCKS 代理打开网页时，域名由代理去解析，不经过这里；用 TUN 模式时，这里看到的应该是代理那一边的解析器。");
    const rs = res.resolvers ?? [];
    if (!start.dns) {
      out.push({ key: "dns", title: "DNS", level: "info", text: t("还没有设置 DNS 检测用的子域名，这一项没有检测。"), detail: t("所有者在下面的“DNS 检测设置”里填上子域名后就能用。") });
    } else if (start.dns.error) {
      out.push({ key: "dns", title: "DNS", level: "info", text: t("面板打不开 UDP {port} 端口：{err}", { port: start.dns.port, err: start.dns.error }) });
    } else if (rs.length === 0) {
      out.push({ key: "dns", title: "DNS", level: "info", text: t("面板没收到这台设备的 DNS 查询。"),
        detail: t("可能是 {zone} 的 NS 记录还没生效或没指到面板，或者从外面连不上面板的 UDP 53 端口；浏览器关掉了 WebRTC 时也不会发出查询。", { zone: start.dns.zone }) });
    } else {
      const cn = rs.filter((x) => res.geo?.[x]?.cc === "CN");
      if (g?.cc && g.cc !== "CN" && cn.length > 0) {
        out.push({ key: "dns", title: "DNS", level: "crit", text: t("域名查询是从 {ips} 发出去的，在中国，和出口地区对不上：你访问哪些域名，这个解析器看得到。", { ips: cn.map(at).join("、") }),
          detail: dnsPath + " " + t("在代理客户端里打开 DNS 劫持（或 fake-ip），让域名查询也走代理。") });
      } else {
        out.push({ key: "dns", title: "DNS", level: res.geo ? "ok" : "info", text: t("域名查询是从 {ips} 发出去的。", { ips: rs.map(at).join("、") }), detail: dnsPath });
      }
    }

    // 时区和语言
    const zone = Intl.DateTimeFormat().resolvedOptions().timeZone || "";
    const off = offsetText(-new Date().getTimezoneOffset());
    const langs = (navigator.languages?.length ? navigator.languages : [navigator.language]).slice(0, 4);
    const cnZone = CN_ZONES.includes(zone);
    const cnLang = /^zh-(CN|Hans)/i.test(langs[0] ?? "") || (langs[0] ?? "").toLowerCase() === "zh";
    const values = t("时区 {zone}（{off}），语言 {langs}。", { zone: zone || "—", off, langs: langs.join("、") });
    if (g?.cc && g.cc !== "CN" && (cnZone || cnLang)) {
      out.push({ key: "tz", title: t("时区和语言"), level: "warn", text: values + " " + t("出口在 {where}，但这台设备的时区或首选语言指向中国大陆，网站能据此猜出你在哪里。", { where: where(ip) || g.cc }),
        detail: t("需要的话，给专用的浏览器单独设置时区和语言。") });
    } else if (g?.cc) {
      out.push({ key: "tz", title: t("时区和语言"), level: "ok", text: values + " " + t("和出口地区没有明显的矛盾。") });
    } else {
      out.push({ key: "tz", title: t("时区和语言"), level: "info", text: values });
    }
    return out;
  };

  const icon = (l: Level) => l === "ok" ? <Check /> : l === "info" ? <Info /> : <TriangleAlert />;
  const label = (l: Level) => l === "ok" ? t("正常") : l === "warn" ? t("注意") : l === "crit" ? t("泄露") : t("说明");
  return (
    <div className="card">
      <div className="card-head wrap">
        <h2>{t("这台设备的泄露检测")}</h2>
        <span className="grow" />
        <button className="btn sm" disabled={busy} onClick={run}>{busy ? <RefreshCw className="spin" /> : <ShieldCheck />}{busy ? t("正在检测…") : rows ? t("重新检测") : t("开始检测")}</button>
      </div>
      <div className="card-body">
        <span className="hint">{t("看正在用面板的这台设备，有没有在代理之外露出真实位置：面板看到的出口地址、WebRTC 拿到的公网地址、浏览器的时区和语言。检测时面板会临时开放 UDP {port} 端口一分钟。", { port: 3478 })}</span>
        {rows && (
          <ul className="leak-list">
            {rows.map((r) => (
              <li key={r.key} className={"note " + (r.level === "info" ? "" : r.level)}>
                {icon(r.level)}
                <div>
                  <span className="leak-head"><b>{r.title}</b><span className={"badge " + (r.level === "ok" ? "ok" : r.level === "info" ? "neutral" : r.level)}>{label(r.level)}</span></span>
                  <div>{r.text}</div>
                  {r.detail && <div className="hint">{r.detail}</div>}
                </div>
              </li>
            ))}
          </ul>
        )}
        {dns?.zone && hosts.length > 0 && (
          <div className="leak-host">
            <span className="section-title">{t("主机的 DNS")}</span>
            <span className="hint">{t("让一台主机去解析一个随机名字，看它的域名查询是从哪个解析器发出去的。这是一条只读命令。")}</span>
            <div className="row" style={{ gap: 8, flexWrap: "wrap" }}>
              <div style={{ minWidth: 200 }}><Select value={host} onChange={setHost} placeholder={t("选一台主机")} options={hosts.map((h) => ({ value: h.name, label: h.name }))} /></div>
              <button className="btn sm" disabled={!host || hostBusy} onClick={checkHost}>{hostBusy ? <RefreshCw className="spin" /> : <ShieldCheck />}{hostBusy ? t("正在检测…") : t("检测")}</button>
            </div>
            {hostRes && (
              <div className="note">
                <Info />
                <div>
                  {hostRes.res.error ? t("面板打不开 UDP {port} 端口：{err}", { port: hostRes.res.port, err: hostRes.res.error })
                    : (hostRes.res.resolvers ?? []).length === 0 ? t("面板没收到 {host} 的 DNS 查询：可能是 NS 记录没生效、连不上面板的 UDP 53 端口，或者这台主机上既没有 getent 也没有 curl。", { host: hostRes.host })
                    : t("{host} 的域名查询是从 {ips} 发出去的。", { host: hostRes.host, ips: (hostRes.res.resolvers ?? []).map((x) => { const w = place(hostRes.res.geo?.[x]); return w ? `${x}（${w}）` : x; }).join("、") })}
                </div>
              </div>
            )}
          </div>
        )}
        {/* 没读到时这一行也在，只是展不开，也不说“未设置”。 */}
        {owner && (
          <details className="leak-dns">
            <summary aria-disabled={!dns} onClick={(e) => { if (!dns) e.preventDefault(); }}>{t("DNS 检测设置")}{!dns ? read === "failed" && <span className="muted"> {t("读取失败")}</span> : dns.zone ? <span className="muted mono"> {dns.zone}</span> : <span className="muted"> {t("未设置")}</span>}</summary>
            {dns && <div className="col" style={{ gap: 12, marginTop: 10 }}>
              <span className="hint">{t("要检测 DNS，先在你的域名那里加一条 NS 记录，把一个专用的子域名（比如 dnscheck.example.com）指到面板的域名，再把这个子域名填在这里。检测时面板会临时开放下面这个 UDP 端口一分钟，只回答这个子域名下的查询，而且一律回“没有记录”。留空表示不用。")}</span>
              <div className="form-grid">
                <div className="field"><label htmlFor="ld-zone">{t("子域名")}</label>
                  <input id="ld-zone" className="input mono" value={zone} onChange={(e) => setZone(e.target.value)} placeholder="dnscheck.example.com" spellCheck={false} /></div>
                <div className="field"><label htmlFor="ld-port">{t("监听端口")}</label>
                  <input id="ld-port" className="input mono" inputMode="numeric" value={port} onChange={(e) => setPort(e.target.value)} />
                  <span className="hint">{t("解析器只会来问 53 端口。面板自己监听别的端口时，要在防火墙或容器的端口映射里把 53/udp 转过来。")}</span></div>
              </div>
              <div><button className="btn primary sm" disabled={!dirty || read !== "ok"} onClick={saveDns}>{t("保存")}</button></div>
            </div>}
          </details>
        )}
      </div>
    </div>
  );
}
