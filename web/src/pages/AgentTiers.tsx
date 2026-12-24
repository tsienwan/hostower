// 助手的档位：同一台主机上，不同的 AI 助手（MCP 令牌、会话令牌）可以有不同的档位。
// 每个助手一行，后面一排小按钮：第一个是它的默认，其余每台主机一个，写着现在实际生效的档位；单独设过的颜色深、描边，跟随来的是灰的。
// 主机多的时候只列单独设过的，别的收在“其他 N 台”里，要给哪台单独设就从那里挑出来。
// 点一个就地选，选了就存。只有所有者能改（内核再核对一遍）；验证过一次，几分钟里接着改别的不用再验证。
import { useMemo, useState } from "react";
import { Check, ChevronDown, MessagesSquare, Plug, TriangleAlert, Users } from "lucide-react";
import { api, type AgentTierRow, type Tier } from "../api";
import { askConfirm } from "../dialogs";
import { Drop } from "../drop";
import { fail, toast, useStore } from "../store";
import { VerifyCancelled, withVerify } from "../verify";
import { useT } from "../i18n";
import { AgentFace, agents as kinds } from "./agentmeta";
import { BotFace } from "./BotFace";
import { tierHint, tierNames, type TierState } from "./Tiers";

const MANY = 4; // 超过这么多台主机就不全列出来
const tiersInOrder = Object.keys(tierNames) as Tier[];

/** 一键接入的令牌叫“主机.实例”，认得出是哪种助手就用它的标志。 */
function Face({ a }: { a: AgentTierRow }) {
  if (a.bot) return <BotFace face={a.face} size={34} />;
  const inst = a.name.slice(a.name.lastIndexOf(".") + 1), kind = a.chat ? undefined : kinds.find((k) => k.docker === inst || k.app === inst);
  if (kind) return <AgentFace id={kind.id} px={30} />;
  return <span className="tier-key">{a.chat ? <MessagesSquare /> : <Plug />}</span>;
}

export function AgentTierSettings({ owner, tiers }: { owner: boolean; tiers: TierState }) {
  const t = useT();
  const { info, setInfo, fresh, reload } = tiers;
  const known = useStore((s) => s.hosts);
  const [busy, setBusy] = useState(false);
  const [picked, setPicked] = useState(""); // 刚从“其他 N 台”里挑出来的那个：助手 + 换行 + 主机
  const local = useMemo(() => new Set(known.filter((h) => h.executor === "local").map((h) => h.name)), [known]);
  if (!info) return null;
  const agents = info.agents ?? [];

  // 不单独设时按什么：先看这个助手的默认，再看主机；面板所在的主机不看助手的默认。
  const base = (host: string) => info.hosts.find((x) => x.name === host)?.tier ?? "ask";
  const follow = (a: AgentTierRow, host: string) => (a.default && !local.has(host) ? a.default.tier : base(host));

  // risky：会因此变成“完全放开”的那一处，先说清楚风险再改。跟随过去的也算。
  const save = async (agent: string, host: string, tier: Tier | "", what: string, to: string, risky: string) => {
    if (risky && !(await askConfirm(t("把{what}设成“完全放开”？AI 提交的 L1、L2 会不经人看就执行；被网页、日志里的恶意文字带偏时，它能做的事等于那台主机登录账号能做的一切（L3 除外）。只给试验机、能随时重建的机器这样设。", { what: risky })))) return;
    setBusy(true);
    try {
      setInfo(await withVerify(() => api.setAgentTiers([{ agent, host: host || undefined, tier }])));
      toast(t("{what}改成了“{tier}”", { what, tier: to }));
    } catch (e) { if (!(e instanceof VerifyCancelled)) fail(e); } finally { setBusy(false); }
  };

  // 一个小按钮：host 为空是这个助手的默认。
  const pill = (a: AgentTierRow, host: string) => {
    const who = a.bot ?? a.name, h = host ? a.hosts[host] : undefined;
    const own = host ? h?.source === "agent-host" : !!a.default;
    const tier = host ? h?.tier : a.default?.tier;
    const following = !host ? t("跟随主机") : a.default && !local.has(host) ? t("跟随默认（{tier}）", { tier: t(tierNames[a.default.tier]) }) : t("跟随主机（{tier}）", { tier: t(tierNames[base(host)]) });
    const at = (h: string) => t("{agent} 在 {host} 上的档位", { agent: who, host: h });
    const what = host ? at(host) : t("{agent} 的默认档位", { agent: who });
    // 改成跟随以后，哪几台会变成“完全放开”。清掉助手的默认时，没单独设过的主机都会落回自己的档位。
    const opens = host ? (tier !== "full" && follow(a, host) === "full" ? [host] : [])
      : Object.keys(a.hosts).filter((x) => a.hosts[x].source !== "agent-host" && a.hosts[x].tier !== "full" && base(x) === "full");
    const now = tier ? t(tierNames[tier]) : t("跟随主机");
    const body = <>
      <span className={"tier-at" + (host ? " mono" : "")}>{host || t("默认@@助手")}</span>
      <b>{tier === "full" && <TriangleAlert />}{now}</b>
    </>;
    const cls = "tier-pill" + (own ? " own" : "") + (tier === "full" ? " full" : "");
    if (!owner) return <span key={host} className={cls} title={what}>{body}</span>;
    const row = (value: Tier | "", label: string, hint: string) => {
      const on = own ? value === tier : value === "";
      const risky = value === "full" ? what : value === "" && opens.length ? at(opens.join(", ")) : "";
      // 点的是现在这一项：什么也不改，只重新读一次，免得照着旧的以为已经设好了。
      return { on, danger: !!risky, side: on && <Check className="tier-tick" />, label: <span className="tier-opt">{label}<small>{hint}</small></span>, act: () => (on ? reload() : void save(a.name, host, value, what, label, risky)) };
    };
    return (
      <Drop key={host} className={cls} label={what + " · " + (own ? now : following)} title={what} side="left" width={286} disabled={busy || !fresh} opened={picked === a.name + "\n" + host}
        items={[
          row("", following, host ? t("不给它在这台主机上单独设") : t("不设默认，每台主机上按那台主机的档位")),
          ...tiersInOrder.map((k) => row(k, t(tierNames[k]), t(tierHint[k]))),
        ]}>
        {body}<ChevronDown className="tier-chev" />
      </Drop>
    );
  };

  // 主机多时收起来的那些，点开能看到各自是什么档位；里面有“完全放开”的，不点开也看得到。
  const rest = (a: AgentTierRow, hidden: string[]) => {
    const others = t("其他 {n} 台", { n: hidden.length }), open = hidden.filter((h) => a.hosts[h].tier === "full").length;
    const warn = open ? t("{n} 台完全放开", { n: open }) : "";
    const agent = a.bot ?? a.name;
    return (
      <Drop className="tier-pill" label={[agent, others, warn].filter(Boolean).join(" · ")} title={owner ? t("给 {agent} 在另一台主机上单独设", { agent }) : agent} side="left" width={270} disabled={owner && (busy || !fresh)}
        items={hidden.map((h) => {
          const full = a.hosts[h].tier === "full";
          return { danger: full, label: <span className="mono">{h}</span>, side: <span className={"tier-now" + (full ? " full" : "")}>{full && <TriangleAlert />}{t(tierNames[a.hosts[h].tier])}</span>, act: () => { if (owner) setPicked(a.name + "\n" + h); } };
        })}>
        <b>{others}</b>{warn && <b className="tier-warn"><TriangleAlert />{warn}</b>}<ChevronDown className="tier-chev" />
      </Drop>
    );
  };
  const pills = (a: AgentTierRow) => {
    const all = info.hosts.map((h) => h.name).filter((h) => a.hosts[h]);
    const show = all.length <= MANY ? all : all.filter((h) => a.hosts[h].source === "agent-host" || picked === a.name + "\n" + h);
    const hidden = all.filter((h) => !show.includes(h));
    return <>{["", ...show].map((h) => pill(a, h))}{hidden.length > 0 && rest(a, hidden)}</>;
  };

  return (
    <div className="card">
      <div className="card-head"><Users size={16} /><h2>{t("助手的档位")}</h2></div>
      <div className="card-body col" style={{ gap: 6 }}>
        <span className="dim">{t("给某个助手单独放宽或收紧，比如让 Claude Code 都要审批、巡检助手自动。没单独设的（灰色）先按它的默认，没设默认就跟随主机的档位；助手的默认管不到面板所在的主机。")}</span>
        {agents.length === 0 ? (
          <span className="hint">{t("还没有 AI 助手。在“应用 → 已安装”里把助手连接到 Hostower，或者在“MCP 接入”里签发令牌，它就会出现在这里。")}</span>
        ) : (
          <ul className="tier-list">
            {agents.map((a) => (
              <li key={a.name}>
                <span className="tier-face"><Face a={a} /></span>
                <span className="tier-who"><b className={a.bot ? "" : "mono"}>{a.bot ?? a.name}</b><small className={a.bot ? "mono" : ""}>{a.bot ? a.name : a.chat ? t("会话接入") : t("MCP 接入")}</small></span>
                <span className="tier-pills">{pills(a)}</span>
              </li>
            ))}
          </ul>
        )}
        {!owner && agents.length > 0 && <span className="hint">{t("只有所有者能改档位。")}</span>}
      </div>
    </div>
  );
}
