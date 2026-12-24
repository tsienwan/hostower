// 主机的档位：让 AI（MCP 入口）提交的请求少等人批。所有人能看，只有所有者能在当场验证后改。
import { useCallback, useEffect, useRef, useState } from "react";
import { Cpu, Gauge, TriangleAlert, Zap } from "lucide-react";
import { api, type HostTier, type Tier, type TierInfo } from "../api";
import { askConfirm } from "../dialogs";
import { fail, toast, useStore } from "../store";
import { useCached } from "../cache";
import { Select } from "../controls";
import { VerifyCancelled, withVerify } from "../verify";
import { stamp } from "../ui";
import { useT } from "../i18n";
import { autoL1, setAutoL1 } from "../quick";

// 键带“@@档位”：“审批”“自动”在别处另有译法（导航里的“审批”、开关里的“自动”）。
export const tierNames: Record<Tier, string> = { ask: "审批@@档位", auto: "自动@@档位", full: "完全放开" };
export const tierHint: Record<Tier, string> = {
  ask: "AI 提交的变更都等人批",
  auto: "AI 提交的 L1 直接执行，L2 仍等人批",
  full: "AI 提交的 L1、L2 都直接执行",
};

/** 设置页上三张档位卡片（主机、助手、采集程序自动更新）看的是同一份：只读一次，一张里改了另外两张也跟着变。 */
export interface TierState {
  info: TierInfo | null;
  setInfo: (v: TierInfo) => void;
  /** 这次打开设置页以后读到过。档位是权限设置：上次记下的只用来显示，读到之前不能改。 */
  fresh: boolean;
  /** 重新读一次。 */
  reload: () => void;
}

export function useTiers(settled: (card: string) => void): TierState {
  const [info, setInfo] = useCached<TierInfo>("settings.tiers");
  const [fresh, setFresh] = useState(false);
  const at = useStore((s) => s.tiersAt);
  useEffect(() => { api.tiers().then((v) => { setInfo(v); setFresh(true); }).catch(fail).finally(() => settled("tiers")); }, [setInfo, settled]);
  // 别的窗口、别的设备改了，这里也跟着变：照着旧的去点，会以为已经设好了。
  const reload = useCallback(() => { api.tiers().then(setInfo).catch(() => {}); }, [setInfo]);
  const seen = useRef(at);
  useEffect(() => { if (at !== seen.current) { seen.current = at; reload(); } }, [at, reload]);
  return { info, setInfo, fresh, reload };
}

/** 一台主机的档位怎么来的。 */
export function TierSource({ h }: { h: HostTier }) {
  const t = useT();
  if (h.source === "local") return <span className="muted">{t("面板所在的主机：没单独设过时固定按审批")}</span>;
  if (h.source === "default") return <span className="muted">{t("跟随默认")}</span>;
  return <span className="muted">{h.by ? t("{by} 于 {at} 设定", { by: h.by, at: stamp(h.at!) }) : ""}</span>;
}

/** 自己发起的操作：提交以后怎么批。只存在这台设备上。 */
export function OwnActionSettings() {
  const t = useT();
  const [on, setOn] = useState(autoL1);
  const toggle = () => { setAutoL1(!on); setOn(!on); toast(!on ? t("L1 操作提交后会直接执行") : t("L1 操作提交后会先请你确认")); };
  return (
    <div className="card">
      <div className="card-head"><Zap size={16} /><h2>{t("自己发起的操作")}</h2><span className="muted hide-sm">{t("只影响这台设备")}</span></div>
      <div className="card-body col" style={{ gap: 12 }}>
        <span className="dim">{t("在页面上提交操作以后不用再去请求页批准：L1（变更）可以提交后直接执行；L2（高危）就地弹出确认框，输入主机名、用 Passkey 或动态码验证身份后执行；L3 仍要到请求页逐项核对。审计里照常记下是谁批准的。AI 提交的请求不受影响，它们看下面主机的档位。")}</span>
        <div className="row" style={{ alignItems: "flex-start", gap: 20 }}>
          <div style={{ flex: 1, minWidth: 0 }}>
            <div className="setting-name">{t("L1 操作提交后直接执行")}</div>
            <div className="setting-desc">{t("关掉时，L1 操作也会先弹出确认框。")}</div>
          </div>
          <button role="switch" aria-checked={on} aria-label={t("L1 操作提交后直接执行")} className={"switch" + (on ? " on" : "")} onClick={toggle}><span /></button>
        </div>
      </div>
    </div>
  );
}

export function TierSettings({ owner, tiers }: { owner: boolean; tiers: TierState }) {
  const t = useT();
  const { info, setInfo, fresh } = tiers;
  const local = useStore((s) => s.hosts).filter((h) => h.executor === "local").map((h) => h.name);
  const [busy, setBusy] = useState(false);
  if (!info) return null;

  // to 是改完以后实际生效的档位：调到“完全放开”（跟随过去的也算）之前说清楚风险；改动都要当场验证。
  const change = async (what: string, to: Tier, go: () => Promise<TierInfo>) => {
    if (to === "full" && !(await askConfirm(t("把{what}设成“完全放开”？AI 提交的 L1、L2 会不经人看就执行；被网页、日志里的恶意文字带偏时，它能做的事等于那台主机登录账号能做的一切（L3 除外）。只给试验机、能随时重建的机器这样设。", { what })))) return;
    setBusy(true);
    try {
      setInfo(await withVerify(go));
      toast(t("档位已更新"));
    } catch (e) { if (!(e instanceof VerifyCancelled)) fail(e); } finally { setBusy(false); }
  };
  const opts = (Object.keys(tierNames) as Tier[]).map((k) => ({ value: k, label: t(tierNames[k]) }));
  const following = info.hosts.filter((h) => h.source === "default").length;

  return (
    <div className="card">
      <div className="card-head"><Gauge size={16} /><h2>{t("主机的档位")}</h2></div>
      <div className="card-body col" style={{ gap: 12 }}>
        <span className="dim">{t("让 AI 助手（MCP 入口）提交的请求少等人批。只作用于 AI 发起的请求：L3、人发起的请求、终端都不受影响；一次请求涉及的每台主机都允许才直接执行。按档位执行的请求在审计里记为“策略批准”。")}</span>
        <div className="setting-row">
          <div>
            <div className="setting-name">{t("默认档位")}</div>
            <div className="setting-desc">{t("没单独设过的主机跟随它（现在 {n} 台）。{hint}", { n: following, hint: t(tierHint[info.default.tier]) })}</div>
          </div>
          <div style={{ minWidth: 160 }}>
            <Select value={info.default.tier} options={opts} disabled={!owner || busy || !fresh}
              onChange={(v) => v !== info.default.tier && change(t("默认档位"), v as Tier, () => api.setDefaultTier(v as Tier))} />
          </div>
        </div>
        <div className="table-wrap">
          <table className="table tier-hosts">
            <thead><tr><th>{t("主机")}</th><th>{t("档位")}</th><th>{t("来源@@档位")}</th></tr></thead>
            <tbody>
              {info.hosts.map((h) => (
                <tr key={h.name}>
                  <td className="mono">{h.name}</td>
                  <td style={{ minWidth: 170 }}>
                    <Select value={h.source === "host" ? h.tier : ""} disabled={!owner || busy || !fresh}
                      options={[{ value: "", label: local.includes(h.name) ? t("跟随默认（固定审批）") : t("跟随默认（{tier}）", { tier: t(tierNames[info.default.tier]) }) }, ...opts]}
                      onChange={(v) => change(t("主机 {name}", { name: h.name }), (v as Tier | "") || (local.includes(h.name) ? "ask" : info.default.tier), () => api.setHostTier(h.name, v as Tier | ""))} />
                  </td>
                  <td className={h.source === "default" && h.tier !== "full" ? "same" : undefined}>{h.tier === "full" && <span className="badge crit" style={{ marginRight: 6 }}><TriangleAlert size={12} />{t("完全放开")}</span>}<TierSource h={h} /></td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
        {!owner && <span className="hint">{t("只有所有者能改档位。")}</span>}
      </div>
    </div>
  );
}

/**
 * 增强采集程序的自动更新开关。单独一张卡片，主机页的进程卡片直接链到这里（#agent-auto）。
 * 开关只有所有者能在当场验证后改；放行的判断在内核里（kernel/agentauto.go）。
 * shown：“安全”分区已经画出来了（没画出来时滚不过去）。
 */
export function AgentAutoSettings({ owner, tiers, shown }: { owner: boolean; tiers: TierState; shown: boolean }) {
  const t = useT();
  const { info, setInfo, fresh } = tiers;
  const [busy, setBusy] = useState(false);
  const ref = useRef<HTMLDivElement>(null);
  // 从主机页点过来时，等分区画出来再滚到这张卡片。有卡片读得特别慢、分区先画出来时，它晚到会把这张往下推，所以等一会儿再对准一次。
  const there = !!info && shown;
  useEffect(() => {
    if (!there || location.hash !== "#agent-auto") return;
    const go = () => ref.current?.scrollIntoView({ block: "center", behavior: "instant" });
    go();
    const ids = [300, 900].map((ms) => setTimeout(go, ms));
    return () => ids.forEach(clearTimeout);
  }, [there]);
  if (!info) return null;
  return (
    <div className="card" id="agent-auto" ref={ref}>
      <div className="card-head"><Cpu size={16} /><h2>{t("增强采集程序")}</h2></div>
      <div className="card-body col" style={{ gap: 12 }}>
    <div className="row" style={{ alignItems: "flex-start", gap: 20 }}>
      <div style={{ flex: 1, minWidth: 0 }}>
        <div className="setting-name">{t("增强采集自动更新")}</div>
        <div className="setting-desc">{t("面板更新以后，把主机上旧版的增强采集程序直接换成面板自带的版本，不用再批准。只放行这一种请求：命令固定、程序是面板自己带着的那一份（内核会核对摘要）、只更新原本就装着的主机。关着时照样发起更新请求，等你批准。在审计里记为“增强采集自动更新”。")}</div>
        {info.agentAuto.on && info.agentAuto.by && <div className="setting-desc" style={{ marginTop: 6 }}>{t("{by} 于 {at} 打开", { by: info.agentAuto.by, at: stamp(info.agentAuto.at!) })}</div>}
      </div>
      <button role="switch" aria-checked={info.agentAuto.on} aria-label={t("增强采集自动更新")} className={"switch" + (info.agentAuto.on ? " on" : "")} disabled={!owner || busy || !fresh}
        onClick={async () => {
          setBusy(true);
          try {
            const r = await withVerify(() => api.setAgentAuto(!info.agentAuto.on));
            setInfo(r);
            toast(r.agentAuto.on ? t("已打开增强采集自动更新") : t("已关闭增强采集自动更新"));
          } catch (e) { if (!(e instanceof VerifyCancelled)) fail(e); } finally { setBusy(false); }
        }}><span /></button>
    </div>
        {!owner && <span className="hint">{t("只有所有者能改这个开关。")}</span>}
      </div>
    </div>
  );
}
