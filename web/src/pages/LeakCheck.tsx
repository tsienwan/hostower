// 泄露检测：看正在用面板的这台设备，有没有在代理之外露出真实的网络位置。
// 时区和语言是浏览器自己读的；出口地址是面板从连接上看到的；WebRTC 是浏览器向面板临时开的 STUN 端口问出来的公网地址。
// 地址、地区、运营商都是外来的内容，只按纯文本显示。
import { useState } from "react";
import { Check, Info, RefreshCw, ShieldCheck, TriangleAlert } from "lucide-react";
import { api, type LeakResult, type LeakStart } from "../api";
import { fail } from "../store";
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
async function gather(port: number): Promise<{ supported: boolean; srflx: string[]; host: string[] }> {
  if (typeof RTCPeerConnection !== "function") return { supported: false, srflx: [], host: [] };
  const h = location.hostname.includes(":") ? `[${location.hostname}]` : location.hostname;
  const srflx = new Set<string>(), host = new Set<string>();
  let pc: RTCPeerConnection;
  try {
    pc = new RTCPeerConnection({ iceServers: [{ urls: `stun:${h}:${port}` }] });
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

export function LeakCard() {
  const t = useT();
  const [busy, setBusy] = useState(false);
  const [rows, setRows] = useState<Row[] | null>(null);

  const run = async () => {
    setBusy(true);
    try {
      const start: LeakStart = await api.leakStart();
      const rtc = start.stunError ? { supported: true, srflx: [], host: [] } : await gather(start.port);
      await new Promise((r) => setTimeout(r, 300));
      const res: LeakResult = await api.leakResult(lang());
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
      </div>
    </div>
  );
}
