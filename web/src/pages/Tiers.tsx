// 主机的档位：让 AI（MCP 入口）提交的请求少等人批。所有人能看，只有所有者能在当场验证后改。
import { useCallback, useEffect, useState } from "react";
import { Gauge, TriangleAlert } from "lucide-react";
import { api, type HostTier, type Tier, type TierInfo } from "../api";
import { askConfirm } from "../dialogs";
import { fail, toast } from "../store";
import { Select } from "../controls";
import { VerifyCancelled, withVerify } from "../verify";
import { stamp } from "../ui";
import { useT } from "../i18n";

// 键带“@@档位”：“审批”“自动”在别处另有译法（导航里的“审批”、开关里的“自动”）。
export const tierNames: Record<Tier, string> = { ask: "审批@@档位", auto: "自动@@档位", full: "完全放开" };
const tierHint: Record<Tier, string> = {
  ask: "AI 提交的变更都等人批",
  auto: "AI 提交的 L1 直接执行，L2 仍等人批",
  full: "AI 提交的 L1、L2 都直接执行",
};

/** 一台主机的档位怎么来的。 */
export function TierSource({ h }: { h: HostTier }) {
  const t = useT();
  if (h.source === "local") return <span className="muted">{t("面板所在的主机：没单独设过时固定按审批")}</span>;
  if (h.source === "default") return <span className="muted">{t("跟随默认")}</span>;
  return <span className="muted">{h.by ? t("{by} 于 {at} 设定", { by: h.by, at: stamp(h.at!) }) : ""}</span>;
}

export function TierSettings({ owner }: { owner: boolean }) {
  const t = useT();
  const [info, setInfo] = useState<TierInfo | null>(null);
  const [busy, setBusy] = useState(false);
  const load = useCallback(() => { api.tiers().then(setInfo).catch(fail); }, []);
  useEffect(load, [load]);
  if (!info) return null;

  // 调到“完全放开”之前说清楚风险；改动都要当场验证。
  const change = async (what: string, to: Tier | "", go: () => Promise<TierInfo>) => {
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
            <Select value={info.default.tier} options={opts} disabled={!owner || busy}
              onChange={(v) => v !== info.default.tier && change(t("默认档位"), v as Tier, () => api.setDefaultTier(v as Tier))} />
          </div>
        </div>
        <div className="table-wrap">
          <table className="table">
            <thead><tr><th>{t("主机")}</th><th>{t("档位")}</th><th>{t("来源")}</th></tr></thead>
            <tbody>
              {info.hosts.map((h) => (
                <tr key={h.name}>
                  <td className="mono">{h.name}</td>
                  <td style={{ minWidth: 170 }}>
                    <Select value={h.source === "host" ? h.tier : ""} disabled={!owner || busy}
                      options={[{ value: "", label: h.source === "local" ? t("跟随默认（固定审批）") : t("跟随默认（{tier}）", { tier: t(tierNames[info.default.tier]) }) }, ...opts]}
                      onChange={(v) => change(t("主机 {name}", { name: h.name }), v as Tier | "", () => api.setHostTier(h.name, v as Tier | ""))} />
                  </td>
                  <td>{h.tier === "full" && <span className="badge crit" style={{ marginRight: 6 }}><TriangleAlert size={12} />{t("完全放开")}</span>}<TierSource h={h} /></td>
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
