import { Suspense, lazy, useEffect, useMemo, useRef, useState } from "react";
import { Link, useLocation, useNavigate, useParams, useSearchParams } from "react-router-dom";
import { Activity, ArrowLeft, Ban, Check, ChevronDown, ChevronRight, Download, Fingerprint, KeyRound, Play, Rocket, RotateCw, ShieldAlert, ShieldCheck, ShieldX, Square, TriangleAlert, Undo2 } from "lucide-react";
import { api, ApiError, targetKey, type Finding, type HostTier, type Req, type Target } from "../api";
import { tierNames } from "./Tiers";
import { MigrateProgress } from "./AppMigrate";
import { canRerun, rerunState } from "./Run";
import { AliasOf } from "../HostAlias";
import { backAfterApproval, fail, seedOutput, toast, upsertRequest, useOutput, useStore } from "../store";
import { verify } from "../verify";
import { Empty, LevelBadge, Modal, StateBadge, TargetIcon, ago, b64text, bytes, duration, levelMeta, stamp as clock, targetText } from "../ui";
import { t, ts, useT } from "../i18n";
import { AgentOutput, isAgentRun } from "./AgentSteps";

// 回放带着终端渲染库，点了才下载。
const Replay = lazy(() => import("./Replay"));

function summary(r: Req): string {
  return r.kind === "file.write" ? t("写入 {path}", { path: r.file?.path ?? "" }) : r.kind === "command" ? r.targets[0]?.command ?? "" : r.kind === "plan" ? ts(r.intent) : ts(r.targets[0]?.command);
}

function hostsLabel(r: Req): string {
  const n = r.targets.length;
  return n === 1 ? r.targets[0].host : t("{host} 等 {n} 台", { host: r.targets[0].host, n });
}

/** back：点开后批准完回到这个列表（审批页用：批完一个接着批下一个）。 */
function RequestTable({ rows, back }: { rows: Req[]; back?: boolean }) {
  const t = useT();
  const nav = useNavigate();
  return (
    <div className="table-wrap">
      <table className={"table req-table" + (back ? " full" : "")}>
        <thead>
          <tr><th style={{ width: 64 }}>{t("等级")}</th><th>{t("操作@@请求")}</th><th style={{ width: "16%" }}>{t("目标")}</th><th className="hide-sm" style={{ width: "13%" }}>{t("发起人")}</th><th className="req-state">{t("状态")}</th><th style={{ width: 112 }}>{t("时间")}</th></tr>
        </thead>
        <tbody>
          {rows.map((r) => (
            <tr key={r.id} className="click" onClick={() => nav(`/requests/${r.id}`, back ? { state: backAfterApproval } : undefined)}>
              <td><LevelBadge level={r.level} /></td>
              <td className="req-action">
                {/* 有意图（应用安装、主机维护、AI 写的说明……）就只显示意图，具体命令点进去看；
                    没写意图的（手敲的命令）命令本身就是内容。 */}
                {r.intent
                  ? <><div className="ellipsis">{ts(r.intent)}</div>{r.kind === "file.write" && r.file?.path && <div className="muted ellipsis" style={{ fontSize: 12 }}>{r.file.path}</div>}</>
                  : <div className="ellipsis">{summary(r)}</div>}
              </td>
              <td className="dim req-hosts"><div className="ellipsis" title={[...new Set(r.targets.map((x) => x.host))].join(", ")}>{hostsLabel(r)}</div></td>
              <td className="hide-sm dim">{ts(r.actor.name)}</td>
              <td><StateBadge state={r.state} /></td>
              <td className="muted" style={{ whiteSpace: "nowrap" }} title={clock(r.createdAt)}>{ago(r.createdAt)}</td>
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  );
}

/**
 * 返回刚才的页面。很多操作（装应用、放行端口、改站点）提交后会跳到请求页等批准；
 * 批准完要能一步回到原来那一页接着做事。是从站内别的页面跳过来的才显示（直接打开链接时没有“刚才”）。
 */
function BackButton({ primary }: { primary?: boolean }) {
  const t = useT();
  const nav = useNavigate();
  const loc = useLocation();
  if (loc.key === "default") return null;
  if (primary) return <button className="btn primary sm" onClick={() => nav(-1)} title={t("回到提交这个操作之前的页面")}><ArrowLeft />{t("返回刚才的页面")}</button>;
  // 顶栏里跟面包屑并排：只放图标，文字在提示里。
  return <button className="btn ghost icon sm" onClick={() => nav(-1)} title={t("返回刚才的页面")} aria-label={t("返回刚才的页面")}><ArrowLeft /></button>;
}

export function Approvals() {
  const t = useT();
  const pending = useStore((s) => s.requests).filter((r) => r.state === "pending");
  // 请求列表还没读到时不说“没有”，也不报数量；实时推送先到的那几条照样列出来，不耽误批准。
  const loaded = useStore((s) => s.requestsLoaded);
  // 一次提交了好几个请求时会被带到这里（带了 backAfterApproval），这时才有“刚才的页面”；从导航栏点进来的没有。
  const sent = !!(useLocation().state as { back?: boolean } | null)?.back;
  return (
    <>
      <div className="topbar">{sent && <BackButton />}<h1>{t("审批")}</h1>{loaded && <span className="muted num">{t("{n} 个等待中", { n: pending.length })}</span>}</div>
      <div className="content">
        <div className="page">
          <p className="lede">{t("这里是所有等待人来决定的操作。批准的是你看到的那一份内容：命令或文件变了，批准自动作废。")}</p>
          <div className="card">
            {pending.length === 0 && !loaded ? <div className="empty">{t("加载中…")}</div> : pending.length === 0
              ? <Empty icon={<ShieldCheck />} title={t("没有等待批准的操作")}>{t("只读操作会自动执行；变更和高危操作会出现在这里。")}</Empty>
              : <RequestTable rows={pending} back />}
          </div>
        </div>
      </div>
    </>
  );
}

// label 是中文原文，显示时再翻译。
const filters: { key: string; label: string; match: (r: Req) => boolean }[] = [
  { key: "all", label: "全部", match: () => true },
  { key: "running", label: "进行中", match: (r) => r.state === "running" || r.state === "pending" },
  { key: "failed", label: "失败", match: (r) => r.state === "failed" },
  { key: "blocked", label: "被拒绝", match: (r) => r.state === "rejected" || r.state === "denied" },
];

export function ActivityPage() {
  const t = useT();
  const requests = useStore((s) => s.requests);
  const loaded = useStore((s) => s.requestsLoaded);
  const [filter, setFilter] = useState("all");
  const rows = requests.filter(filters.find((f) => f.key === filter)!.match);
  return (
    <>
      <div className="topbar"><h1>{t("活动")}</h1>{loaded && <span className="muted num">{t("最近 {n} 个请求", { n: requests.length })}</span>}</div>
      <div className="content">
        <div className="page">
          <div className="card">
            <div className="card-head">
              <div className="row" role="group" aria-label={t("按状态筛选")}>
                {filters.map((f) => <button key={f.key} className={"tag" + (filter === f.key ? " on" : "")} onClick={() => setFilter(f.key)}>{t(f.label)}</button>)}
              </div>
            </div>
            {rows.length > 0 ? <RequestTable rows={rows} /> : loaded ? <Empty icon={<Activity />} title={t("没有记录")} /> : <div className="empty">{t("加载中…")}</div>}
          </div>
        </div>
      </div>
    </>
  );
}

// ---------- 请求详情 ----------

function distinctFindings(targets: Target[]): Finding[] {
  const seen = new Set<string>();
  return targets.flatMap((tg) => tg.findings).filter((f) => {
    if (f.level === "L0") return false;
    const k = f.level + f.reason + f.command;
    if (seen.has(k)) return false;
    seen.add(k);
    return true;
  }).sort((a, b) => b.level.localeCompare(a.level));
}

export function RequestDetail() {
  const t = useT();
  const { id = "" } = useParams();
  const live = useStore((s) => s.requests.find((r) => r.id === id));
  const [full, setFull] = useState<Req | null>(null);
  const [missing, setMissing] = useState(false);
  const [selected, setSelected] = useState("");
  const [contentOpen, setContentOpen] = useState<boolean | null>(null);
  const [sp] = useSearchParams();
  const [replay, setReplay] = useState(sp.get("replay") === "1");

  const loc = useLocation();
  // 完整内容（含输出和文件）取一次；之后的状态变化来自实时事件。
  const liveState = live?.state;
  useEffect(() => {
    let on = true;
    api.request(id).then((r) => { if (on) { setFull(r); seedOutput(r); upsertRequest(r); } })
      .catch((e) => { if (on && e instanceof ApiError && e.status === 404) setMissing(true); });
    return () => { on = false; };
  }, [id, liveState]);

  const r: Req | null = useMemo(() => {
    if (!full) return null;
    if (!live) return full;
    return { ...full, ...live, file: full.file, targets: live.targets.map((tg, i) => ({ ...full.targets[i], ...tg, output: full.targets[i]?.output ?? "" })) };
  }, [full, live]);

  if (missing) return <><div className="topbar"><h1>{t("请求不存在")}</h1></div><div className="content"><Empty icon={<TriangleAlert />} title={t("找不到这个请求")} /></div></>;
  if (!r) return <div className="topbar"><h1>{t("加载中…")}</h1></div>;

  const plan = r.kind === "plan";
  // 分步请求里同一台主机会出现多次：按“主机 + 第几步”认，回滚中的那一步优先显示。
  const current = r.targets.find((tg) => targetKey(tg) === selected) ?? r.targets.find((tg) => tg.undoState === "running") ?? r.targets.find((tg) => tg.state === "running" || tg.state === "failed" || tg.state === "error") ?? r.targets[0];
  const hostNames = [...new Set(r.targets.map((tg) => tg.host))];
  const undone = r.targets.filter((tg) => tg.undoState).length;
  const commands = new Map<string, string[]>();
  for (const tg of r.targets) commands.set(tg.command, [...(commands.get(tg.command) ?? []), tg.host]);
  const findings = distinctFindings(r.targets);
  const started = r.state !== "pending" && r.state !== "rejected" && r.state !== "denied" && r.state !== "expired";
  const finished = r.state !== "pending" && r.state !== "running";
  const actorKinds: Record<string, string> = { human: t("人"), ai: "AI", token: t("API 令牌"), plugin: t("插件"), system: t("系统") };

  // 已经开始执行的请求，大家关心的是进度和结果：实际命令收起来放到下面，要核对时再点开。
  // 还没批准时它是要核对的内容，默认展开、放在最上面。
  const showContent = contentOpen ?? !started;
  const contentCard = (
              <div className="card">
                <div className="card-head">
                  <button className="card-toggle" aria-expanded={showContent} onClick={() => setContentOpen(!showContent)} title={showContent ? t("收起") : t("展开")}>
                    {showContent ? <ChevronDown /> : <ChevronRight />}<h2>{r.kind === "file.write" ? t("文件改动") : r.kind === "terminal" ? t("操作@@请求") : plan ? t("步骤") : t("实际命令")}</h2>
                  </button>
                  <span className="muted">{r.kind === "file.write" ? r.file?.path : r.kind === "terminal" ? "" : plan ? t("按顺序执行；有一步失败，就把已经做了的按相反的顺序回滚") : t("渲染之后、将在主机上运行的内容")}</span></div>
                {showContent && (
                <div className="card-body col" style={{ gap: 12 }}>
                  {r.kind === "file.write" && r.file ? (
                    <Diff oldText={r.file.oldExists ? b64text(r.file.old) : ""} newText={b64text(r.file.content)} isNew={!r.file.oldExists} />
                  ) : plan ? (
                    <ol className="plan-steps">
                      {r.targets.map((tg) => (
                        <li key={targetKey(tg)}>
                          <details>
                            <summary>
                              <span className="plan-no num">{tg.step}</span>
                              <span className="grow">{ts(tg.title)}</span>
                              <span className="tag mono">{tg.host}</span>
                              <LevelBadge level={tg.level} />
                            </summary>
                            <pre className="code"><span className="prompt">$ </span>{tg.command}</pre>
                            {tg.undo && <><div className="muted" style={{ fontSize: 12, margin: "8px 0 4px" }}>{t("回滚命令（这一步或后面的步骤失败时执行）")}</div><pre className="code"><span className="prompt">$ </span>{tg.undo}</pre></>}
                            {tg.stdinFrom ? <div className="hint" style={{ marginTop: 6 }}>{t("标准输入：第 {n} 步的输出。", { n: tg.stdinFrom })}</div> : null}
                            {tg.input && <div className="hint" style={{ marginTop: 6 }}>{t("标准输入：")}{t("{n} 条应用密钥（{names}），写成主机上只有本人可读的环境文件", { n: tg.input.env?.length ?? 0, names: tg.input.env?.map((e) => e.env).join(t("、")) ?? "" })}{t("。值由塔台在执行时直接送过去，不出现在命令行、请求和审计里。")}</div>}
                            {tg.timeoutSec ? <div className="hint" style={{ marginTop: 6 }}>{t("这一步最长等 {n} 分钟。", { n: Math.round(tg.timeoutSec / 60) })}</div> : null}
                          </details>
                        </li>
                      ))}
                    </ol>
                  ) : (
                    [...commands.entries()].map(([cmd, hs]) => (
                      <div key={cmd}>
                        {commands.size > 1 && <div className="muted" style={{ fontSize: 12, marginBottom: 4 }}>{hs.join(t("、"))}</div>}
                        <pre className="code"><span className="prompt">$ </span>{r.kind === "command" ? cmd : ts(cmd)}</pre>
                      </div>
                    ))
                  )}
                  {r.oneTime && (
                    <div className="note">
                      <KeyRound />
                      <span>{r.oneTime === "key" ? t("接入新主机：用提交时当场填的私钥登录这一次。") : t("接入新主机：用提交时当场填的密码登录这一次。")}{t("它只在面板内存里，这个请求一结束（执行完、拒绝或过期）就丢掉，不出现在请求和审计里。")}</span>
                    </div>
                  )}
                  {r.input && (
                    <div className="note">
                      <KeyRound />
                      <span>
                        {t("标准输入：")}{r.input.kind === "envfile" ? <>{t("{n} 条应用密钥（{names}），写成主机上只有本人可读的环境文件", { n: r.input.env?.length ?? 0, names: r.input.env?.map((e) => e.env).join(t("、")) ?? "" })} <span className="mono">{r.input.label}</span>{t("。值由塔台在执行时直接送过去，不出现在命令行、请求和审计里。")}</>
                          : r.input.kind === "secret" ? <>{t("凭据「{label}」。它由塔台在执行时直接送给命令，不出现在命令行、请求和审计里。", { label: r.input.label ?? "" })}</>
                          : <>{t("上传的文件")} <b>{r.input.label}</b>{t("（{size}，SHA-256", { size: bytes(r.input.size ?? 0) })} <span className="mono">{r.input.sha256?.slice(0, 16)}…</span>{t("）。")}</>}
                      </span>
                    </div>
                  )}
                  <div className="row wrap" style={{ gap: 4 }}>
                    <span className="muted" style={{ fontSize: 12 }}>{t("目标 {n} 台：", { n: hostNames.length })}</span>
                    {/* 从 Aleph、通知点进来的人看到的是别名：跟在真名后面，认得出是同一台。 */}
                    {hostNames.map((h) => r.targets.find((x) => x.host === h)!).map((tg) => (
                      <Link key={tg.host} to={`/hosts/${encodeURIComponent(tg.host)}`} className="tag mono host-tag" title={tg.sensitivity === "high" ? t("高敏感主机") : undefined}>
                        {tg.sensitivity === "high" && <ShieldAlert size={11} style={{ color: "var(--serious)" }} />}{tg.host}<AliasOf host={tg.host} />
                      </Link>
                    ))}
                  </div>
                </div>
                )}
              </div>
  );

  return (
    <>
      <div className="topbar">
        <BackButton />
        <Link to="/activity" className="crumb">{t("活动")}</Link>
        <ChevronRight size={14} className="crumb-sep" />
        <h1 className="mono">{r.id}</h1>
        <LevelBadge level={r.level} label />
        <StateBadge state={r.state} />
        <span className="grow" />
        {finished && canRerun(r) && <Link className="btn" to="/run" state={rerunState(r)} title={t("把同一条命令和主机带到执行页，重新判级、重新提交")}><RotateCw /><span className="hide-sm">{t("再执行一次")}</span></Link>}
        {r.state === "running" && <button className="btn danger" onClick={() => api.cancel(r.id).catch(fail)}><Square />{t("停止")}</button>}
      </div>
      <div className="content">
        <div className="page">
          {r.state === "pending" && <ApprovalCard r={r} />}
          {r.state === "rejected" && (
            <div className="card rejected">
              <div className="card-head"><ShieldX size={16} style={{ color: "var(--crit)" }} /><h2>{t("内核拒绝了这个操作")}</h2></div>
              <div className="card-body dim">{t("它被判为 L3（禁止）。没有任何角色或入口能放行；这次尝试已经写入审计{ref}。", { ref: r.auditSeq ? t("（#{seq}）", { seq: r.auditSeq }) : "" })}</div>
            </div>
          )}
          {r.state === "denied" && (
            <div className="note"><Ban /><span>{r.denyReason ? t("{who} 拒绝了这个操作：{reason}", { who: r.deniedBy ?? "", reason: r.denyReason }) : t("{who} 拒绝了这个操作。", { who: r.deniedBy ?? "" })}</span></div>
          )}

          <div className="split">
            <div className="col" style={{ gap: 16 }}>
              {/* 迁移：两台主机之间正在发生什么，放在最上面。 */}
              {plan && started && r.snippet?.startsWith("app-migrate:") && <MigrateProgress r={r} />}
              {/* 安装进度同样放在最上面。 */}
              {r.kind !== "terminal" && started && /^app(-config|-sso)?:/.test(r.snippet ?? "") && <InstallProgress id={r.id} target={current} />}
              {!started && contentCard}

              {r.kind === "terminal" && started && (
                <div className="card">
                  <div className="card-head"><h2>{t("终端会话")}</h2></div>
                  <div className="card-body col" style={{ gap: 12 }}>
                    {!r.terminal ? <span className="dim">{t("已确认，等待连接（两分钟内不连就作废）。到")} <Link to={`/hosts/${r.targets[0].host}/terminal`} style={{ color: "var(--accent)" }}>{t("主机的终端页")}</Link>{t(" 重新打开。")}</span> : (
                      <>
                        <dl className="kv">
                          <dt>{t("主机")}</dt><dd><span className="host-names"><span className="mono">{r.targets[0].host}</span><AliasOf host={r.targets[0].host} /></span></dd>
                          <dt>{t("开始")}</dt><dd className="mono">{clock(r.terminal.attachedAt)}</dd>
                          <dt>{t("结束")}</dt><dd className="mono">{r.terminal.closedAt ? clock(r.terminal.closedAt) : t("进行中")}</dd>
                          <dt>{t("输出量")}</dt><dd>{bytes(r.terminal.bytes)}{r.terminal.truncated ? t("（录像达到上限，后面的没有录）") : ""}</dd>
                        </dl>
                        {r.targets[0].error && <div className="note crit"><TriangleAlert /><span>{ts(r.targets[0].error)}</span></div>}
                        {r.terminal.closedAt && (replay
                          ? <Suspense fallback={<div className="replay-poster" />}><Replay id={r.id} /></Suspense>
                          : <button type="button" className="replay-poster" onClick={() => setReplay(true)}><span className="go"><Play /></span>{t("回放这次会话")}</button>)}
                        {r.terminal.closedAt && (
                          <div className="row wrap" style={{ gap: 12 }}>
                            <a className="btn" href={`/api/v1/terminal/${r.id}/recording`}><Download />{t("下载录像")}</a>
                            <span className="hint grow">{t("键盘输入不单独录制（它可能含口令），回显会出现在输出里。下载下来的文件是 asciicast 格式。")}</span>
                          </div>
                        )}
                      </>
                    )}
                  </div>
                </div>
              )}
              {/* 执行完了：给一个明显的入口回到提交之前的页面。 */}
              {(r.state === "done" || r.state === "failed") && loc.key !== "default" && (
                <div className={"note " + (r.state === "done" ? "ok" : "warn")}>{r.state === "done" ? <Check /> : <TriangleAlert />}
                  <span className="grow">{r.state === "done" ? t("执行完成。") : plan ? t("有一步没有成功，已经做了的步骤按相反的顺序回滚了，结果在下面。") : t("执行结束，有失败的主机，结果在下面。")}</span>
                  <BackButton primary />
                </div>
              )}
              {/* 应用装好了：别让人去主机上翻日志找地址和密码，直接带到上手指南。 */}
              {r.snippet?.startsWith("app:") && r.targets.some((tg) => tg.state === "ok") && (
                <div className="note ok"><Rocket /><span>
                  {t("应用已经装好。访问地址、初始账号和接下来几步在上手指南里：")}
                  {r.targets.filter((tg) => tg.state === "ok").map((tg) => (
                    <Link key={tg.host} style={{ marginRight: 10 }} to={`/apps?tab=installed&host=${encodeURIComponent(tg.host)}&app=${encodeURIComponent(r.snippet!.slice(4).split("@")[0])}`}>{tg.host}</Link>
                  ))}
                </span></div>
              )}
              {r.kind !== "terminal" && started && (
                <div className={"card" + (r.state === "running" ? " is-running" : "")}>
                  <div className="card-head">
                    <h2>{t("执行@@请求")}</h2>
                    <span className="muted num">{plan ? t("{ok} / {n} 步完成", { ok: r.targets.filter((tg) => tg.state === "ok").length, n: r.targets.length }) : t("{ok} / {n} 成功", { ok: r.targets.filter((tg) => tg.state === "ok").length, n: r.targets.length })}</span>
                    {plan && undone > 0 && <span className="badge warn"><Undo2 />{t("已回滚 {n} 步", { n: undone })}</span>}
                  </div>
                  <div className={r.targets.length > 1 ? "split even" : ""} style={{ gap: 0 }}>
                    {r.targets.length > 1 && (
                      <div style={{ borderRight: "1px solid var(--border)" }}>
                        {r.targets.map((tg) => (
                          <div key={targetKey(tg)} className={"host-row" + (targetKey(tg) === targetKey(current) ? " active" : "")} onClick={() => setSelected(targetKey(tg))}>
                            <TargetIcon state={tg.state} />
                            {plan ? <span className="ellipsis" title={tg.host}>{tg.step}. {ts(tg.title)}{tg.undoState && <span className="muted">{" · "}{tg.undoState === "running" ? t("回滚中") : tg.undoState === "ok" ? t("已回滚") : t("回滚失败")}</span>}</span> : <span className="host-names"><span className="mono ellipsis">{tg.host}</span><AliasOf host={tg.host} /></span>}
                            <span className="muted" style={{ fontSize: 12 }}>{tg.state === "ok" || tg.state === "failed" ? duration(tg.startedAt, tg.endedAt) : t(targetText[tg.state])}</span>
                          </div>
                        ))}
                      </div>
                    )}
                    <div className="card-body col" style={{ gap: 10, minWidth: 0 }}>
                      <div className="row wrap">
                        <TargetIcon state={current.state} />
                        {plan && <b>{current.step}. {ts(current.title)}</b>}
                        <span className="host-names"><b className="mono">{current.host}</b><AliasOf host={current.host} /></span>
                        <span className="dim">{t(targetText[current.state])}</span>
                        {current.endedAt && <span className="muted">{duration(current.startedAt, current.endedAt)}</span>}
                        <span className="grow" />
                        {current.auditSeq ? <Link to="/audit" className="muted" style={{ fontSize: 12 }}>{t("审计 #{seq}", { seq: current.auditSeq })}</Link> : null}
                      </div>
                      {current.error && <div className="note crit"><TriangleAlert /><span>{ts(current.error)}</span></div>}
                      {r.kind === "file.write"
                        ? current.state === "ok" && <div className="note ok"><Check /><span>{current.backup ? <>{t("已写入。旧内容备份在塔台数据目录：")}<span className="mono">{current.backup}</span></> : t("已写入。这是一个新文件，没有旧内容需要备份。")}</span></div>
                        : isAgentRun(r.snippet)
                          ? <AgentOutput key={targetKey(current)} request={r.id} target={current} raw={<Output id={r.id} target={current} />} />
                          : <Output key={targetKey(current)} id={r.id} target={current} />}
                      {needsRoot(current) && <RootHint r={r} target={current} />}
                      {current.undoState && (
                        <>
                          <div className="row wrap" style={{ marginTop: 4 }}>
                            <Undo2 size={15} />
                            <b>{t("回滚")}</b>
                            <span className="dim">{current.undoState === "running" ? t("执行中") : current.undoState === "ok" ? t("已回滚") : t("回滚没有成功，要到主机上手动收拾")}</span>
                          </div>
                          {current.undoError && <div className="note crit"><TriangleAlert /><span>{ts(current.undoError)}</span></div>}
                          <Output key={targetKey(current) + "!undo"} id={r.id} target={current} undo />
                        </>
                      )}
                    </div>
                  </div>
                </div>
              )}
              {started && contentCard}
            </div>

            <div className="col" style={{ gap: 16 }}>
              <div className="card">
                <div className="card-head"><h2>{t("判级")}</h2></div>
                <div className="card-body">
                  <div className="row" style={{ marginBottom: findings.length ? 8 : 0 }}>
                    <LevelBadge level={r.level} label /><span className="dim">{t(levelMeta[r.level].desc)}</span>
                  </div>
                  {findings.map((f, i) => (
                    <div key={i} className="finding">
                      <LevelBadge level={f.level} />
                      <div><div className="why">{ts(f.reason)}</div>{f.command && <div className="what">{ts(f.command)}</div>}</div>
                    </div>
                  ))}
                </div>
              </div>
              <div className="card">
                <div className="card-head"><h2>{t("详情")}</h2></div>
                <div className="card-body">
                  <dl className="kv">
                    {(r.state !== "pending" || !r.intent) && <><dt>{t("意图")}</dt><dd>{ts(r.intent) || <span className="muted">{t("未填写")}</span>}</dd></>}
                    <dt>{t("发起人")}</dt><dd>{ts(r.actor.name)} <span className="muted">· {actorKinds[r.actor.kind] ?? r.actor.kind} · {r.actor.entry}</span></dd>
                    {r.snippet && <><dt>Snippet</dt><dd className="mono">{r.snippet}</dd></>}
                    <dt>{t("目标")}</dt><dd>{t("{n} 台主机", { n: hostNames.length })}</dd>
                    {plan && <><dt>{t("策略")}</dt><dd>{t("{n} 步按顺序执行，失败就回滚", { n: r.targets.length })}</dd></>}
                    {!plan && r.targets.length > 1 && <><dt>{t("策略")}</dt><dd>{[r.strategy.canary && t("先预演一台"), r.strategy.stopOnError && t("遇错停止"), r.targets.some((tg) => tg.sensitivity === "high") ? t("逐台滚动（含高敏感主机，排最后）") : t("并发 {n}", { n: r.strategy.concurrency || 10 })].filter(Boolean).join(" · ")}</dd></>}
                    <dt>{t("提交@@时间")}</dt><dd>{clock(r.createdAt)}</dd>
                    {r.approvals?.map((a, i) => <FragmentRow key={i} k={t("批准")} v={a.tiers ? policyLine(t, a.tiers, clock(a.at)) : a.prior ? t("按定时任务的预先批准 · {at} · {by} 于 {when} 批准了这份内容", { at: clock(a.at), by: a.prior.by, when: clock(a.prior.at) }) : `${a.by} · ${clock(a.at)}${a.reauth ? " · " + t("已二次验证") : a.devBypass ? " · " + t("开发模式，未经二次验证") : ""}`} />)}
                    {r.finishedAt && <><dt>{t("结束")}</dt><dd>{clock(r.finishedAt)}</dd></>}
                    <dt>{t("内容摘要")}</dt><dd className="mono muted" title={r.digest}>{r.digest.slice(0, 16)}…</dd>
                  </dl>
                </div>
              </div>
            </div>
          </div>
        </div>
      </div>
    </>
  );
}

function FragmentRow({ k, v }: { k: string; v: string }) {
  return <><dt>{k}</dt><dd>{v}</dd></>;
}

// 应用安装的进度：从 docker compose、npm 的输出里看走到了哪一步。只是把输出换个更直观的样子，
// 每一步都带文字；判断不出来时就停在“准备”，不猜。
const installSteps = [
  { key: "prepare", label: "准备" },
  { key: "pull", label: "下载" },
  { key: "create", label: "创建" },
  { key: "start", label: "启动" },
  { key: "done", label: "完成" },
] as const;

function installStage(text: string): { step: number; pulled: number; layers: number } {
  let step = 0;
  if (/Pulling|Pull complete|Downloading|Extracting|Pulled|npm (http|warn|notice)|added \d+ packages|node-v\d/i.test(text)) step = 1;
  if (/\b(Creating|Created)\b/.test(text)) step = 2;
  if (/\b(Starting|Started|Running|Healthy)\b/.test(text)) step = 3;
  // 镜像层：出现过的层数和已经完成的层数（只在下载这一步有意义）。
  const ids = new Set<string>(), done = new Set<string>();
  for (const m of text.matchAll(/^\s*([0-9a-f]{12}):? (.*)$/gm)) {
    ids.add(m[1]);
    if (/Pull complete|Already exists/.test(m[2])) done.add(m[1]);
  }
  return { step, pulled: done.size, layers: ids.size };
}

function InstallProgress({ id, target }: { id: string; target: Target }) {
  const t = useT();
  const streamed = useOutput(id, targetKey(target));
  const text = streamed ?? target.output ?? "";
  const failed = target.state === "failed" || target.state === "error";
  const finished = target.state === "ok";
  const waiting = !finished && !failed && target.state !== "running";
  const st = useMemo(() => installStage(text), [text]);
  const last = installSteps.length - 1;
  const step = finished ? last : st.step;
  const pct = finished ? 100 : (step / last) * 100 + (step === 1 && st.layers > 0 ? (st.pulled / st.layers) * (100 / last) * 0.9 : 0);
  return (
    <div className={"card install-prog" + (failed ? " failed" : finished ? " finished" : waiting ? " waiting" : " running")} role="group" aria-label={t("安装进度")}>
      <div className="install-track" aria-hidden>
        <div className="install-fill" style={{ width: pct + "%" }} />
        <div className="install-rider" style={{ left: pct + "%" }}>{finished ? <Check /> : failed ? <TriangleAlert /> : <Rocket />}</div>
      </div>
      <ol className="install-steps">
        {installSteps.map((s, i) => (
          <li key={s.key} className={i < step || finished ? "past" : i === step ? "now" : ""} aria-current={i === step ? "step" : undefined}>
            <span className="install-dot" />
            <span>{t(s.label)}{i === 1 && step === 1 && st.layers > 0 ? " " + st.pulled + "/" + st.layers : ""}</span>
          </li>
        ))}
      </ol>
      <div className="install-say" aria-live="polite">
        <b className="mono">{target.host}</b>{" "}
        {failed ? t("安装没有成功，停在“{step}”这一步，原因看下面的输出。", { step: t(installSteps[step].label) })
          : finished ? t("装好了。")
          : waiting ? t("排队中，轮到这台主机就开始。")
          : step === 1 ? (st.layers > 0 ? t("正在下载镜像，已完成 {a} / {b} 层。", { a: st.pulled, b: st.layers }) : t("正在下载，网络慢的时候要等一会儿。"))
          : step === 2 ? t("正在创建容器、网络和数据卷。")
          : step === 3 ? t("正在启动。")
          : t("正在准备目录和配置文件。")}
      </div>
    </div>
  );
}

function Output({ id, target, undo }: { id: string; target: Target; undo?: boolean }) {
  const t = useT();
  const streamed = useOutput(id, targetKey(target) + (undo ? "!undo" : ""));
  const text = streamed ?? (undo ? target.undoOutput ?? "" : target.output);
  const ref = useRef<HTMLPreElement>(null);
  const stick = useRef(true);
  useEffect(() => {
    const el = ref.current;
    if (el && stick.current) el.scrollTop = el.scrollHeight;
  }, [text]);
  return (
    <>
      <pre ref={ref} className="term" data-empty={t("（没有输出）")} tabIndex={0} aria-label={t("{host} 的输出", { host: target.host })}
        onScroll={(e) => { const el = e.currentTarget; stick.current = el.scrollHeight - el.scrollTop - el.clientHeight < 24; }}>{text}</pre>
      {!undo && target.truncated && <div className="muted" style={{ fontSize: 12 }}>{t("输出超过上限，只保留了开头和结尾。")}</div>}
    </>
  );
}

/** 按档位放行的批准记录：“策略 · 时间 · web-1：自动（谁 于 何时 设定）”。 */
function policyLine(t: ReturnType<typeof useT>, tiers: Record<string, HostTier>, at: string) {
  const parts = Object.keys(tiers).sort().map((h) => {
    const x = tiers[h];
    const who = x.source === "default" ? t("默认档位") : x.by ? t("{by} 于 {at} 设定", { by: x.by, at: clock(x.at!) }) : "";
    return `${h}：${t(tierNames[x.tier])}${who ? `（${who}）` : ""}`;
  });
  return `${t("按主机的档位（策略批准）")} · ${at} · ${parts.join("；")}`;
}

export function ApprovalCard({ r, title, lead }: { r: Req; title?: string; lead?: React.ReactNode }) {
  const t = useT();
  const boot = useStore((s) => s.boot)!;
  const paused = useStore((s) => s.paused);
  const [typed, setTyped] = useState("");
  const [busy, setBusy] = useState(false);
  const [denying, setDenying] = useState(false);
  const [reason, setReason] = useState("");
  const l2 = r.level === "L2" || r.level === "L3"; // L3 和 L2 一样要当场验证、手动输入确认（只有所有者能批）
  const l3 = r.level === "L3";
  const confirmOK = !l2 || typed.trim() === r.confirm;
  const hostCount = new Set(r.targets.map((tg) => tg.host)).size;
  const [, tick] = useState(0);
  useEffect(() => { const timer = setInterval(() => tick((n) => n + 1), 15000); return () => clearInterval(timer); }, []);
  // 从别的页面提交过来的（带了 backAfterApproval）：批准或拒绝之后回到那一页，结果在那一页上看。
  const nav = useNavigate();
  const loc = useLocation();
  const goBack = r.kind !== "terminal" && loc.key !== "default" && !!(loc.state as { back?: boolean } | null)?.back;
  const minsLeft = r.expiresAt ? Math.max(0, Math.ceil((Date.parse(r.expiresAt) - Date.now()) / 60000)) : null;

  const approve = async () => {
    setBusy(true);
    try {
      // 高危操作：当场用 Passkey 或动态码验证身份。开发模式的令牌会话由服务端按开发模式处理。
      if (l2 && !boot.devSession) await verify({ l2: true });
      upsertRequest(await api.approve(r.id, r.digest, typed));
      if (r.kind !== "terminal") toast(goBack ? t("已批准，开始执行。进度和结果在“活动”里也能看到") : t("已批准，开始执行"));
      if (goBack) nav(-1);
    } catch (e) { fail(e); } finally { setBusy(false); }
  };
  const deny = async () => {
    setBusy(true);
    try {
      upsertRequest(await api.deny(r.id, reason));
      setDenying(false);
      if (goBack) { toast(t("已拒绝")); nav(-1); }
    } catch (e) { fail(e); } finally { setBusy(false); }
  };

  return (
    <div className={"card approval" + (l2 ? " l2" : "")}>
      <div className="card-head">
        <ShieldCheck size={16} style={{ color: l2 ? "var(--serious)" : "var(--warn)" }} />
        <h2>{title ?? t("等待批准")}</h2>
        {!title && <span className="dim">{l3 ? t("{name} 请求在 {n} 台主机上执行最危险的操作（L3），只有所有者能批准", { name: ts(r.actor.name), n: hostCount }) : l2 ? t("{name} 请求在 {n} 台主机上执行高危操作", { name: ts(r.actor.name), n: hostCount }) : t("{name} 请求在 {n} 台主机上执行变更操作", { name: ts(r.actor.name), n: hostCount })}</span>}
        <span className="grow" />
        {minsLeft !== null && <span className="muted">{t("{n} 分钟后过期", { n: minsLeft })}</span>}
      </div>
      <div className="card-body col" style={{ gap: 14 }}>
        {/* 命令可能很长（例如从接入的应用改智能体），先说清楚是要做什么；下面“详情”里这时就不重复写。 */}
        {!title && r.intent && <div className="approval-why"><small>{t("意图")}</small><span>{ts(r.intent)}</span></div>}
        <div className="dim">{lead ?? (r.kind === "file.write" ? t("请先核对下面的文件改动、目标主机和判定理由。批准绑定到这份内容的摘要。") : r.kind === "plan" ? t("请先核对下面的每一步、它的回滚命令、目标主机和判定理由。批准一次，全部步骤按顺序执行；批准绑定到这份内容的摘要。") : t("请先核对下面的实际命令、目标主机和判定理由。批准绑定到这份内容的摘要。"))}</div>
        {l2 && (
          <div className="field" style={{ maxWidth: 420 }}>
            <label htmlFor="confirm">
              {hostCount === 1 ? <>{t("输入主机名")} <b className="mono">{r.confirm}</b>{t(" 确认")}</> : <>{t("输入主机数量")} <b className="mono">{r.confirm}</b>{t(" 确认")}</>}
            </label>
            <input id="confirm" className="input mono" value={typed} onChange={(e) => setTyped(e.target.value)} autoComplete="off" spellCheck={false} />
            <span className="hint">{boot.devSession ? t("开发模式会话：跳过身份验证。") : t("批准时要用 Passkey 或动态码验证身份。")}</span>
          </div>
        )}
        <div className="row">
          <button className={"btn lg " + (l2 ? "danger-solid" : "primary")} disabled={busy || paused || !confirmOK} onClick={approve}>
            {l2 ? <Fingerprint /> : <Check />}{r.kind === "terminal" ? t("确认并打开终端") : l2 ? t("验证身份并批准") : t("批准并执行")}
          </button>
          <button className="btn lg" disabled={busy} onClick={() => setDenying(true)}><Ban />{r.kind === "terminal" ? t("取消") : t("拒绝")}</button>
          {paused && <span className="muted">{t("执行已暂停，暂时不能批准。")}</span>}
        </div>
      </div>
      {denying && (
        <Modal title={t("拒绝这个操作")} onClose={() => setDenying(false)}
          footer={<><button className="btn" onClick={() => setDenying(false)}>{t("取消")}</button><button className="btn danger" disabled={busy} onClick={deny}>{t("确认拒绝")}</button></>}>
          <div className="field">
            <label htmlFor="reason">{t("理由（可选，会写进审计，也会反馈给发起人）")}</label>
            <textarea id="reason" className="textarea" rows={3} value={reason} onChange={(e) => setReason(e.target.value)} autoFocus />
          </div>
        </Modal>
      )}
    </div>
  );
}

// ---------- 行级 diff ----------

// gap 行的 text 是略过的行数，显示时再拼成文字。
type DiffLine = { kind: "add" | "del" | "ctx" | "gap"; text: string };

function lineDiff(a: string[], b: string[]): DiffLine[] {
  const n = a.length, m = b.length;
  if (n * m > 4_000_000) return [...a.map((x) => ({ kind: "del" as const, text: x })), ...b.map((x) => ({ kind: "add" as const, text: x }))];
  const w = m + 1;
  const dp = new Uint32Array((n + 1) * w);
  for (let i = n - 1; i >= 0; i--) for (let j = m - 1; j >= 0; j--) dp[i * w + j] = a[i] === b[j] ? dp[(i + 1) * w + j + 1] + 1 : Math.max(dp[(i + 1) * w + j], dp[i * w + j + 1]);
  const out: DiffLine[] = [];
  let i = 0, j = 0;
  while (i < n && j < m) {
    if (a[i] === b[j]) { out.push({ kind: "ctx", text: a[i] }); i++; j++; }
    else if (dp[(i + 1) * w + j] >= dp[i * w + j + 1]) out.push({ kind: "del", text: a[i++] });
    else out.push({ kind: "add", text: b[j++] });
  }
  while (i < n) out.push({ kind: "del", text: a[i++] });
  while (j < m) out.push({ kind: "add", text: b[j++] });
  return out;
}

function Diff({ oldText, newText, isNew }: { oldText: string; newText: string; isNew: boolean }) {
  const t = useT();
  const lines = useMemo(() => {
    const split = (s: string) => (s === "" ? [] : s.replace(/\n$/, "").split("\n"));
    const all = lineDiff(split(oldText), split(newText));
    // 只保留改动附近 3 行上下文。
    const keep = new Array(all.length).fill(false);
    all.forEach((l, i) => { if (l.kind !== "ctx") for (let k = Math.max(0, i - 3); k <= Math.min(all.length - 1, i + 3); k++) keep[k] = true; });
    const out: DiffLine[] = [];
    let skipped = 0;
    all.forEach((l, i) => {
      if (keep[i]) { if (skipped) { out.push({ kind: "gap", text: String(skipped) }); skipped = 0; } out.push(l); }
      else skipped++;
    });
    if (skipped && out.length) out.push({ kind: "gap", text: String(skipped) });
    return out;
  }, [oldText, newText]);
  const adds = lines.filter((l) => l.kind === "add").length, dels = lines.filter((l) => l.kind === "del").length;
  return (
    <>
      <div className="row muted" style={{ fontSize: 12 }}>
        {isNew ? t("新文件") : t("相对当前内容")} · <span style={{ color: "var(--ok)" }}>{t("+{n} 行", { n: adds })}</span> <span style={{ color: "var(--crit)" }}>{t("−{n} 行", { n: dels })}</span>
      </div>
      {lines.length === 0 ? <div className="note"><TriangleAlert /><span>{t("内容没有变化。")}</span></div> : (
        <div className="diff" role="img" aria-label={t("改动：新增 {adds} 行，删除 {dels} 行", { adds, dels })}>
          {lines.map((l, i) => <div key={i} className={l.kind}>{l.kind === "add" ? "+ " : l.kind === "del" ? "− " : l.kind === "gap" ? "" : "  "}{l.kind === "gap" ? t("… {n} 行未改动 …", { n: l.text }) : l.text}</div>)}
        </div>
      )}
    </>
  );
}

/** 认出“账号权限不够”的失败：命令没有用 sudo，输出里说要 root 或没有权限。给 AI 的结果里也是这样认的（internal/gateway/mcp.go）。 */
const needsRoot = (x: Target) => x.state === "failed" && !x.command.includes("sudo") &&
  /operation not permitted|permission denied|must be (?:run as )?root|are you root|requires root|superuser/i.test(x.output ?? "");

/** 权限不够时说清楚是怎么回事；一条简单的命令直接给一个加好 sudo 的重试按钮。 */
function RootHint({ r, target }: { r: Req; target: Target }) {
  const t = useT();
  const simple = canRerun(r) && /^[\w./-]+(\s|$)/.test(target.command) && !/^(cd|if|for|while|export|source|echo|test)\b/.test(target.command) && !/[;&\n]|\|\|/.test(target.command.replace(/\d?>&\d/g, ""));
  return (
    <div className="note warn root-hint"><ShieldAlert />
      <span className="grow">{t("连 {host} 用的是普通账号，这条命令要 root 才行。主机本身没有问题。", { host: target.host })}{" "}{r.level === "L0" && t("命令只是查看，什么都没有改动。")}</span>
      {simple && <Link className="btn sm" to="/run" state={{ ...rerunState(r), hosts: [target.host], strategy: undefined, command: "sudo -n " + target.command }}>{t("用 sudo 再试")}</Link>}
    </div>
  );
}
