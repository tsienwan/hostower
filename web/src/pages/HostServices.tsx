// 主机详情的“服务”：systemd 服务的状态、占用和最近的日志，以及启动、停止、重启、开机启动开关。
// 列表和日志是只读查询；每个操作都生成一个请求，照常判级和审批。
import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { useNavigate } from "react-router-dom";
import { CircleAlert, FileText, Play, Power, RefreshCw, RotateCw, Search, Settings2, Square, TriangleAlert } from "lucide-react";
import { api, type HostService, type HostServiceAction, type HostServiceDetail, type HostServices } from "../api";
import { askConfirm } from "../dialogs";
import { cached, remember } from "../cache";
import { fail, onHost, useRequestFinished } from "../store";
import { formatStamp, ts, useT } from "../i18n";
import { afterSubmit } from "../quick";
import { Empty, Modal, Pager, SortTh, ago, bytes, usePaged, useSort } from "../ui";

type T = ReturnType<typeof useT>;
type Filter = "all" | "failed" | "running";

const bad = (s: HostService) => s.state === "failed" || s.state === "restarting";
const shortName = (unit: string) => unit.replace(/\.service$/, "");

function StateBadge({ s }: { s: HostService }) {
  const t = useT();
  switch (s.state) {
    case "failed": return <span className="badge crit"><CircleAlert />{t("失败")}</span>;
    case "restarting": return <span className="badge crit" title={t("启动后又退出了，systemd 正在反复重试")}><CircleAlert />{t("反复重启")}</span>;
    case "running": return <span className="badge ok">{t("运行中")}</span>;
    case "starting": return <span className="badge warn">{t("正在启动")}</span>;
    case "stopping": return <span className="badge warn">{t("正在停止")}</span>;
    case "exited": return <span className="badge neutral" title={t("这种服务跑完就结束，不是出错")}>{t("已跑完")}</span>;
    default: return <span className="badge neutral">{t("已停止")}</span>;
  }
}

function bootText(t: T, s: HostService): string {
  return s.boot === "on" ? t("开机启动") : s.boot === "off" ? t("不自动启动") : s.boot === "masked" ? t("已屏蔽") : t("按需启动");
}
const bootHint = (t: T, s: HostService) => s.boot === "masked" ? t("被 systemctl mask 屏蔽，启动不了") : s.by ? t("由 {unit} 带起", { unit: s.by }) : s.boot === "static" ? t("没有开机启动这一项，由别的服务、定时器或套接字带起") : undefined;

/** 停掉、重启这个服务会有什么后果；没有特别的就返回空。 */
function guardText(t: T, guard: string | undefined, panelInDocker: boolean): string {
  switch (guard) {
    case "panel": return t("这是 Hostower 自己的服务。重启时面板会断开几秒；停掉以后面板打不开，要到主机上手动启动。关掉开机启动的话，主机重启后面板不会自己起来。");
    case "ssh": return t("这是连上主机的入口。停掉以后新的 SSH 连接都进不来，面板经 SSH 管理它时也会连不上，只能从服务商的控制台恢复。重启不会断开已有的连接，但配置写错时会起不来。");
    case "network": return t("这个服务管着主机的网络。停掉或重启可能让主机断网，再也连不上，只能从服务商的控制台恢复。");
    case "tunnel": return t("这是内网或隧道服务。停掉以后经它的连接都会断；面板或你自己要是经它连这台主机，就再也连不上了。");
    case "firewall": return t("这个服务管着防火墙或封禁。停掉以后规则可能不再生效，原来挡住的端口和来源会放开。");
    case "docker": return panelInDocker
      ? t("停掉以后这台主机上的容器会全部停止，包括面板自己：面板会打不开，要到主机上手动启动。重启时容器也会中断一会儿。")
      : t("停掉以后这台主机上的容器会全部停止；重启时容器也会中断一会儿。");
    case "proxy": return t("面板可能是经它对外访问的。停掉以后网页会打不开，要到主机上手动启动。");
    case "base": return t("这是系统的基础服务。停掉或重启以后，登录和服务管理都可能出问题，一般不用动它。");
  }
  return "";
}

const actionLabel: Record<HostServiceAction, string> = { start: "启动", stop: "停止", restart: "重启", enable: "打开开机启动", disable: "关掉开机启动" };

export function ServicesPanel({ host, online }: { host: string; online: boolean }) {
  const t = useT();
  const nav = useNavigate();
  const [data, setData] = useState<HostServices | null>(() => cached<HostServices>("services:" + host) ?? null);
  const [err, setErr] = useState("");
  const [loading, setLoading] = useState(false);
  const [filter, setFilter] = useState<Filter>("all");
  const [query, setQuery] = useState("");
  const [open, setOpen] = useState("");
  // 操作执行完让打开着的详情也刷新。
  const [tick, setTick] = useState(0);
  const load = useCallback(() => {
    if (!online) return;
    setLoading(true);
    api.hostServices(host).then((r) => { setData(remember("services:" + host, r)); setErr(""); }).catch((e) => setErr(e instanceof Error ? e.message : String(e))).finally(() => setLoading(false));
  }, [host, online]);
  useEffect(load, [load]);
  // 有的服务启动成功、过一两秒才退出：执行完先看一次，隔几秒再看一次。
  const later = useRef<ReturnType<typeof setTimeout>>(undefined);
  useEffect(() => () => clearTimeout(later.current), []);
  useRequestFinished(() => {
    const again = () => { load(); setTick((n) => n + 1); };
    again();
    clearTimeout(later.current);
    later.current = setTimeout(again, 4000);
  }, onHost(host));

  const all = data?.list.services ?? [];
  const canRun = !!data && (data.list.root || data.list.sudo);
  const nBad = all.filter(bad).length, nRun = all.filter((s) => s.state === "running").length;
  const shown = useMemo(() => {
    const q = query.trim().toLowerCase();
    return all.filter((s) => filter === "all" || (filter === "failed" ? bad(s) : s.state === "running"))
      .filter((s) => !q || s.unit.toLowerCase().includes(q) || (s.description ?? "").toLowerCase().includes(q));
  }, [all, filter, query]);
  // 不点表头时用服务端给的先后：失败的最前，然后是运行中的。
  const sorter = useSort(shown, { name: (s) => s.unit.toLowerCase(), memory: (s) => s.memory, since: (s) => s.since });
  const paged = usePaged(sorter.sorted, 20);

  const act = async (s: HostService, action: HostServiceAction) => {
    const why = action === "start" || action === "enable" ? "" : guardText(t, s.guard, !!data?.panelInDocker);
    if (why && !await askConfirm(why, { title: t("{action} {name}", { action: t(actionLabel[action]), name: shortName(s.unit) }), confirmLabel: t("我知道后果，提交") })) return;
    try { await afterSubmit(nav, [await api.hostServiceAction(host, s.unit, action)]); } catch (e) { fail(e); }
  };

  if (!online) return <div className="card"><Empty icon={<Settings2 />} title={t("主机离线，看不了服务")} /></div>;
  if (err && !data) return <div className="note crit"><TriangleAlert /><span>{ts(err)}</span></div>;
  if (!data) return <div className="card"><div className="empty">{t("加载中…")}</div></div>;
  if (!data.list.systemd) return (
    <div className="card"><Empty icon={<Settings2 />} title={t("这台主机没有用 systemd")}>
      {data.list.init ? t("它的启动程序是 {init}。这里只认 systemd 的服务，别的要到终端里看。", { init: data.list.init }) : t("这里只认 systemd 的服务，别的要到终端里看。")}
    </Empty></div>
  );

  const tabs: { key: Filter; label: string; n: number }[] = [
    { key: "all", label: t("全部"), n: all.length }, { key: "failed", label: t("失败"), n: nBad }, { key: "running", label: t("运行中"), n: nRun },
  ];
  return (
    <div className="card">
      <div className="card-head wrap">
        <h2>{t("系统服务")}</h2>
        <div className="row wrap" role="group" aria-label={t("按状态筛选")} style={{ gap: 4 }}>
          {tabs.map((x) => <button key={x.key} className={"tag" + (filter === x.key ? " on" : x.key === "failed" && x.n ? " crit" : "")} aria-pressed={filter === x.key} onClick={() => { setFilter(x.key); paged.setPage(0); }}>{x.label}<span className="num" style={{ marginLeft: 6, opacity: 0.7 }}>{x.n}</span></button>)}
        </div>
        <span className="grow" />
        <div className="search" style={{ width: 240, maxWidth: "100%" }}>
          <Search />
          <input className="input" placeholder={t("搜索名称或说明")} value={query} onChange={(e) => { setQuery(e.target.value); paged.setPage(0); }} aria-label={t("搜索服务")} />
        </div>
        <button className="btn ghost icon sm" onClick={load} disabled={loading} title={t("刷新")} aria-label={t("刷新")}><RefreshCw className={loading ? "spin" : ""} /></button>
      </div>
      {shown.length === 0 ? <Empty icon={<Search />} title={filter === "failed" && !query ? t("没有失败的服务") : t("没有匹配的服务")} /> : (
        <div className="table-wrap">
          <table className="table svc-table">
            <thead><tr>
              <SortTh s={sorter} k="name">{t("服务@@页签")}</SortTh><SortTh s={sorter} k="since" desc>{t("状态")}</SortTh><th className="hide-sm">{t("开机时")}</th>
              <SortTh s={sorter} k="memory" desc className="hide-sm">{t("内存")}</SortTh><th className="act">{t("操作")}</th>
            </tr></thead>
            <tbody>
              {paged.rows.map((s) => {
                const up = s.state === "running" || s.state === "starting" || s.state === "restarting";
                return (
                  <tr key={s.unit}>
                    <td><div className="cell-2">
                      <button className="link-btn mono ellipsis" title={t("查看 {name} 的占用和日志", { name: shortName(s.unit) })} onClick={() => setOpen(s.unit)}>{shortName(s.unit)}</button>
                      {s.description && <small className="ellipsis" title={s.description}>{s.description}</small>}
                    </div></td>
                    <td><div className="cell-2 svc-state"><span><StateBadge s={s} /></span>{s.since ? <small title={formatStamp(s.since * 1000)}>{ago(s.since * 1000)}</small> : null}</div></td>
                    <td className="hide-sm" title={bootHint(t, s)}>{s.boot === "on" ? bootText(t, s) : <span className="muted">{bootText(t, s)}</span>}</td>
                    <td className="hide-sm num">{s.memory ? bytes(s.memory) : <span className="muted">—</span>}</td>
                    <td className="act"><div className="row act-row">
                      <button className="btn ghost icon sm hide-sm" title={t("看日志（只读）")} aria-label={t("看日志")} onClick={() => setOpen(s.unit)}><FileText /></button>
                      {canRun && (up
                        ? <button className="btn ghost icon sm" title={t("停止")} aria-label={t("停止")} onClick={() => act(s, "stop")}><Square /></button>
                        : s.boot !== "masked" && <button className="btn ghost icon sm" title={t("启动")} aria-label={t("启动")} onClick={() => act(s, "start")}><Play /></button>)}
                      {canRun && s.boot !== "masked" && <button className="btn ghost icon sm" title={t("重启")} aria-label={t("重启")} onClick={() => act(s, "restart")}><RotateCw /></button>}
                    </div></td>
                  </tr>
                );
              })}
            </tbody>
          </table>
          <Pager p={paged} />
        </div>
      )}
      {!canRun && <div className="card-body"><span className="hint">{t("登录账号不是 root、也不能免密 sudo：只能看，启动和停止做不了，日志也可能不全。")}</span></div>}
      {open && <ServiceDialog host={host} unit={open} tick={tick} canRun={canRun} panelInDocker={data.panelInDocker} onAct={act} onClose={() => setOpen("")} />}
    </div>
  );
}

/** 日志每行开头的时间换成“设置”里选的时区；别的原样显示。 */
const localTimes = (log: string) => log.replace(/^(\d{4}-\d\d-\d\dT\d\d:\d\d:\d\d)([+-]\d\d):?(\d\d)/gm, (all, at, h, m) => { const d = Date.parse(`${at}${h}:${m}`); return Number.isNaN(d) ? all : formatStamp(d); });

/** systemd 给的失败原因，说成人话。 */
function reason(t: T, d: HostServiceDetail): string {
  switch (d.result) {
    case "exit-code": return t("程序退出，退出码 {code}", { code: d.exitCode ?? 0 });
    case "signal": case "core-dump": return t("程序被信号结束或崩溃了");
    case "timeout": return t("启动或停止超时");
    case "oom-kill": return t("内存不够，被系统结束");
    case "start-limit-hit": return t("短时间里启动太多次，systemd 不再重试");
    case "watchdog": return t("没有按时报告自己还活着");
    case undefined: case "": case "success": return "";
  }
  return d.result;
}

function ServiceDialog({ host, unit, tick, canRun, panelInDocker, onAct, onClose }: {
  host: string; unit: string; tick: number; canRun: boolean; panelInDocker: boolean; onAct: (s: HostService, a: HostServiceAction) => void; onClose: () => void;
}) {
  const t = useT();
  const [d, setD] = useState<HostServiceDetail | null>(null);
  const [err, setErr] = useState("");
  const load = useCallback(() => { api.hostService(host, unit).then((r) => { setD(r); setErr(""); }).catch((e) => setErr(e instanceof Error ? e.message : String(e))); }, [host, unit]);
  useEffect(load, [load, tick]);
  // 日志从最新的看起：打开和刷新后滚到最下面。
  const log = useRef<HTMLPreElement>(null);
  useEffect(() => { if (log.current) log.current.scrollTop = log.current.scrollHeight; }, [d]);
  const up = d && (d.state === "running" || d.state === "starting" || d.state === "restarting");
  const why = d ? reason(t, d) : "";
  const guard = d ? guardText(t, d.guard, panelInDocker) : "";
  return (
    <Modal wide title={shortName(unit)} onClose={onClose}
      footer={<button className="btn" onClick={onClose}>{t("关闭")}</button>}>
      {err && <div className="note crit"><TriangleAlert /><span>{ts(err)}</span></div>}
      {!d && !err && <div className="empty sm">{t("加载中…")}</div>}
      {d && <>
        <section className="dsec">
          <dl className="kv">
            {d.description && <><dt>{t("说明")}</dt><dd>{d.description}</dd></>}
            <dt>{t("状态")}</dt>
            <dd className="row wrap" style={{ gap: 8 }}><StateBadge s={d} />{why && <span>{why}</span>}{d.since ? <span className="muted" title={formatStamp(d.since * 1000)}>{ago(d.since * 1000)}</span> : null}{d.restarts ? <span className="muted">{t("自动重启过 {n} 次", { n: d.restarts })}</span> : null}</dd>
            <dt>{t("开机时")}</dt><dd>{bootText(t, d)}{bootHint(t, d) && <span className="muted">　{bootHint(t, d)}</span>}</dd>
            {d.pid ? <><dt>{t("占用")}</dt><dd className="num">{[d.memory ? t("内存 {n}", { n: bytes(d.memory) }) : "", t("累计 CPU {n} 秒", { n: (d.cpuSec ?? 0).toFixed((d.cpuSec ?? 0) < 10 ? 1 : 0) }), d.tasks ? t("{n} 个线程", { n: d.tasks }) : "", "PID " + d.pid].filter(Boolean).join(" · ")}</dd></> : null}
            {d.path && <><dt>{t("单元文件")}</dt><dd className="mono">{d.path}</dd></>}
          </dl>
          {canRun && (up || d.boot !== "masked") && <div className="row wrap" style={{ gap: 8 }}>
            {up ? <button className="btn sm" onClick={() => onAct(d, "stop")}><Square />{t("停止")}</button> : <button className="btn sm" onClick={() => onAct(d, "start")}><Play />{t("启动")}</button>}
            {d.boot !== "masked" && <button className="btn sm" onClick={() => onAct(d, "restart")}><RotateCw />{t("重启")}</button>}
            {(d.boot === "on" || d.boot === "off") && <button className="btn sm" onClick={() => onAct(d, d.boot === "on" ? "disable" : "enable")}><Power />{t(actionLabel[d.boot === "on" ? "disable" : "enable"])}</button>}
          </div>}
          {guard && <div className="note"><TriangleAlert /><span>{guard}</span></div>}
        </section>
        <section className="dsec">
          <h3>{t("最近的日志")}<span className="grow" /><button className="btn ghost icon sm" onClick={load} title={t("刷新")} aria-label={t("刷新")}><RefreshCw /></button></h3>
          <pre ref={log} className="term svc-log" data-empty={t("没有日志")}>{localTimes(d.logs)}</pre>
          <span className="hint">{t("最多 200 行，看起来像凭据的内容已经遮掉")}</span>
        </section>
      </>}
    </Modal>
  );
}
