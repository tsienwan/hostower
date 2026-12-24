// 助手的档位：同一台主机上，不同的 AI 助手（MCP 令牌）可以有不同的档位。
// 表里每行一个助手，“默认”一列是这个助手的默认，其余每列一台主机；格子里是实际生效的档位，继承来的显示成“跟随”。
// 点格子、行首或列头的勾选框选中若干格，一次“设为…”批量改，只验证一次。只有所有者能改（内核再核对一遍）。
import { useMemo, useState } from "react";
import { TriangleAlert, Users } from "lucide-react";
import { api, type AgentTierChange, type HostTier, type Tier } from "../api";
import { askConfirm } from "../dialogs";
import { fail, toast } from "../store";
import { VerifyCancelled, withVerify } from "../verify";
import { useT } from "../i18n";
import { tierNames, type TierState } from "./Tiers";

const DEF = ""; // “默认”一列

const key = (agent: string, host: string) => agent + "\n" + host;

export function AgentTierSettings({ owner, tiers }: { owner: boolean; tiers: TierState }) {
  const t = useT();
  const { info, setInfo, fresh } = tiers;
  const [sel, setSel] = useState<Set<string>>(new Set());
  const [busy, setBusy] = useState(false);
  const hosts = useMemo(() => info?.hosts.map((h) => h.name) ?? [], [info]);
  const cols = useMemo(() => [DEF, ...hosts], [hosts]);
  if (!info) return null;
  const agents = info.agents ?? [];

  const toggle = (keys: string[]) => {
    if (!owner || !fresh) return; // 上次记下的只用来看：照着它选中的助手可能已经没了
    const next = new Set(sel);
    const all = keys.every((k) => next.has(k));
    keys.forEach((k) => (all ? next.delete(k) : next.add(k)));
    setSel(next);
  };
  const rowKeys = (agent: string) => cols.map((c) => key(agent, c));
  const colKeys = (c: string) => agents.map((a) => key(a.name, c));

  const apply = async (tier: Tier | "") => {
    const changes: AgentTierChange[] = [...sel].map((k) => { const [agent, host] = k.split("\n"); return { agent, host: host || undefined, tier }; });
    if (tier === "full" && !(await askConfirm(t("把选中的 {n} 项设成“完全放开”？这些助手提交的 L1、L2 会不经人看就执行；被网页、日志里的恶意文字带偏时，它能做的事等于那台主机登录账号能做的一切（L3 除外）。只给试验机、能随时重建的机器这样设。", { n: changes.length })))) return;
    setBusy(true);
    try {
      setInfo(await withVerify(() => api.setAgentTiers(changes)));
      setSel(new Set());
      toast(t("已更新 {n} 项", { n: changes.length }));
    } catch (e) { if (!(e instanceof VerifyCancelled)) fail(e); } finally { setBusy(false); }
  };

  const cell = (agent: string, c: string) => {
    const row = agents.find((a) => a.name === agent)!;
    const k = key(agent, c);
    const on = sel.has(k);
    let tier: Tier, own: boolean, title: string;
    if (c === DEF) {
      own = !!row.default;
      tier = row.default?.tier ?? info.default.tier;
      title = own ? t("这个助手的默认：{tier}", { tier: t(tierNames[tier]) }) : t("没设：跟随每台主机的档位");
    } else {
      const h: HostTier = row.hosts[c];
      tier = h.tier;
      own = h.source === "agent-host";
      title = own ? t("单独设在这台主机上") : h.source === "agent" ? t("跟随这个助手的默认") : h.source === "local" ? t("面板所在的主机：没单独设过时固定按审批") : t("跟随主机的档位");
    }
    const label = c === DEF && !own ? t("跟随主机") : t(tierNames[tier]);
    return (
      <td key={c} className={"agent-tier-cell" + (on ? " sel" : "") + (own ? " own" : "")} title={title}
        onClick={() => toggle([k])} aria-selected={on} role={owner ? "gridcell" : undefined}>
        <span className={"badge " + (!own ? "neutral" : tier === "full" ? "crit" : tier === "auto" ? "accent" : "neutral")}>
          {own && tier === "full" && <TriangleAlert size={12} />}{label}{!own && c !== DEF && <span className="muted">·{t("跟随")}</span>}
        </span>
      </td>
    );
  };

  return (
    <div className="card">
      <div className="card-head"><Users size={16} /><h2>{t("助手的档位")}</h2></div>
      <div className="card-body col" style={{ gap: 12 }}>
        <span className="dim">{t("同一台主机上，不同的 AI 助手可以有不同的档位，比如 Claude Code 要审批、巡检助手自动。每个助手按“它在这台主机上的设定 → 它的默认 → 主机的档位”取第一个设过的；面板所在的主机不受助手默认的影响。点格子（或行首、列头的勾选框）选中几项，再点下面的“设为…”一起改。")}</span>
        {agents.length === 0 ? (
          <span className="hint">{t("还没有 AI 助手。在“应用 → 已安装”里把助手连接到 Hostower，或者在“MCP 接入”里签发令牌，它就会出现在这里。")}</span>
        ) : (
          <div className="table-wrap">
            <table className="table agent-tier-table">
              <thead>
                <tr>
                  <th>{t("助手")}</th>
                  {cols.map((c) => (
                    <th key={c}>
                      <label className="row" style={{ gap: 6 }}>
                        {owner && <input type="checkbox" checked={colKeys(c).every((k) => sel.has(k))} onChange={() => toggle(colKeys(c))} aria-label={t("选中这一列")} />}
                        <span className={c === DEF ? "" : "mono"}>{c === DEF ? t("默认@@助手") : c}</span>
                      </label>
                    </th>
                  ))}
                </tr>
              </thead>
              <tbody>
                {agents.map((a) => (
                  <tr key={a.name}>
                    <td>
                      <label className="row" style={{ gap: 6 }}>
                        {owner && <input type="checkbox" checked={rowKeys(a.name).every((k) => sel.has(k))} onChange={() => toggle(rowKeys(a.name))} aria-label={t("选中这一行")} />}
                        {a.bot ? <span className="cell-2"><b>{a.bot}</b><small className="mono">{a.name}</small></span> : <span className="mono">{a.name}</span>}
                      </label>
                    </td>
                    {cols.map((c) => cell(a.name, c))}
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )}
        {owner && sel.size > 0 && (
          <div className="agent-tier-bar row" style={{ gap: 8, flexWrap: "wrap" }}>
            <span>{t("已选 {n} 项，设为", { n: sel.size })}</span>
            {(Object.keys(tierNames) as Tier[]).map((k) => (
              <button key={k} className={"btn sm" + (k === "full" ? " danger" : "")} disabled={busy || !fresh} onClick={() => apply(k)}>{t(tierNames[k])}</button>
            ))}
            <button className="btn sm" disabled={busy || !fresh} onClick={() => apply("")}>{t("跟随")}</button>
            <button className="btn sm ghost" disabled={busy} onClick={() => setSel(new Set())}>{t("取消选择")}</button>
          </div>
        )}
        {!owner && agents.length > 0 && <span className="hint">{t("只有所有者能改档位。")}</span>}
      </div>
    </div>
  );
}
