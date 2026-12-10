// 防火墙的两个对话框：安装并启用、放行端口。
import { useState } from "react";
import { Lock, TriangleAlert } from "lucide-react";
import { api, type NetPort, type NetworkView } from "../api";
import { Select } from "../controls";
import { useT } from "../i18n";
import { PlanDialog, PortInput, portText } from "./NetShared";

/** 安装并启用防火墙：列出正在对外监听的端口让你勾选一起放行；SSH（和面板）固定放行。 */
export function SetupDialog({ host, data, onClose }: { host: string; data: NetworkView; onClose: () => void }) {
  const t = useT();
  const fw = data.status.firewall;
  const keep = new Set(data.keep.map(portText));
  const options = [...(fw.ufwInstalled ? ["ufw"] : []), ...(fw.firewalldInstalled ? ["firewalld"] : [])];
  if (fw.recommended && !options.includes(fw.recommended)) options.unshift(fw.recommended);
  const [tool, setTool] = useState(options.includes(fw.recommended) ? fw.recommended : options[0] ?? "");
  const listen = data.status.listen.map((l) => ({ port: l.port, proto: "tcp" as const })).filter((p) => !keep.has(portText(p)));
  const [picked, setPicked] = useState<string[]>(listen.map(portText));
  const [extra, setExtra] = useState<NetPort>({ port: 0, proto: "tcp" });
  const ports = [...listen.filter((p) => picked.includes(portText(p))), ...(extra.port ? [extra] : [])];
  return (
    <PlanDialog title={t("在 {host} 上启用防火墙", { host })} onClose={onClose} send={(preview) => api.hostFirewall(host, { action: "setup", tool, ports, preview })} ready={!!tool}>
      <div className="field"><label>{t("用哪个防火墙")}</label>
        <Select value={tool} onChange={setTool} options={options.map((o) => ({ value: o, label: o, hint: o === fw.recommended ? t("推荐") : undefined }))} />
        <span className="hint">{!fw.ufwInstalled && tool === "ufw" ? t("会先用 apt 安装 ufw。") : !fw.firewalldInstalled && tool === "firewalld" ? t("会先用 dnf 安装 firewalld。") : t("已经装好，直接启用。")}</span>
      </div>
      <div className="field"><label>{t("一起放行的端口")}</label>
        <div className="row wrap" style={{ gap: 6 }}>
          {data.keep.map((p) => <span key={portText(p)} className="tag on mono"><Lock size={12} />{portText(p)}</span>)}
          {listen.map((p) => (
            <label key={portText(p)} className={"tag mono" + (picked.includes(portText(p)) ? " on" : "")} style={{ cursor: "pointer" }}>
              <input type="checkbox" style={{ marginRight: 4 }} checked={picked.includes(portText(p))} onChange={(e) => setPicked(e.target.checked ? [...picked, portText(p)] : picked.filter((x) => x !== portText(p)))} />{portText(p)}
            </label>
          ))}
        </div>
        <span className="hint">{t("带锁的是 SSH（和面板）的端口，固定放行。其余是现在正在对外监听的端口：不勾的启用后会被挡住。")}</span>
      </div>
      <div className="field"><label>{t("再加一个端口（可选）")}</label><PortInput value={extra} onChange={setExtra} /></div>
      <div className="note"><TriangleAlert /><span>{t("顺序是：安装 → 放行上面这些端口 → 最后才启用。任何一步失败都不会启用。改防火墙是高危操作，批准时要重新验证身份。")}</span></div>
    </PlanDialog>
  );
}

export function AllowDialog({ host, tool, onClose }: { host: string; tool: string; onClose: () => void }) {
  const t = useT();
  const [p, setP] = useState<NetPort>({ port: 0, proto: "tcp" });
  return (
    <PlanDialog title={t("在 {host} 上开放端口", { host })} onClose={onClose} ready={p.port > 0} send={(preview) => api.hostFirewall(host, { action: "allow", ports: [p], preview })}>
      <div className="field"><label>{t("端口")}</label><PortInput value={p} onChange={setP} />
        <span className="hint">{t("用 {tool} 放行。Docker 直接发布到所有地址的端口本来就不受它控制。", { tool })}</span></div>
    </PlanDialog>
  );
}

/** 让主机不再回应 ping，或者恢复回应。只改内核参数，不动防火墙规则。 */
export function PingDialog({ host, hide, onClose }: { host: string; hide: boolean; onClose: () => void }) {
  const t = useT();
  return (
    <PlanDialog title={hide ? t("让 {host} 不再回应 ping", { host }) : t("让 {host} 恢复回应 ping", { host })} onClose={onClose} send={(preview) => api.hostPing(host, { hide, preview })}>
      {hide ? <>
        <p className="dim" style={{ marginTop: 0 }}>{t("内核不再回应 ping（IPv4 和 IPv6 都是），重启后仍然生效。从这台主机往外 ping 不受影响。")}</p>
        <div className="note warn"><TriangleAlert /><span>{t("靠 ping 判断在线的监控会把它当成离线，别的主机对它做的线路测试也量不到延迟。它只是不回应 ping：开放的端口照样扫得到，用 TCP 或 UDP 探测的 traceroute 仍可能看到这台主机。")}</span></div>
      </> : <p className="dim" style={{ marginTop: 0 }}>{t("恢复回应 ping，并删掉 Hostower 写的内核参数文件。")}</p>}
    </PlanDialog>
  );
}
