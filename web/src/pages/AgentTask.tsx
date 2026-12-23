// 派任务：先写要做什么，再挑交给谁，最后定权限。
// 默认交给主 Agent（它自己做，或者用 MCP 工具再分给合适的助手）；点了具体的助手就只交给它们（可以多选，各自去做）。
// 每个助手只列一次：主 Agent 不在后面再列一遍；和别的助手一起选时，各自去做同一件事。
// 还没指定主 Agent 时先指定：面板按“接没接入 MCP、助手种类、主机负载”推荐一个，所有者点一下、当场验证后生效。
// 工作目录默认用助手卡片上的；没登记的助手要手填；容器版在容器里运行，不用工作目录。
// 选中的助手按“种类 + 工作目录”分组（容器版每个单独一组），每组提交一个请求，判级、审批、审计照常。
import { useEffect, useMemo, useState, type CSSProperties } from "react";
import { Link, useNavigate } from "react-router-dom";
import { Box, Check, ChevronDown, ChevronRight, Crown, Lock, Send, Sparkles, TriangleAlert, Users } from "lucide-react";
import { api, type CrewInfo, type Level, type Preview, type Req } from "../api";
import { fail, toast, useStore } from "../store";
import { VerifyCancelled, withVerify } from "../verify";
import { LevelBadge } from "../ui";
import { afterSubmit } from "../quick";
import { useT } from "../i18n";
import { AgentFace, agents } from "./agentmeta";
import { MainDialog, leadSlot, readOnlyRole, roleName, slotsOf, title, tokenNameOf, type Slot } from "./AgentCrew";
import type { HostCrew } from "./Agents";

const key = (s: Slot) => s.host + "/" + s.kind;
type Group = { agent: string; dir: string; hosts: string[]; container?: string; lead?: boolean };
// 当主 Agent 的合适程度：会拆任务、会调用工具的排前面。
const leadFit: Record<string, number> = { claude: 40, codex: 34, hermes: 26, openclaw: 22 };

/** 推荐谁当主 Agent：只看能接入 MCP 的那几种助手，主机要在线。
 * 已经接入 MCP 的优先（马上能用），其次看助手种类，再看主机的 CPU 和内存余量；容器版常驻、和面板同一台的各加一点。 */
function recommendLead(slots: Slot[], tokens: string[], hosts: { name: string; status: { online: boolean; latest?: { cpu: number; mem: number } } }[]) {
  const list = slots.flatMap((s) => {
    const h = hosts.find((x) => x.name === s.host);
    if (!s.seen || !(s.kind in leadFit) || !h?.status.online) return [];
    // 应用市场装的才知道它的令牌叫什么；自己装的要所有者在主 Agent 对话框里手动对上。
    const token = s.instance ? tokenNameOf(s.host, s.instance) : "";
    const connected = !!token && tokens.includes(token);
    const cpu = h.status.latest?.cpu ?? 50, mem = h.status.latest?.mem ?? 50;
    const idle = cpu < 50 && mem < 75;
    const score = leadFit[s.kind] + (connected ? 30 : 0) + (100 - cpu) * 0.15 + (100 - mem) * 0.1 + (s.container ? 4 : 0) + (s.host === "local" ? 4 : 0);
    return [{ slot: s, token, connected, idle, score }];
  });
  return list.sort((a, b) => b.score - a.score);
}

export function TaskComposer({ crews, info, setInfo }: { crews: Record<string, HostCrew>; info: CrewInfo | null; setInfo: (r: CrewInfo) => void }) {
  const t = useT();
  const nav = useNavigate();
  const owner = useStore((s) => s.boot?.user?.role === "owner");
  const hosts = useStore((s) => s.hosts);
  const slots = useMemo(() => slotsOf(crews, info?.cards), [crews, info]);
  // 主 Agent 是哪台主机上的哪个助手：一键接入的令牌按“主机.实例”命名，据此对上。对不上（手动签发的令牌、不在面板管理的主机上）时面板没法直接把任务交给它。
  const lead = useMemo(() => { const s = leadSlot(slots, info?.main); return s?.seen ? s : undefined; }, [slots, info]);
  const picks = useMemo(() => recommendLead(slots, info?.tokens ?? [], hosts), [slots, info, hosts.map((h) => h.name + h.status.online).join()]); // eslint-disable-line react-hooks/exhaustive-deps
  // 每个助手现在的状态：主机在不在线、它是不是正在干活（有正在执行的 Agent 请求）。
  const requests = useStore((s) => s.requests);
  const working = useMemo(() => {
    const set = new Set<string>();
    for (const r of requests) {
      const m = /^agent(?:-summary)?:(\w+)$/.exec(r.snippet ?? "");
      if (!m || r.state !== "running") continue;
      for (const tg of r.targets) if (tg.state === "running") set.add(tg.host + "/" + m[1]);
    }
    return set;
  }, [requests]);
  const offline = (host: string) => { const h = hosts.find((x) => x.name === host); return !!h && h.status.known && !h.status.online; };
  const tint = (kind: string) => agents.find((a) => a.id === kind)?.color ?? "var(--primary)";
  // 一格助手：头像带状态点，名字旁边是角色，下面一行是在哪台主机、是什么助手；正在干活时换成跳动的小点。
  const face = (s: Slot) => (
    <span className="tp-ava">
      <AgentFace id={s.kind} size="sm" />
      <i className={"tp-dot " + (offline(s.host) ? "off" : working.has(key(s)) ? "busy" : "ok")} />
    </span>
  );
  const where = (s: Slot, named: boolean) => offline(s.host) ? <><span className="mono">{s.host}</span> · {t("离线")}</>
    : working.has(key(s)) ? <span className="tp-working">{t("正在干活")}<span className="think-dots"><i /><i /><i /></span></span>
    : named ? <><span className="mono">{s.host}</span> · {title(s.kind)}</> : title(s.kind);
  const [choosing, setChoosing] = useState(false);
  const [setting, setSetting] = useState(false);
  const makeLead = async (name: string, s: Slot) => {
    setSetting(true);
    try { setInfo(await withVerify(() => api.setCrewMain(name, s.host, s.kind))); toast(t("主 Agent 已设为 {name}", { name })); }
    catch (e) { if (!(e instanceof VerifyCancelled)) fail(e); } finally { setSetting(false); }
  };
  const [prompt, setPrompt] = useState("");
  const [picked, setPicked] = useState<string[]>([]);
  const [write, setWrite] = useState(false);
  const [dir, setDir] = useState("");
  const [level, setLevel] = useState<Level | null>(null);
  const [busy, setBusy] = useState(false);
  // 常用任务：点一下填进输入框，再按需要改。
  const starters = [
    [t("检查磁盘、内存和错误日志"), t("检查磁盘、内存和最近的错误日志，有异常就说明原因和建议的处理办法，不要改动任何文件。")],
    [t("审查最近的改动"), t("审查工作目录里最近的改动（git diff），指出可能的问题和风险。")],
    [t("摸清这个项目"), t("看看这个项目是做什么的、怎么构建和运行，整理成一份简短的说明。")],
  ];
  const [all, setAll] = useState(false);
  const [sent, setSent] = useState(0);

  // 没点具体的助手、主 Agent 又对得上时，交给主 Agent。
  const toLead = picked.length === 0 && !!lead;
  const chosen = toLead ? [lead!] : slots.filter((s) => picked.includes(key(s)));
  const lockedRead = chosen.some((s) => readOnlyRole(s.card?.role));
  // 容器版在容器里运行：碰不到主机上的文件，不算“没有只读模式”的那一类，也不用工作目录。
  const unconfined = chosen.filter((s) => !s.container && agents.find((a) => a.id === s.kind)?.unconfined);
  const onHost = chosen.filter((s) => !s.container);
  const needDir = onHost.some((s) => !s.card?.dir);
  const canWrite = write && !lockedRead;
  // 按“种类 + 工作目录”分组：每组一个请求。容器版和主 Agent 各自单独一组。
  const groups = useMemo(() => {
    const m = new Map<string, Group>();
    for (const s of chosen) {
      const d = s.container ? "" : (dir.trim() || s.card?.dir || "").trim();
      const k = s.container ? "c\n" + key(s) : s.kind + "\n" + d;
      if (!m.has(k)) m.set(k, { agent: s.kind, dir: d, hosts: [], container: s.container, lead: toLead || undefined });
      m.get(k)!.hosts.push(s.host);
    }
    return [...m.values()];
  }, [chosen.map(key).join(), dir, toLead]); // eslint-disable-line react-hooks/exhaustive-deps
  const ready = prompt.trim() !== "" && chosen.length > 0 && groups.every((g) => g.container || g.dir.startsWith("/")) && !busy;

  const body = (g: Group) => ({ agent: g.agent, hosts: g.hosts, dir: g.dir, container: g.container, lead: g.lead, prompt: prompt.trim(), write: canWrite && (!!g.container || !agents.find((a) => a.id === g.agent)?.unconfined) });
  // 填好以后在后台估一次等级，显示在提交按钮旁边；不用多点一步“预览”。提交后照常判级，就地批准框里有完整的命令。
  const sig = JSON.stringify(groups.map(body));
  useEffect(() => {
    setLevel(null);
    if (!ready) return;
    let on = true;
    const id = setTimeout(() => {
      Promise.all(groups.map((g) => api.agentTask({ ...body(g), preview: true }) as Promise<Preview>))
        .then((ps) => { if (on) setLevel(ps.map((p) => p.level).sort().at(-1) ?? null); }).catch(() => {});
    }, 600);
    return () => { on = false; clearTimeout(id); };
  }, [sig, ready]); // eslint-disable-line react-hooks/exhaustive-deps
  const submit = async () => {
    if (!ready) return;
    setBusy(true);
    try {
      const reqs: Req[] = [];
      for (const g of groups) reqs.push(...(((await api.agentTask(body(g))) as { requests?: Req[] }).requests ?? []));
      setPrompt(""); setPicked([]); setSent(Date.now());
      // 每个请求都交给就地批准：一个请求时批准后跳到进度页，多个时去审批页。
      await afterSubmit(nav, reqs, { watch: reqs.length === 1 });
    } catch (e) { fail(e); } finally { setBusy(false); }
  };
  // 助手多的时候先显示登记过的、选中的和前几个，其余收起来。
  const FOLD = 6;
  const rest = lead ? slots.filter((s) => key(s) !== key(lead)) : slots;
  const shown = all ? rest : rest.filter((s, i) => i < FOLD || !!s.card || picked.includes(key(s)));
  const hidden = rest.length - shown.length;
  useEffect(() => { if (!sent) return; const id = setTimeout(() => setSent(0), 1400); return () => clearTimeout(id); }, [sent]);
  // 只剩主 Agent 时等于没点别人，回到默认：交给它，由它分派。
  const toggle = (k: string) => setPicked((p) => {
    const next = p.includes(k) ? p.filter((x) => x !== k) : [...p, k];
    return lead && next.length === 1 && next[0] === key(lead) ? [] : next;
  });
  const leadOn = toLead || (!!lead && picked.includes(key(lead)));

  return (
    <div className={"card composer task-composer" + (sent ? " sent" : "") + (busy ? " busy" : "")}>
      <div className="card-head"><h2>{t("派任务")}</h2><span className="muted hide-sm" style={{ fontSize: 12.5 }}>{t("每个助手只在自己那台主机上看、自己那台主机上改")}</span></div>
      {info && !info.main ? (
        <div className="card-body col lead-setup" style={{ gap: 14 }}>
          <div className="lead-setup-head"><Crown size={18} /><div><b>{t("先指定一个主 Agent")}</b><span className="muted">{t("任务默认交给主 Agent：它自己做，或者分给合适的助手再汇总。指定以后才能派任务。")}</span></div></div>
          {picks.length > 0 ? (
            <div className="lead-pick">
              <AgentFace id={picks[0].slot.kind} />
              <div className="lead-pick-text">
                <span className="lead-pick-name">{t("推荐")} <b>{title(picks[0].slot.kind)}</b> <span className="mono muted">{picks[0].slot.host}</span></span>
                <span className="lead-why">
                  {picks[0].connected ? <i className="ok">{t("已接入 MCP")}</i> : <i className="warn">{t("还没接入 MCP")}</i>}
                  {picks[0].idle && <i>{t("主机负载低")}</i>}
                  {picks[0].slot.container && <i>{t("容器里常驻")}</i>}
                  {picks[0].slot.host === "local" && <i>{t("和面板同一台")}</i>}
                </span>
              </div>
              {!owner ? <span className="muted">{t("只有所有者能指定主 Agent")}</span>
                : picks[0].connected ? <button className="btn primary" disabled={setting} onClick={() => makeLead(picks[0].token, picks[0].slot)}><Crown />{t("设为主 Agent")}</button>
                : <Link className="btn primary" to="/apps">{t("先去接入 MCP")}</Link>}
            </div>
          ) : (
            <span className="hint">{t("还没有能当主 Agent 的助手：在“应用”里装一个 Claude Code、Codex、Hermes 或 OpenClaw，再在“已安装”里把它连接到 Hostower。")} <Link to="/apps">{t("去应用里安装")}</Link></span>
          )}
          {picks.length > 0 && !picks[0].connected && <span className="hint">{t("在“应用 → 已安装”里点它的“连接到 Hostower”，接入后回到这里指定。")}</span>}
          {owner && <button className="btn lead-other" onClick={() => setChoosing(true)}><Users />{t("选别的助手")}<ChevronRight className="lead-other-go" /></button>}
          {choosing && <MainDialog info={info} slots={slots} onClose={() => setChoosing(false)} onSaved={(r) => { setInfo(r); setChoosing(false); }} />}
        </div>
      ) : (
      <div className="card-body col" style={{ gap: 18 }}>
        <div className="task-ask">
          <textarea className="textarea task-input" rows={4} maxLength={4000} value={prompt} aria-label={t("要做什么")}
            placeholder={t("要做什么？写清楚目标、范围和要交回什么。")}
            onChange={(e) => setPrompt(e.target.value)}
            onKeyDown={(e) => { if (e.key === "Enter" && (e.ctrlKey || e.metaKey)) { e.preventDefault(); submit(); } }} />
          {!prompt && (
            <div className="task-starters">
              <Sparkles size={13} />
              {starters.map(([label, text]) => <button key={label} className="task-starter" title={text} onClick={() => setPrompt(text)}>{label}</button>)}
            </div>
          )}
        </div>

        <div className="field">
          <label>{t("交给谁")}<span className="muted" style={{ fontWeight: 400 }}>{picked.length ? " · " + t("已选 {n} 个", { n: picked.length }) : !toLead ? " · " + t("可以多选，同一件事各自去做") : rest.length > 0 ? " · " + t("默认交给主 Agent；点具体的助手就只交给它们") : ""}</span></label>
          {slots.length === 0 ? (
            <span className="hint">{t("还没检测到能交任务的助手。")} <Link to="/apps">{t("去应用里安装")}</Link></span>
          ) : (
            <div className="task-picks" role="group" aria-label={t("交给谁")}>
              {lead && (
                <button className={"task-pick lead" + (leadOn ? " on" : "") + (working.has(key(lead)) ? " busy" : "") + (offline(lead.host) ? " off" : "")} style={{ "--c": tint(lead.kind), "--i": 0 } as CSSProperties} aria-pressed={leadOn} onClick={() => { if (!toLead) toggle(key(lead)); }} title={t("主 Agent 自己做，或者再分给合适的助手，最后汇总成一份回复")}>
                  {face(lead)}
                  <span className="task-pick-text">
                    <span className="task-pick-name"><Crown size={13} className="task-pick-crown" /><span className="tp-name">{t("主 Agent")}</span>{lead.container && <span className="tp-role box" title={t("容器版")}><Box size={9} aria-label={t("容器版")} /></span>}</span>
                    <span className="task-pick-where">{lead.card && !offline(lead.host) && !working.has(key(lead)) ? <>{lead.card.name} · <span className="mono">{lead.host}</span></> : where(lead, true)}</span>
                  </span>
                  <span className="task-pick-check" aria-hidden><Check size={11} strokeWidth={3} /></span>
                </button>
              )}
              {shown.map((s, i) => {
                const on = picked.includes(key(s));
                return (
                  <button key={key(s)} className={"task-pick" + (on ? " on" : "") + (working.has(key(s)) ? " busy" : "") + (offline(s.host) ? " off" : "")} style={{ "--c": tint(s.kind), "--i": i + 1 } as CSSProperties} aria-pressed={on} onClick={() => toggle(key(s))} title={s.card?.duty || title(s.kind)}>
                    {face(s)}
                    <span className="task-pick-text">
                      <span className="task-pick-name">
                        <span className="tp-name">{s.card ? s.card.name : s.host}</span>
                        {s.card && <span className={"tp-role " + s.card.role}>{readOnlyRole(s.card.role) && <Lock size={9} aria-hidden />}{t(roleName(s.card.role))}</span>}
                        {s.container && <span className="tp-role box" title={t("容器版")}><Box size={9} aria-label={t("容器版")} /></span>}
                      </span>
                      <span className="task-pick-where">{where(s, !!s.card)}</span>
                    </span>
                    <span className="task-pick-check" aria-hidden><Check size={11} strokeWidth={3} /></span>
                  </button>
                );
              })}
              {hidden > 0 && <button className="task-pick more" onClick={() => setAll(true)}><ChevronDown size={15} />{t("还有 {n} 个", { n: hidden })}</button>}
            </div>
          )}
          {info?.main && !lead && <span className="hint">{t("主 Agent {name} 还没对上是哪台主机上的哪个助手，面板没法把任务直接交给它：在下面“助手团队”的主 Agent 里选一下，或者在这里点具体的助手。", { name: info.main.name })}</span>}
        </div>

        <div className="task-opts">
          <div className="field">
            <label>{t("权限")}</label>
            <div className="seg" role="radiogroup" aria-label={t("权限")}>
              <button role="radio" aria-checked={!canWrite} className={!canWrite ? "on" : ""} onClick={() => setWrite(false)}>{t("只读")}</button>
              <button role="radio" aria-checked={canWrite} className={canWrite ? "on" : ""} disabled={lockedRead} onClick={() => setWrite(true)}>{t("可改文件")}</button>
            </div>
            <span className="hint">{lockedRead ? t("选中了审查或答疑助手，只能只读。") : canWrite ? t("只放开工作目录里的修改；执行别的命令、改别处的文件仍会被拒绝。") : t("只读：助手只能看、不能改，要它执行命令时会被拒绝。")}</span>
          </div>
          <div className="field">
            <label htmlFor="task-dir">{t("工作目录")}</label>
            {chosen.length > 0 && onHost.length === 0 ? <span className="hint">{t("容器版在容器里运行，碰不到主机上的文件，不用工作目录。")}</span> : <>
              <input id="task-dir" className="input mono" value={dir} onChange={(e) => setDir(e.target.value)}
                placeholder={chosen.length && !needDir ? t("用各助手卡片上的目录") : "/srv/app"} />
              {needDir && !dir.trim() && <span className="hint">{t("有没登记的助手，要填一个工作目录。")}</span>}
            </>}
          </div>
        </div>

        {unconfined.length > 0 && (
          <div className="note warn"><TriangleAlert /><span>{t("{name} 没有只读模式：它拿到的是读写文件和联网查询的工具（不给终端），能改登录账号够得着的任何文件。这类任务固定按 L2 审批。", { name: title(unconfined[0].kind) })}</span></div>
        )}

        <div className="task-actions">
          <span className="muted task-foot">{toLead ? t("交给主 Agent：它自己做，或者再分给合适的助手；它分出去的每个任务照常判级、审批。") : groups.length > 1 ? t("会生成 {n} 个请求（每种助手、每个工作目录一个），批准后才运行。", { n: groups.length }) : t("提交后变成一个请求，批准后才运行；每台主机的输出实时显示在请求页上。")}</span>
          {level && <span className="task-level" title={t("按现在的内容估的等级；提交后照常判级")}>{t("预计")} <LevelBadge level={level} /></span>}
          <button className={"btn primary task-send" + (ready ? " ready" : "")} disabled={!ready} onClick={submit} title="Ctrl + Enter"><Send className="send-icon" />{busy ? t("正在提交…") : t("提交任务")}</button>
        </div>
      </div>
      )}
    </div>
  );
}
