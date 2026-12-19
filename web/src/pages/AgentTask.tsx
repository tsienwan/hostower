// 派任务：先写要做什么，再挑交给谁（各主机上实际可用的助手，可以多选），最后定权限。
// 工作目录默认用助手卡片上的；没登记的助手要手填。选中的助手按“种类 + 工作目录”分组，每组提交一个请求（和原来的派任务同一个接口），
// 判级、审批、审计照常。
import { useEffect, useMemo, useState, type CSSProperties } from "react";
import { Link, useNavigate } from "react-router-dom";
import { Check, ChevronDown, Lock, Send, Sparkles, TriangleAlert } from "lucide-react";
import { api, type CrewInfo, type Level, type Preview, type Req } from "../api";
import { fail } from "../store";
import { LevelBadge } from "../ui";
import { afterSubmit } from "../quick";
import { useT } from "../i18n";
import { AgentFace, agents } from "./agentmeta";
import { readOnlyRole, slotsOf, title, type Slot } from "./AgentCrew";
import type { HostCrew } from "./Agents";

const key = (s: Slot) => s.host + "/" + s.kind;

export function TaskComposer({ crews, info }: { crews: Record<string, HostCrew>; info: CrewInfo | null }) {
  const t = useT();
  const nav = useNavigate();
  const slots = useMemo(() => slotsOf(crews, info?.cards), [crews, info]);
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

  const chosen = slots.filter((s) => picked.includes(key(s)));
  const lockedRead = chosen.some((s) => readOnlyRole(s.card?.role));
  const unconfined = chosen.filter((s) => agents.find((a) => a.id === s.kind)?.unconfined);
  const needDir = chosen.some((s) => !s.card?.dir);
  const canWrite = write && !lockedRead;
  // 按“种类 + 工作目录”分组：每组一个请求。
  const groups = useMemo(() => {
    const m = new Map<string, { agent: string; dir: string; hosts: string[] }>();
    for (const s of chosen) {
      const d = (dir.trim() || s.card?.dir || "").trim();
      const k = s.kind + "\n" + d;
      if (!m.has(k)) m.set(k, { agent: s.kind, dir: d, hosts: [] });
      m.get(k)!.hosts.push(s.host);
    }
    return [...m.values()];
  }, [chosen, dir]);
  const ready = prompt.trim() !== "" && chosen.length > 0 && groups.every((g) => g.dir.startsWith("/")) && !busy;

  const body = (g: { agent: string; dir: string; hosts: string[] }) => ({ agent: g.agent, hosts: g.hosts, dir: g.dir, prompt: prompt.trim(), write: canWrite && !agents.find((a) => a.id === g.agent)?.unconfined });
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
  const shown = all ? slots : slots.filter((s, i) => i < FOLD || !!s.card || picked.includes(key(s)));
  const hidden = slots.length - shown.length;
  useEffect(() => { if (!sent) return; const id = setTimeout(() => setSent(0), 1400); return () => clearTimeout(id); }, [sent]);
  const toggle = (k: string) => setPicked((p) => (p.includes(k) ? p.filter((x) => x !== k) : [...p, k]));

  return (
    <div className={"card composer task-composer" + (sent ? " sent" : "") + (busy ? " busy" : "")}>
      <div className="card-head"><h2>{t("派任务")}</h2><span className="muted hide-sm" style={{ fontSize: 12.5 }}>{t("每个助手只在自己那台主机上看、自己那台主机上改")}</span></div>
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
          <label>{t("交给谁")}<span className="muted" style={{ fontWeight: 400 }}>{picked.length ? " · " + t("已选 {n} 个", { n: picked.length }) : " · " + t("可以多选，同一件事各自去做")}</span></label>
          {slots.length === 0 ? (
            <span className="hint">{t("还没检测到能交任务的助手。")} <Link to="/apps">{t("去应用里安装")}</Link></span>
          ) : (
            <div className="task-picks" role="group" aria-label={t("交给谁")}>
              {shown.map((s, i) => {
                const on = picked.includes(key(s));
                return (
                  <button key={key(s)} className={"task-pick" + (on ? " on" : "")} style={{ "--i": i } as CSSProperties} aria-pressed={on} onClick={() => toggle(key(s))} title={s.card?.duty || title(s.kind)}>
                    <AgentFace id={s.kind} size="sm" />
                    <span className="task-pick-text">
                      <span className="task-pick-name">{s.card ? s.card.name : s.host}</span>
                      <span className="task-pick-where">{s.card ? <><span className="mono">{s.host}</span> · {title(s.kind)}</> : title(s.kind)}</span>
                    </span>
                    {readOnlyRole(s.card?.role) && !on && <Lock size={12} className="task-pick-lock" aria-label={t("只读")} />}
                    <span className="task-pick-check" aria-hidden><Check size={11} strokeWidth={3} /></span>
                  </button>
                );
              })}
              {hidden > 0 && <button className="task-pick more" onClick={() => setAll(true)}><ChevronDown size={15} />{t("还有 {n} 个", { n: hidden })}</button>}
            </div>
          )}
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
            <input id="task-dir" className="input mono" value={dir} onChange={(e) => setDir(e.target.value)}
              placeholder={chosen.length && !needDir ? t("用各助手卡片上的目录") : "/srv/app"} />
            {needDir && !dir.trim() && <span className="hint">{t("有没登记的助手，要填一个工作目录。")}</span>}
          </div>
        </div>

        {unconfined.length > 0 && (
          <div className="note warn"><TriangleAlert /><span>{t("{name} 没有只读模式：它拿到的是读写文件和联网查询的工具（不给终端），能改登录账号够得着的任何文件。这类任务固定按 L2 审批。", { name: title(unconfined[0].kind) })}</span></div>
        )}

        <div className="task-actions">
          <span className="muted task-foot">{groups.length > 1 ? t("会生成 {n} 个请求（每种助手、每个工作目录一个），批准后才运行。", { n: groups.length }) : t("提交后变成一个请求，批准后才运行；每台主机的输出实时显示在请求页上。")}</span>
          {level && <span className="task-level" title={t("按现在的内容估的等级；提交后照常判级")}>{t("预计")} <LevelBadge level={level} /></span>}
          <button className={"btn primary task-send" + (ready ? " ready" : "")} disabled={!ready} onClick={submit} title="Ctrl + Enter"><Send className="send-icon" />{busy ? t("正在提交…") : t("提交任务")}</button>
        </div>
      </div>
    </div>
  );
}
