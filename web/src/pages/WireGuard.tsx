// 网络页上的 WireGuard 卡片：在几台主机（或主机和自己的设备）之间搭加密隧道。
// 和这一页别的卡片一样没有自己的执行通道：现状来自只读检测，新建、删除、启停、加删对端、连接两台主机、卸载都变成请求，
// 而且都是 L2（它决定这台主机能被谁连上）。私钥由主机自己生成、只留在主机上，页面上只有公钥。
import { useEffect, useMemo, useState } from "react";
import { Link } from "react-router-dom";
import { ArrowRightLeft, BookOpen, Cable, Gauge, Link2, Pencil, Play, Plus, RefreshCw, ShieldAlert, Square, Trash2, TriangleAlert } from "lucide-react";
import { api, type AppPlanResult, type Host, type LineTarget, type NetworkView, type Req, type WGIface, type WGPeer } from "../api";
import { fail, getState, refreshHosts, toast, upsertRequest, useOutput, useStore } from "../store";
import { askConfirm } from "../dialogs";
import { Select } from "../controls";
import { ago, bytes } from "../ui";
import { cached } from "../cache";
import { t, ts, useT } from "../i18n";
import { CopyCode, browserHost } from "./AppGuide";

type Plan = (p: { title: string; send: (preview: boolean) => Promise<AppPlanResult>; onClose: () => void; children: React.ReactNode; ready?: boolean }) => React.ReactNode;
type ReqLinkC = (p: { req: Req; running: string }) => React.ReactNode;

// 没有别的网卡可以参照时，隧道用的默认网段（私有地址，只在隧道里用）。
const defaultNet = [10, 66, 0];
/** 默认网段里的第 n 个地址，给说明文字当例子。 */
const ex = (n: number) => `${defaultNet.join(".")}.${n}/24`;
const ifaceOK = (s: string) => /^[A-Za-z0-9_=+.-]{1,15}$/.test(s) && s !== "." && s !== "..";
const keyOK = (s: string) => /^[A-Za-z0-9+/]{42}[AEIMQUYcgkosw048]=$/.test(s.trim());

/** 一个 IPv4 地址（带前缀）拆成四段和前缀长度；不是 IPv4 就返回 null。 */
function v4(cidr: string): { o: number[]; bits: number } | null {
  const m = /^(\d+)\.(\d+)\.(\d+)\.(\d+)\/(\d+)$/.exec(cidr.trim());
  if (!m) return null;
  const o = m.slice(1, 5).map(Number);
  return o.every((x) => x <= 255) ? { o, bits: Number(m[5]) } : null;
}

/** 别的主机（这次打开页面后看过它们的网络页）上 Hostower 建的网卡：用来给新网卡挑同一网段里没人用的地址。 */
function knownIfaces(self: string, own: WGIface[]): WGIface[] {
  const hosts = getState().hosts;
  const out = [...own];
  for (const h of hosts) {
    if (h.name === self) continue;
    out.push(...(cached<NetworkView>("net:" + h.name)?.status.wireguard?.ifaces ?? []));
  }
  return out;
}

/** 172.17～172.31 开头的 /16 是 Docker 默认分给网桥的网段：隧道放在这里会和容器网络的路由打架。 */
const dockerNet = (o: number[]) => o[0] === 172 && o[1] >= 17 && o[1] <= 31;

/**
 * 建议一个隧道地址：和 Hostower 建的已知网卡同一个 /24，取第一个没人用的；都没有就用默认网段的 .1。
 * 只跟着 Hostower 自己建的网卡走：手动配置的网卡（别的 VPN 工具建的）地址只用来避开，不当成网段；
 * 落在 Docker 默认网段里的也不跟。给某块网卡加对端时传 follow 让它跟着那块网卡自己的网段。
 */
function suggestAddr(known: WGIface[], follow = (i: WGIface, o: number[]) => i.managed && !dockerNet(o)): string {
  const used = new Set<string>();
  let base: number[] | null = null;
  for (const i of known) {
    const a = v4(i.address);
    if (!a) continue;
    if (follow(i, a.o)) base ??= a.o.slice(0, 3);
    used.add(a.o.join("."));
    for (const p of i.peers) for (const x of p.allowedIps) { const b = v4(x); if (b) used.add(b.o.join(".")); }
  }
  const b = base ?? defaultNet;
  for (let n = 1; n < 255; n++) if (!used.has([...b, n].join("."))) return `${[...b, n].join(".")}/24`;
  return `${b.join(".")}.1/24`;
}

function nextName(ifs: WGIface[]): string {
  for (let n = 0; ; n++) if (!ifs.some((i) => i.name === `wg${n}`)) return `wg${n}`;
}

function nextPort(ifs: WGIface[]): number {
  for (let p = 51820; ; p++) if (!ifs.some((i) => i.port === p)) return p;
}

function Check({ checked, onChange, children }: { checked: boolean; onChange: (v: boolean) => void; children: React.ReactNode }) {
  return <label className="check"><input type="checkbox" checked={checked} onChange={(e) => onChange(e.target.checked)} />{children}</label>;
}

function CreateDialog({ host, st, Plan, onClose }: { host: string; st: NetworkView["status"]; Plan: Plan; onClose: () => void }) {
  const t = useT();
  const wg = st.wireguard;
  const [name, setName] = useState(() => nextName(wg.ifaces));
  const [address, setAddress] = useState(() => suggestAddr(knownIfaces(host, wg.ifaces)));
  const [port, setPort] = useState(() => nextPort(wg.ifaces));
  const fw = st.firewall.tool === "ufw" || st.firewall.tool === "firewalld";
  const [openPort, setOpenPort] = useState(fw);
  return (
    <Plan title={wg.installed ? t("在 {host} 上新建 WireGuard 网卡", { host }) : t("在 {host} 上安装 WireGuard 并新建网卡", { host })} onClose={onClose}
      ready={ifaceOK(name) && address.includes("/") && port > 0}
      send={(preview) => api.hostWireGuard(host, { action: "create", iface: name, address: address.trim(), port, openPort: fw && openPort, preview })}>
      {!wg.installed && <div>{t("这台主机还没有 WireGuard 工具：会先用系统的包管理器安装 wireguard-tools。")}</div>}
      <div className="row wrap" style={{ gap: 12 }}>
        <div className="field" style={{ flex: "1 1 120px" }}><label htmlFor="wg-name">{t("网卡名")}</label>
          <input id="wg-name" className="input mono" value={name} onChange={(e) => setName(e.target.value.trim())} spellCheck={false} /></div>
        <div className="field" style={{ flex: "2 1 200px" }}><label htmlFor="wg-addr">{t("这台主机在隧道里的地址")}</label>
          <input id="wg-addr" className="input mono" value={address} onChange={(e) => setAddress(e.target.value.trim())} spellCheck={false} /></div>
        <div className="field" style={{ flex: "1 1 110px" }}><label htmlFor="wg-port">{t("监听端口（UDP）")}</label>
          <input id="wg-port" className="input mono" inputMode="numeric" value={port || ""} onChange={(e) => setPort(Number(e.target.value.replace(/\D/g, "")) || 0)} /></div>
      </div>
      <span className="hint">{t("隧道地址用私有网段，几台主机用同一个网段里不同的地址（例如这台 .1、下一台 .2）。已经看过的主机的网卡会被避开。")}</span>
      {(() => { const a = v4(address); return a && dockerNet(a.o); })() && <div className="note warn"><TriangleAlert /><span>{t("这个地址在 Docker 默认使用的网段里（172.17～172.31 开头），可能和这台主机上的容器网络冲突，建议换成 10 开头的私有地址。")}</span></div>}
      {fw ? <Check checked={openPort} onChange={setOpenPort}>{t("在防火墙（{tool}）上放行 {port}/udp", { tool: st.firewall.tool, port: port || "—" })}</Check>
        : <div className="hint">{t("这台主机没有启用 ufw 或 firewalld，不用另外放行。")}</div>}
      <div className="note"><TriangleAlert /><span>{t("云服务商的安全组（防火墙）也要放行这个 UDP 端口，否则对方连不进来。只由这台主机去连别人时可以不放行。")}</span></div>
      <div className="note warn"><ShieldAlert /><span>{t("私钥由主机自己生成，存在 /etc/wireguard 里只有 root 能读，不会出现在命令、请求、审计和页面上。这是高危操作，批准时要重新验证身份。")}</span></div>
    </Plan>
  );
}

/** 添加或修改一个对端（手机、电脑、不归这个面板管的机器）。 */
function PeerDialog({ host, iface, edit, Plan, onClose }: { host: string; iface: WGIface; edit?: WGPeer; Plan: Plan; onClose: () => void }) {
  const t = useT();
  const [p, setP] = useState(() => ({
    name: edit?.name ?? "", publicKey: edit?.publicKey ?? "", allowed: (edit?.allowedIps ?? [suggestAddr(knownIfaces(host, [iface]), (i) => i === iface).replace(/\/24$/, "/32")]).join(", "),
    endpoint: edit?.endpoint ?? "", keepalive: edit?.keepalive ?? 25,
  }));
  const set = (x: Partial<typeof p>) => setP((o) => ({ ...o, ...x }));
  const allowed = p.allowed.split(/[\s,]+/).filter(Boolean);
  return (
    <Plan title={edit ? t("修改网卡 {iface} 的对端", { iface: iface.name }) : t("给网卡 {iface} 添加对端", { iface: iface.name })} onClose={onClose}
      ready={keyOK(p.publicKey) && allowed.length > 0}
      send={(preview) => api.hostWireGuard(host, { action: "peer", iface: iface.name, peer: { name: p.name.trim(), publicKey: p.publicKey.trim(), allowedIps: allowed, endpoint: p.endpoint.trim(), keepalive: p.keepalive }, preview })}>
      <div className="field"><label htmlFor="wg-pname">{t("名字（可不填）")}</label>
        <input id="wg-pname" className="input" value={p.name} onChange={(e) => set({ name: e.target.value })} placeholder={t("例如 laptop")} spellCheck={false} /></div>
      <div className="field"><label htmlFor="wg-pkey">{t("对方的公钥")}</label>
        <input id="wg-pkey" className="input mono" value={p.publicKey} onChange={(e) => set({ publicKey: e.target.value.trim() })} disabled={!!edit} spellCheck={false} />
        <span className="hint">{p.publicKey && !keyOK(p.publicKey) ? t("公钥是 44 个字符、以 = 结尾的一串。") : t("在对方的 WireGuard 客户端里新建隧道后能看到它的公钥；不要填私钥。")}</span></div>
      <div className="field"><label htmlFor="wg-pallowed">{t("允许的地址")}</label>
        <input id="wg-pallowed" className="input mono" value={p.allowed} onChange={(e) => set({ allowed: e.target.value })} spellCheck={false} />
        <span className="hint">{t("对方在隧道里的地址（一台设备写 /32）。对方背后还有要访问的网段时一起写上，用逗号隔开，会顺带加上路由。")}</span></div>
      <div className="row wrap" style={{ gap: 12 }}>
        <div className="field" style={{ flex: "2 1 220px" }}><label htmlFor="wg-pep">{t("对方的公网地址（可不填）")}</label>
          <input id="wg-pep" className="input mono" value={p.endpoint} onChange={(e) => set({ endpoint: e.target.value.trim() })} placeholder="203.0.113.5:51820" spellCheck={false} />
          <span className="hint">{t("手机、家里的电脑这类没有固定公网地址的设备不用填，等它来连。")}</span></div>
        <div className="field" style={{ flex: "1 1 120px" }}><label htmlFor="wg-pka">{t("保活间隔（秒）")}</label>
          <input id="wg-pka" className="input mono" inputMode="numeric" value={p.keepalive} onChange={(e) => set({ keepalive: Number(e.target.value.replace(/\D/g, "")) || 0 })} />
          <span className="hint">{t("0 表示不发。在 NAT 后面的一方填 25。")}</span></div>
      </div>
      <div className="note warn"><ShieldAlert /><span>{t("加上以后，拿着这把公钥对应私钥的设备就能经隧道连到这台主机。这是高危操作，批准时要重新验证身份。")}</span></div>
    </Plan>
  );
}

/** 连接两台主机：两边的网卡互相加成对端，一个请求改两台，批准一次。 */
function PairDialog({ host, iface, mine, initial = "", Plan, onClose }: { host: string; iface: WGIface; mine: string[]; initial?: string; Plan: Plan; onClose: () => void }) {
  const t = useT();
  const hosts = useStore((s) => s.hosts);
  const me = hosts.find((h) => h.name === host);
  const others = hosts.filter((h) => h.name !== host);
  const [other, setOther] = useState(initial);
  const [view, setView] = useState<NetworkView | null>(null);
  const [err, setErr] = useState("");
  const [pairIface, setPairIface] = useState("");
  const pub = (h?: Host) => (!h || h.executor === "local" ? "" : browserHost(h).replace(/^\[|\]$/g, ""));
  // 面板所在的主机不知道自己的公网地址（它连自己不走网络）：用检测到的网卡公网地址补上。
  const myAddrs = pub(me) ? [pub(me), ...mine] : mine;
  const [endpoint, setEndpoint] = useState(() => pick(myAddrs, "ipv4") || pick(myAddrs, "ipv6"));
  const [peerEndpoint, setPeerEndpoint] = useState("");
  useEffect(() => {
    setView(null); setErr(""); setPairIface("");
    if (!other) return;
    const h = hosts.find((x) => x.name === other);
    setPeerEndpoint(pub(h));
    api.hostNetwork(other).then((v) => {
      setView(v);
      if (!pub(h)) setPeerEndpoint(pick(v.status.publicAddrs, "ipv4") || pick(v.status.publicAddrs, "ipv6"));
      const m = v.status.wireguard.ifaces.filter((i) => i.managed);
      setPairIface(m.find((i) => i.up)?.name ?? m[0]?.name ?? "");
    }).catch((e) => setErr(e.message));
  }, [other]); // eslint-disable-line react-hooks/exhaustive-deps
  const theirs = view?.status.wireguard.ifaces.filter((i) => i.managed) ?? [];
  const sel = theirs.find((i) => i.name === pairIface);
  const linked = sel && iface.peers.some((p) => p.publicKey === sel.publicKey);
  const otherHost = hosts.find((x) => x.name === other);
  const theirAddrs = pub(otherHost) ? [pub(otherHost), ...(view?.status.publicAddrs ?? [])] : view?.status.publicAddrs ?? [];
  return (
    <Plan title={t("用 WireGuard 连接 {host} 和另一台主机", { host })} onClose={onClose}
      ready={!!other && !!sel && (!!endpoint.trim() || !!peerEndpoint.trim())}
      send={(preview) => api.hostWireGuard(host, { action: "pair", iface: iface.name, pairHost: other, pairIface, endpoint: endpoint.trim(), peerEndpoint: peerEndpoint.trim(), preview })}>
      <div className="field"><label>{t("另一台主机")}</label>
        <Select value={other} onChange={setOther} options={[{ value: "", label: t("选一台主机") }, ...others.map((h) => ({ value: h.name, label: h.name, hint: h.addr }))]} /></div>
      {err && <div className="note crit"><TriangleAlert /><span>{ts(err)}</span></div>}
      {other && !view && !err && <div className="muted">{t("正在读取那台主机的 WireGuard 网卡…")}</div>}
      {view && theirs.length === 0 && (
        <div className="note warn"><TriangleAlert /><span>{t("{host} 上还没有 Hostower 建的 WireGuard 网卡：先到它的网络页新建一块（地址用和 {addr} 同一网段里的另一个），再回来连接。", { host: other, addr: iface.address })}{" "}
          <Link to={`/hosts/${encodeURIComponent(other)}?tab=network`} style={{ color: "var(--accent)" }}>{t("打开 {host} 的网络页", { host: other })}</Link></span></div>
      )}
      {theirs.length > 0 && (
        <div className="field"><label>{t("那台主机的网卡")}</label>
          <Select value={pairIface} onChange={setPairIface} options={theirs.map((i) => ({ value: i.name, label: i.name, hint: i.address + (i.up ? "" : " · " + t("没有运行")) }))} />
          {sel && !sel.up && <span className="hint">{t("这块网卡没有在运行，读不到它的公钥：先在那台主机上启用它。")}</span>}
          {linked && <span className="hint">{t("两台已经连着了：再提交会按下面的地址更新两边的设置。")}</span>}
        </div>
      )}
      {sel && (
        <>
          <div className="row wrap" style={{ gap: 12 }}>
            <div className="field" style={{ flex: "1 1 220px" }}><label htmlFor="wg-ep1">{t("{host} 的公网地址", { host })}</label>
              <input id="wg-ep1" className="input mono" value={endpoint} onChange={(e) => setEndpoint(e.target.value.trim())} placeholder="203.0.113.5" spellCheck={false} />
              <span className="hint">{t("{other} 用它连过来；端口不写就用网卡的 {port}。", { other, port: iface.port })}</span></div>
            <div className="field" style={{ flex: "1 1 220px" }}><label htmlFor="wg-ep2">{t("{host} 的公网地址", { host: other })}</label>
              <input id="wg-ep2" className="input mono" value={peerEndpoint} onChange={(e) => setPeerEndpoint(e.target.value.trim())} placeholder="198.51.100.7" spellCheck={false} />
              <span className="hint">{t("{other} 用它连过去；端口不写就用网卡的 {port}。", { other: host, port: sel.port })}</span></div>
          </div>
          <span className="hint">{t("至少写一边。一边在 NAT 后面（没有公网地址）时只写另一边，由它主动连过去并保持连接。")}</span>
          <LineTest host={host} other={other} lines={lineTargets(myAddrs, theirAddrs, linked ? sel.address : "")}
            onPick={(fam) => { const a = pick(myAddrs, fam), b = pick(theirAddrs, fam); if (a) setEndpoint(a); if (b) setPeerEndpoint(b); }} />
          <div className="note"><Cable /><span>{t("连好以后：{host} 用 {a} 访问 {other}，{other} 用 {b} 访问 {host}。", { host, other, a: sel.address.replace(/\/\d+$/, ""), b: iface.address.replace(/\/\d+$/, "") })}</span></div>
        </>
      )}
      <div className="note warn"><ShieldAlert /><span>{t("一个请求同时改两台主机，批准一次。这是高危操作，批准时要重新验证身份。")}</span></div>
    </Plan>
  );
}

/** 地址列表里第一个 IPv4 或 IPv6 地址。 */
function pick(addrs: (string | undefined)[] | null | undefined, fam: "ipv4" | "ipv6"): string {
  return (addrs ?? []).find((a) => !!a && (fam === "ipv6" ? a.includes(":") : /^\d+\.\d+\.\d+\.\d+$/.test(a))) ?? "";
}

/** 主机地址里的主机部分（去掉端口和方括号）。 */
function hostPart(addr: string): string {
  const m = /^\[(.+)\](?::\d+)?$/.exec(addr) ?? /^([^:]+):\d+$/.exec(addr);
  return m ? m[1] : addr;
}

/** 线路测试的目标：两边都有 IPv4 / IPv6 才测那一种；已经连上时再测隧道。 */
function lineTargets(mine: string[], theirs: string[], tunnel: string): LineTarget[] {
  const out: LineTarget[] = [];
  for (const fam of ["ipv4", "ipv6"] as const) {
    const a = pick(theirs, fam);
    if (a && pick(mine, fam)) out.push({ via: fam, addr: a });
  }
  if (tunnel) out.push({ via: "tunnel", addr: tunnel.replace(/\/\d+$/, "") });
  return out;
}

type LineResult = { via: string; addr: string; loss?: number; avg?: number; mdev?: number };

/** 从线路测试的输出里取每条线路的丢包、平均延迟和抖动（ping 的统计行）。 */
function parseLines(text: string): LineResult[] {
  const out: LineResult[] = [];
  let cur: LineResult | null = null;
  for (const l of text.split("\n")) {
    const head = /^== linetest (\S+) (\S+)/.exec(l);
    if (head) { cur = { via: head[1], addr: head[2] }; out.push(cur); continue; }
    if (!cur) continue;
    const loss = /([\d.]+)% packet loss/.exec(l);
    if (loss) cur.loss = Number(loss[1]);
    const rtt = /= [\d.]+\/([\d.]+)\/[\d.]+\/([\d.]+) ms/.exec(l);
    if (rtt) { cur.avg = Number(rtt[1]); cur.mdev = Number(rtt[2]); }
  }
  return out;
}

/** 线路好坏：先看丢包，再看延迟加两倍抖动。不通的排最后。 */
const score = (r: LineResult) => (r.avg === undefined ? Infinity : (r.loss ?? 100) * 1000 + r.avg + 2 * (r.mdev ?? 0));

/** 线路的名字：IPv4、IPv6 不用翻译；键带“@@线路”是因为“隧道”在别处是另一种用法。 */
const viaName = (t: (k: string) => string, via: string) => (via === "tunnel" ? t("隧道@@线路") : via === "ipv6" ? "IPv6" : "IPv4");

/** 线路测试：从这台主机分别经 IPv4、IPv6（和已经连上的隧道）ping 对方 20 次，比较丢包、延迟和抖动，推荐一种地址。只读，不用批准。 */
function LineTest({ host, other, lines, onPick }: { host: string; other: string; lines: LineTarget[]; onPick: (fam: "ipv4" | "ipv6") => void }) {
  const t = useT();
  const [id, setId] = useState("");
  const [busy, setBusy] = useState(false);
  const req = useStore((s) => s.requests.find((r) => r.id === id));
  const streamed = useOutput(id, host);
  const sig = lines.map((l) => l.via + l.addr).join(" ");
  useEffect(() => setId(""), [other, sig]);
  const results = useMemo(() => parseLines(streamed ?? req?.targets[0]?.output ?? ""), [streamed, req]);
  const done = !!req && (req.state === "done" || req.state === "failed");
  const ranked = done ? results.filter((r) => r.avg !== undefined).sort((a, b) => score(a) - score(b)) : [];
  // 只在直连的线路（IPv4 / IPv6）里挑：隧道本身走的就是其中一条，测它是为了看连好以后实际的延迟，不参与比较。
  const direct = ranked.filter((r) => r.via !== "tunnel");
  const best = direct.length > 1 ? direct[0] : undefined;
  const bestFam = direct[0]?.via as "ipv4" | "ipv6" | undefined;
  const run = async () => {
    setBusy(true);
    try {
      const r = await api.hostWireGuard(host, { action: "linetest", pairHost: other, lines });
      const q = Array.isArray(r.requests) ? r.requests : [];
      q.forEach(upsertRequest);
      if (q[0]) setId(q[0].id);
    } catch (e) { fail(e); } finally { setBusy(false); }
  };
  if (!other) return null;
  if (!lines.some((l) => l.via !== "tunnel")) {
    return <div className="hint">{t("两台主机没有同一种公网地址（都有 IPv4 或都有 IPv6），测不了线路。")}</div>;
  }
  const running = !!id && !done;
  return (
    <div className="col" style={{ gap: 8 }}>
      <div className="row wrap" style={{ gap: 8, alignItems: "center" }}>
        <button className="btn sm" onClick={run} disabled={busy || running}>
          {running ? <RefreshCw className="spin" /> : <Gauge />}{running ? t("正在测…（约 10 秒）") : id ? t("再测一次") : t("测一下走 IPv4 还是 IPv6 更好")}
        </button>
        <span className="hint">{t("从 {host} 经每种地址 ping {other} 20 次，比较丢包、延迟和抖动。只读，不用批准。", { host, other })}</span>
      </div>
      {results.length > 0 && (
        <div className="table-wrap">
          <table className="table">
            <thead><tr><th>{t("线路")}</th><th>{t("地址")}</th><th>{t("平均延迟")}</th><th>{t("抖动")}</th><th>{t("丢包")}</th></tr></thead>
            <tbody>
              {results.map((r) => (
                <tr key={r.via + r.addr}>
                  <td>{viaName(t, r.via)}{best === r && <span className="badge ok" style={{ marginLeft: 6 }}>{t("最好")}</span>}</td>
                  <td className="mono">{r.addr}</td>
                  <td className="mono">{r.avg !== undefined ? `${r.avg.toFixed(1)} ms` : done ? <span className="badge crit">{t("不通")}</span> : "…"}</td>
                  <td className="mono">{r.mdev !== undefined ? `${r.mdev.toFixed(1)} ms` : "—"}</td>
                  <td className="mono">{r.loss !== undefined ? `${r.loss}%` : "—"}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
      {bestFam && (
        <div className="row wrap" style={{ gap: 8, alignItems: "center" }}>
          <span className="dim">{t("建议两边都用 {fam} 地址连。", { fam: viaName(t, bestFam) })}</span>
          <button className="btn sm" onClick={() => onPick(bestFam)}>{t("填入 {fam} 地址", { fam: viaName(t, bestFam) })}</button>
        </div>
      )}
      {done && results.length > 0 && <span className="hint">{t("延迟和丢包反映的是线路好坏，带宽通常跟着走：丢包少、抖动小的那条传输也更稳。隧道比直连多一点点延迟是加解密的开销，正常。")}</span>}
    </div>
  );
}

/**
 * 面板改为经隧道连接一台主机：把它的地址换成隧道地址（端口不变），重新连接并读一次它的网络页验证；
 * 连不上就自动改回原来的地址。主机的 SSH 公钥按主机名记，换地址不用重新确认。
 */
async function switchToTunnel(h: Host, tunnel: string) {
  const old = h.addr;
  const port = /^\[.+\]:(\d+)$/.exec(old)?.[1] ?? /^[^:]+:(\d+)$/.exec(old)?.[1];
  const next = port ? (tunnel.includes(":") ? `[${tunnel}]:${port}` : `${tunnel}:${port}`) : tunnel;
  if (!(await askConfirm(t("把 {host} 的连接地址从 {old} 改成隧道地址 {next}？之后面板经 WireGuard 连它，它的 SSH 端口可以不再对公网开放。改完会马上验证，连不上就自动改回去。", { host: h.name, old, next })))) return;
  const body = { name: h.name, addr: next, executor: h.executor, credential: h.credential ?? "", tags: h.tags, sensitivity: h.sensitivity };
  try {
    await api.updateHost(body);
    await api.hostReconnect(h.name).catch(() => undefined);
    await api.hostNetwork(h.name);
    await refreshHosts();
    toast(t("已改为经隧道连接 {host}", { host: h.name }));
  } catch (e) {
    try { await api.updateHost({ ...body, addr: old }); await api.hostReconnect(h.name).catch(() => undefined); await refreshHosts(); } catch { /* 改回也失败时，下面的提示照样说明 */ }
    toast(t("经隧道连不上 {host}，已改回原来的地址 {old}：{err}", { host: h.name, old, err: e instanceof Error ? e.message : String(e) }), "err");
  }
}

/** 给手机、电脑用的客户端配置模板：私钥由客户端自己生成，这里只填这台主机的公钥和地址。 */
function ClientTemplate({ host, iface }: { host: string; iface: WGIface }) {
  const t = useT();
  const me = useStore((s) => s.hosts).find((h) => h.name === host);
  const pub = me && me.executor !== "local" ? browserHost(me) : t("<这台主机的公网地址>");
  const net = useMemo(() => {
    const a = v4(iface.address);
    if (!a) return iface.address;
    const m = a.bits >= 32 ? [...a.o] : a.o.map((x, i) => (i * 8 >= a.bits ? 0 : i * 8 + 8 <= a.bits ? x : x & (0xff << (8 - (a.bits - i * 8))) & 0xff));
    return `${m.join(".")}/${a.bits}`;
  }, [iface.address]);
  const tpl = `[Interface]\nPrivateKey = ${t("<客户端自己生成的私钥，不要发给任何人>")}\nAddress = ${t("<给它的隧道地址，例如 {ex}>", { ex: suggestAddr([iface], () => true).replace(/\/24$/, "/32") })}\n\n[Peer]\nPublicKey = ${iface.publicKey || t("<网卡运行后才有>")}\nEndpoint = ${pub}:${iface.port}\nAllowedIPs = ${net}\nPersistentKeepalive = 25`;
  return <CopyCode code={tpl} />;
}

function Guide({ wg, host }: { wg: NetworkView["status"]["wireguard"]; host: string }) {
  const t = useT();
  const own = wg.ifaces.filter((i) => i.managed);
  const first = own.find((i) => i.up) ?? own[0];
  return (
    <details className="app-details net-guide" open={own.length === 0 ? undefined : false}>
      <summary><BookOpen size={14} style={{ verticalAlign: -2, marginRight: 6 }} />{t("使用指南")}</summary>
      <div className="col" style={{ gap: 10, marginTop: 10 }}>
        <h3 className="guide-h">{t("把两台主机连起来")}</h3>
        <ol className="guide-steps">
          <li className={own.length ? "done" : ""}>{t("在这台主机上点“新建网卡”：给它一个隧道地址（例如 {ex}）和监听端口（默认 51820/udp）。没装 WireGuard 会顺带装上。", { ex: ex(1) })}</li>
          <li>{t("到另一台主机的网络页也新建一块网卡，地址用同一网段里的另一个（例如 {ex}）。", { ex: ex(2) })}</li>
          <li>{t("回到任意一台，在网卡上点“连接另一台主机”，选那台主机，填两边的公网地址（至少一边要能被直接连到）。一个请求改两台，批准一次。")}</li>
          <li>{t("监听端口要在防火墙和云服务商的安全组里放行 UDP。新建网卡时可以顺带在 ufw / firewalld 上放行。")}</li>
          <li>{t("连上以后对端的“最近握手”会刷新。之后访问对方时用它的隧道地址；只监听隧道地址的服务不会暴露到公网。在这台主机上添加站点时，“转发到哪里”也可以选对方的隧道地址。")}</li>
        </ol>
        <h3 className="guide-h">{t("接入手机或电脑")}</h3>
        <ol className="guide-steps">
          <li>{t("在设备上装 WireGuard 客户端，新建一个空白隧道：客户端会自己生成密钥对，私钥不离开设备。")}</li>
          <li>{t("在这里点网卡上的“添加对端”，填设备的公钥，允许的地址填给它的隧道地址（一台设备写 /32），公网地址不用填。")}</li>
          <li>{t("在设备上按下面的模板填好其余几项（尖括号里的换成实际的值），连接后在这里看到握手就通了。")}</li>
        </ol>
        {first ? <ClientTemplate host={host} iface={first} /> : <div className="hint">{t("新建网卡后这里会给出客户端配置模板。")}</div>}
        <div className="hint">{t("模板里的 AllowedIPs 只走隧道网段；不要改成 0.0.0.0/0 当作上网代理：WireGuard 的流量特征明显，跨境容易被识别和限速。")}</div>
        <h3 className="guide-h">{t("已经手动配好的网卡")}</h3>
        <div className="hint">{t("/etc/wireguard 里自己写的配置也会列出来，可以看状态、启用和停用；配置和对端请在主机上改，Hostower 不改它们，也不读里面的私钥。")}</div>
      </div>
    </details>
  );
}

function PeerRows({ host, iface, onEdit, onRemove, onTest, canRoot }: { host: string; iface: WGIface; onEdit: (p: WGPeer) => void; onRemove: (p: WGPeer) => void; onTest: (other: string) => void; canRoot: boolean }) {
  const t = useT();
  const hosts = useStore((s) => s.hosts);
  const owner = useStore((s) => s.boot?.user?.role === "owner");
  const self = hosts.find((h) => h.name === host);
  if (iface.peers.length === 0) return <div className="muted" style={{ fontSize: 13 }}>{iface.managed ? t("还没有对端：用“连接另一台主机”或“添加对端”加一个。") : t("没有在运行，读不到对端。")}</div>;
  const now = Date.now() / 1000;
  return (
    <div className="table-wrap">
      <table className="table">
        <thead><tr><th>{t("对端")}</th><th>{t("允许的地址")}</th><th>{t("公网地址")}</th><th>{t("最近握手")}</th><th>{t("收 / 发")}</th>{iface.managed && <th />}</tr></thead>
        <tbody>
          {iface.peers.map((p) => {
            const hs = p.handshake ?? 0;
            const fresh = hs > 0 && now - hs < 180;
            // 对端是一台已接入的主机：可以测线路；面板就在这台主机上、对方还经公网连着、隧道通着时，可以改成经隧道连接它。
            const peerHost = p.name ? hosts.find((h) => h.name === p.name && h.name !== host) : undefined;
            const tunnelIP = p.allowedIps.map((a) => a.replace(/\/(32|128)$/, "")).find((a) => !a.includes("/"));
            const switchable = !!peerHost && !!tunnelIP && self?.executor === "local" && peerHost.executor !== "local" && hostPart(peerHost.addr) !== tunnelIP && fresh;
            return (
              <tr key={p.publicKey}>
                <td><div>{p.name || <span className="muted">{t("（没有名字）")}</span>}</div><div className="mono muted" style={{ fontSize: 11.5 }} title={p.publicKey}>{p.publicKey.slice(0, 12)}…</div></td>
                <td className="mono">{p.allowedIps.join(", ")}</td>
                <td className="mono">{p.endpoint || <span className="muted">{t("等对方来连")}</span>}</td>
                <td>{!iface.up ? <span className="muted">—</span> : hs ? <span className={"badge " + (fresh ? "ok" : "warn")}>{ago(hs * 1000)}</span> : <span className="badge neutral">{t("从未")}</span>}</td>
                <td className="mono" style={{ whiteSpace: "nowrap" }}>{iface.up && (p.rx || p.tx) ? `${bytes(p.rx ?? 0)} / ${bytes(p.tx ?? 0)}` : "—"}</td>
                {iface.managed && <td style={{ whiteSpace: "nowrap" }}>
                  {peerHost && <button className="btn ghost icon sm" title={t("测线路：比较经 IPv4、IPv6 和隧道到 {host} 的延迟和丢包", { host: peerHost.name })} aria-label={t("测线路")} onClick={() => onTest(peerHost.name)} disabled={!canRoot}><Gauge /></button>}
                  {switchable && <button className="btn ghost icon sm" title={t("改为经隧道连接 {host}", { host: peerHost.name })} aria-label={t("改为经隧道连接 {host}", { host: peerHost.name })} onClick={() => switchToTunnel(peerHost, tunnelIP)} disabled={!owner}><ArrowRightLeft /></button>}
                  <button className="btn ghost icon sm" title={t("修改")} aria-label={t("修改")} onClick={() => onEdit(p)} disabled={!canRoot}><Pencil /></button>
                  <button className="btn ghost icon sm" title={t("删除")} aria-label={t("删除")} onClick={() => onRemove(p)} disabled={!canRoot}><Trash2 /></button>
                </td>}
              </tr>
            );
          })}
        </tbody>
      </table>
    </div>
  );
}

type Dialog = null | "create" | "uninstall" | { up: WGIface } | { down: WGIface } | { del: WGIface } | { pair: WGIface; other?: string } | { peer: WGIface; edit?: WGPeer } | { unpeer: WGIface; p: WGPeer };

export function WireGuardCard({ host, data, canRoot, loading, reqs, activeReq, Plan, ReqLink }: {
  host: string; data: NetworkView; canRoot: boolean; loading: boolean; reqs: Req[];
  activeReq: (reqs: Req[], host: string, match: (intent: string) => boolean) => Req | null; Plan: Plan; ReqLink: ReqLinkC;
}) {
  const t = useT();
  const st = data.status;
  const wg = st.wireguard;
  const [dialog, setDialog] = useState<Dialog>(null);
  const [purge, setPurge] = useState(false);
  const close = () => setDialog(null);
  // 换到另一台主机的网络页（例如点了对话框里“打开某台主机的网络页”）时，这张卡片会被复用：关掉对话框，免得它带着上一台主机的内容。
  useEffect(() => setDialog(null), [host]);
  const busy = activeReq(reqs, host, (i) => i.includes("WireGuard"));
  const via = wg.ifaces.some((i) => i.via);
  return (
    <div className="card">
      <div className="card-head wrap">
        <h2><Cable size={16} style={{ verticalAlign: -2, marginRight: 6 }} />{t("WireGuard（点对点加密隧道）")}</h2>
        {!wg.installed ? <span className="badge neutral">{t("没有安装")}</span>
          : <span className="badge ok">{t("已安装")}</span>}
        <span className="grow" />
        {busy ? <ReqLink req={busy} running={t("正在执行…")} />
          : <>
            {(wg.installed || wg.installable) && <button className="btn primary sm" onClick={() => setDialog("create")} disabled={!canRoot || loading}><Plus />{wg.installed ? t("新建网卡") : t("安装并新建网卡")}</button>}
            {wg.installed && <button className="btn sm" onClick={() => setDialog("uninstall")} disabled={!canRoot || loading || via} title={via ? t("Hostower 就是经 WireGuard 连到这台主机的，卸载会把它自己断在外面") : undefined}><Trash2 />{t("卸载")}</button>}
          </>}
      </div>
      <div className="card-body col" style={{ gap: 14 }}>
        <p className="dim" style={{ margin: 0 }}>{t("在主机之间（或主机和你的手机、电脑之间）搭加密隧道：每台有一个隧道地址，互相访问不用把服务端口对公网开放。不依赖第三方服务；私钥由主机自己生成、不离开主机。改动都是高危操作，批准时要重新验证身份。")}</p>
        {!wg.installed && !wg.installable && <div className="muted">{t("这台主机的系统不支持一键安装 WireGuard，请在主机上自己安装 wireguard-tools。")}</div>}
        {wg.ifaces.map((i) => (
          <div key={i.name} className="wg-iface col" style={{ gap: 10 }}>
            <div className="row wrap" style={{ gap: "6px 12px" }}>
              <b className="mono">{i.name}</b>
              {i.up ? <span className="badge ok">{t("运行中")}</span> : <span className="badge neutral">{t("已停用")}</span>}
              {i.up && !i.enabled && <span className="badge warn">{t("开机不会自动启用")}</span>}
              {!i.managed && <span className="badge neutral">{t("手动配置")}</span>}
              {i.via && <span className="badge warn">{t("Hostower 经它连接")}</span>}
              <span className="grow" />
              {i.managed && i.up && <>
                <button className="btn sm" onClick={() => setDialog({ pair: i })} disabled={!canRoot || !!busy}><Link2 />{t("连接另一台主机")}</button>
                <button className="btn sm" onClick={() => setDialog({ peer: i })} disabled={!canRoot || !!busy}><Plus />{t("添加对端")}</button>
              </>}
              {(!i.up || !i.enabled) && <button className="btn sm" onClick={() => setDialog({ up: i })} disabled={!canRoot || !!busy}><Play />{t("启用")}</button>}
              {(i.up || i.enabled) && <button className="btn sm" onClick={() => setDialog({ down: i })} disabled={!canRoot || !!busy || i.via} title={i.via ? t("Hostower 就是经这块网卡连到这台主机的，停用会把它自己断在外面") : undefined}><Square />{t("停用")}</button>}
              {i.managed && <button className="btn ghost icon sm" onClick={() => setDialog({ del: i })} disabled={!canRoot || !!busy || i.via} title={t("删除网卡")} aria-label={t("删除网卡")}><Trash2 /></button>}
            </div>
            <div className="row wrap" style={{ gap: "6px 28px", fontSize: 13 }}>
              {i.address && <span><span className="muted">{t("隧道地址")}　</span><span className="mono">{i.address}</span></span>}
              {i.port > 0 && <span><span className="muted">{t("监听端口")}　</span><span className="mono">{i.port}/udp</span></span>}
              {i.publicKey && <span className="row" style={{ gap: 4 }}><span className="muted">{t("公钥")}</span><CopyCode code={i.publicKey} /></span>}
            </div>
            <PeerRows host={host} iface={i} canRoot={canRoot} onEdit={(p) => setDialog({ peer: i, edit: p })} onRemove={(p) => setDialog({ unpeer: i, p })} onTest={(other) => setDialog({ pair: i, other })} />
          </div>
        ))}
        {(wg.installed || wg.installable) && <Guide wg={wg} host={host} />}
      </div>
      {dialog === "create" && <CreateDialog host={host} st={st} Plan={Plan} onClose={close} />}
      {dialog && typeof dialog === "object" && "peer" in dialog && <PeerDialog host={host} iface={dialog.peer} edit={dialog.edit} Plan={Plan} onClose={close} />}
      {dialog && typeof dialog === "object" && "pair" in dialog && <PairDialog host={host} iface={dialog.pair} mine={st.publicAddrs ?? []} initial={dialog.other} Plan={Plan} onClose={close} />}
      {dialog && typeof dialog === "object" && "up" in dialog && (
        <Plan title={t("启用 {host} 上的网卡 {iface}", { host, iface: dialog.up.name })} onClose={close} send={(preview) => api.hostWireGuard(host, { action: "up", iface: dialog.up.name, preview })}>
          <div>{t("用 wg-quick 启用这块网卡，并设成开机自动启用。")}</div>
        </Plan>
      )}
      {dialog && typeof dialog === "object" && "down" in dialog && (
        <Plan title={t("停用 {host} 上的网卡 {iface}", { host, iface: dialog.down.name })} onClose={close} send={(preview) => api.hostWireGuard(host, { action: "down", iface: dialog.down.name, preview })}>
          <div>{t("停用后经这块网卡的连接都会断开，开机也不再自动启用。配置和私钥留着，随时可以重新启用。")}</div>
        </Plan>
      )}
      {dialog && typeof dialog === "object" && "del" in dialog && (
        <Plan title={t("删除 {host} 上的网卡 {iface}", { host, iface: dialog.del.name })} onClose={close} send={(preview) => api.hostWireGuard(host, { action: "delete", iface: dialog.del.name, preview })}>
          <div>{t("停用这块网卡，并删除它的配置和私钥。对端那边的设置不会自动删，要到对方那里把这台主机删掉。私钥删了就找不回来，重新建的网卡会是新的公钥。")}</div>
        </Plan>
      )}
      {dialog && typeof dialog === "object" && "unpeer" in dialog && (
        <Plan title={t("从网卡 {iface} 上删除对端 {peer}", { iface: dialog.unpeer.name, peer: dialog.p.name || dialog.p.publicKey.slice(0, 12) + "…" })} onClose={close}
          send={(preview) => api.hostWireGuard(host, { action: "unpeer", iface: dialog.unpeer.name, peer: { publicKey: dialog.p.publicKey }, preview })}>
          <div>{t("删除后那一端就连不进来了，网卡上别的对端不受影响。对方那边的设置不会自动删。")}</div>
        </Plan>
      )}
      {dialog === "uninstall" && (
        <Plan title={t("在 {host} 上卸载 WireGuard", { host })} onClose={close} send={(preview) => api.hostWireGuard(host, { action: "uninstall", purge, preview })}>
          <div>{t("停用这台主机上所有的 WireGuard 网卡（包括手动配置的），然后卸载 wireguard-tools。")}</div>
          <Check checked={purge} onChange={setPurge}>{t("同时删除 /etc/wireguard 里的所有配置和私钥（删了就找不回来）")}</Check>
          {!purge && <div className="hint">{t("不删的话，重新安装后网卡和私钥都还在。")}</div>}
        </Plan>
      )}
    </div>
  );
}
