// “已安装”这一栏：各主机上的实例、启停更新卸载、自动更新，以及容器页也用的卸载和配置对话框。
import { useCallback, useEffect, useMemo, useState, type ReactNode } from "react";
import { Link, useNavigate, useSearchParams } from "react-router-dom";
import { ArrowRightLeft, ArrowUpCircle, Bot, Box, Brain, DatabaseBackup, Eye, Package, Play, RefreshCw, RotateCw, Search, ExternalLink, Globe, KeyRound, Link2, Loader, Plug, Rocket, Settings2, ShieldCheck, Square, Trash2, TriangleAlert } from "lucide-react";
import { api, isCliApp, type Req, type AIConfig, type AppAutoOptions, type AppAutoStatus, type AppActionName, type AppBackupBrief, type AppInstalled, type AppItem, type AppPlanResult, type BackupRef, type ChatPeer, type HostApps, type Preview } from "../api";
import { fail, toast, useRequestFinished, useStore } from "../store";
import { Empty, Modal, ago, stamp } from "../ui";
import { VerifyCancelled, withVerify } from "../verify";
import { PreviewPanel } from "../shared";
import { AppBackupDialog } from "./AppBackup";
import { BackupCopies } from "./AppBackupCopy";
import { AppMigrateDialog } from "./AppMigrate";
import { AppAutoAccess, AppAutoReviews } from "./AppAuto";
import { AppUpdateDialog, appVersions } from "./AppUpdate";
import { AppExposeDialog } from "./AppExpose";
import { cached, remember, useCached } from "../cache";
import { ts, useT } from "../i18n";
import { AppGuideDialog, guideUrl } from "./AppGuide";
import { AppPanelDialog, panelEntry, panelLink, panelSite, usePanelSites } from "./AppPanel";
import { SSODialog } from "./SSO";
import { AppSiteDialog } from "./NetSite";
import { AppMCPDialog } from "./AppMCP";
import { ProwlarrLinks } from "./AppProwlarr";
import { AppAlephResources } from "./AppAlephResources";
import { AssistantBinding } from "./AppAssistantBinding";
import { AdapterLinks, AdapterSettings } from "./AppSearchAdapter";
import { resourcePeers, validAdapterURL } from "./AppResourceKeys";
import { AppMemoryDialog } from "./AppMemory";
import { MoreMenu } from "../controls";
import { askConfirm } from "../dialogs";
import { afterSubmit } from "../quick";
import { useCaps } from "./ModelPick";
import { FallbackBody, FallbackList, NoChain, refs } from "./Fallback";
import { AIConfigForm, AppIcon, ParamInput, SecretField, paramShown, usedValues } from "./AppShared";

// ---------- 已安装 ----------

/** 还在等批准或正在执行的更新请求涉及哪些实例（主机/实例 → 请求）。
 * 按请求的说明认：服务器写的是“更新应用实例 a → 1.2.3、b → 2.0（2 台主机），…”。 */
function updatingKeys(reqs: Req[]): Map<string, Req> {
  const out = new Map<string, Req>();
  for (const r of reqs) {
    if ((r.state !== "pending" && r.state !== "running") || !r.intent.startsWith("更新应用实例 ")) continue;
    const names = r.intent.slice("更新应用实例 ".length).split(/（|，/)[0].split("、").map((n) => n.split(" → ")[0]);
    for (const tg of r.targets) for (const n of names) if (n) out.set(tg.host + "/" + n, r);
  }
  return out;
}

const actionLabel: Record<AppActionName, string> = { start: "启动", stop: "停止", restart: "重启", update: "更新", uninstall: "卸载", purge: "卸载并删除数据" };

export function Installed({ byName, catalogReady }: { byName: Map<string, AppItem>; /** 应用目录有结果了没有（读不到也算）：图标和名字都从它来。 */ catalogReady: boolean }) {
  const t = useT();
  const nav = useNavigate();
  const hosts = useStore((s) => s.hosts);
  const hostsLoaded = useStore((s) => s.hostsLoaded);
  const reqs = useStore((s) => s.requests);
  const owner = useStore((s) => s.boot?.user?.role === "owner");
  const updating = updatingKeys(reqs);
  // 正在提交：防止连点提交出重复的请求。
  const [submitting, setSubmitting] = useState(false);
  const [data, setData] = useState<HostApps[] | null>(() => cached<HostApps[]>("apps:installed") ?? null);
  const [loading, setLoading] = useState(false);
  const [err, setErr] = useState("");
  // 这次进来重新读到了没有：没读到之前表格还是上次的，会提交请求的按钮先禁用，免得按旧状态再更新一遍、停错。
  const [fresh, setFresh] = useState(false);
  const auto = useAppAuto();
  const [sel, setSel] = useState<string[]>([]);
  const [confirm, setConfirm] = useState<{ action: AppActionName; keys: string[] } | null>(null);
  const [configuring, setConfiguring] = useState<{ host: string; instance: string; ai?: boolean; title?: string } | null>(null); // title 是点的那一项的叫法
  const [sso, setSSO] = useState<{ host: string; instance: string; ai?: boolean } | null>(null);
  const [guiding, setGuiding] = useState<string | null>(null);
  const [paneling, setPaneling] = useState<string | null>(null);
  const [siting, setSiting] = useState<{ host: string; port: number } | null>(null);
  const [migrating, setMigrating] = useState<string | null>(null);
  const [backing, setBacking] = useState<string | null>(null);
  const [exposing, setExposing] = useState<string | null>(null);
  const [mcping, setMcping] = useState<string | null>(null);
  const [searchSource, setSearchSource] = useState<string | null>(null);
  const [resourceBot, setResourceBot] = useState<string | null>(null);
  const [pairing, setPairing] = useState<string | null>(null);
  const [sp, setSp] = useSearchParams();
  const names = hosts.map((h) => h.name).join(",");

  const load = useCallback(() => {
    if (!names) return;
    setLoading(true);
    api.appsInstalledAll(names.split(",")).then((r) => { setData(remember("apps:installed", r)); setErr(""); setFresh(true); })
      .catch((e) => { setErr(e instanceof Error ? e.message : String(e)); fail(e); }).finally(() => setLoading(false));
  }, [names]);
  useEffect(() => { load(); }, [load]);
  // 批准后回到这一页：装好、更新完、卸载完就重新查一遍。
  useRequestFinished(load);

  const rows = (data ?? []).flatMap((h) => h.installed.map((x) => ({ ...x, host: h.host, key: h.host + "/" + x.instance })));
  const errors = (data ?? []).filter((h) => h.error);
  // 一个应用的哪些备份复制到了别的主机：备份名 → 主机。
  const copiesOf = (host: string, instance: string) => {
    const m = new Map<string, string[]>();
    for (const h of data ?? []) for (const c of h.copies ?? []) if (c.from === host && c.instance === instance) m.set(c.name, [...(m.get(c.name) ?? []), h.host]);
    return m;
  };
  // 自动更新的卡片、“有新版本”和连不上的主机都写在表格上面，图标和名字要等目录：都有结果了再一起画，
  // 表格不会被推下去，也不会先画一遍代号。
  const ready = catalogReady && auto.ready && (!!data || !!err || (hostsLoaded && hosts.length === 0));
  // 有面板、又没设过面板地址的实例：查它所在主机上的站点，有反向代理到应用端口的就让“打开面板”用站点地址。
  // 面板只在隧道地址上监听的实例，可能是经别的主机的域名公开的：那就把所有主机的站点都查一遍。
  const followRows = rows.filter((r) => panelEntry(r) && !r.panel);
  const sites = usePanelSites(followRows.some((r) => panelEntry(r)!.addr) ? hosts.map((h) => h.name) : [...new Set(followRows.map((r) => r.host))]);
  // 已经迁走的实例留在旧主机上只是备查：不再提示更新。
  const updates = rows.filter((r) => (r.update || r.rebuilt || r.newer) && !r.movedTo);
  // 已经提交了更新（等批准或正在执行）的实例不再重复提交。
  const todo = updates.filter((r) => !updating.has(r.key));
  // 要打开哪个实例的上手指南：地址里带着 ?host=…&app=…（从请求详情页跳过来，或者这一页上刚装好）。
  // 数据到了（装好后会重新查一遍）以后打开，只打开一次。
  const [want, setWant] = useState<{ host: string; app: string } | null>(null);
  const spHost = sp.get("host"), spApp = sp.get("app");
  useEffect(() => {
    if (!spHost || !spApp) return;
    setWant({ host: spHost, app: spApp });
    setSp({ tab: "installed" }, { replace: true });
  }, [spHost, spApp]); // eslint-disable-line react-hooks/exhaustive-deps
  useEffect(() => {
    if (!data || !want) return;
    const r = rows.find((x) => x.host === want.host && x.app === want.app && x.guide);
    if (r) { setGuiding(r.key); setWant(null); }
  }, [data, want]); // eslint-disable-line react-hooks/exhaustive-deps
  // 从快速跳转来的（?at=主机/实例）：滚到那一行并闪一下。
  const at = sp.get("at");
  const [flash, setFlash] = useState("");
  useEffect(() => {
    if (!at || !data || !ready) return;
    setFlash(at);
    setSp({ tab: "installed" }, { replace: true });
    requestAnimationFrame(() => document.querySelector(`tr[data-key="${CSS.escape(at)}"]`)?.scrollIntoView({ block: "center" }));
    const timer = setTimeout(() => setFlash(""), 2000);
    return () => clearTimeout(timer);
  }, [at, data, ready]); // eslint-disable-line react-hooks/exhaustive-deps
  // “记忆”开着哪一个写在地址里：去请求页看完进度，返回时还停在这里。
  const remembering = owner ? rows.find((r) => r.key === sp.get("memory") && r.memory && !r.movedTo) : undefined;
  const openMemory = (key: string) => setSp({ tab: "installed", memory: key });
  const closeMemory = useCallback(() => setSp({ tab: "installed" }, { replace: true }), [setSp]);
  const guided = rows.find((r) => r.key === guiding);
  const paneled = rows.find((r) => r.key === paneling && panelEntry(r));
  const toggle = (k: string) => setSel((s) => (s.includes(k) ? s.filter((x) => x !== k) : [...s, k]));
  const [updateKeys, setUpdateKeys] = useState<string[] | null>(null);

  const run = async (action: AppActionName, keys: string[], dropBackups = false) => {
    if (submitting) return;
    setSubmitting(true);
    const targets = keys.map((k) => { const [host, ...rest] = k.split("/"); return { host, instance: rest.join("/") }; });
    try {
      const r = await api.appAction({ action, targets, dropBackups });
      const reqs = Array.isArray(r.requests) ? r.requests : [];
      setSel([]);
      await afterSubmit(nav, reqs);
    } catch (e) { fail(e); } finally { setSubmitting(false); }
  };
  const ask = (action: AppActionName, keys: string[]) => {
    if (action === "update") {
      keys = keys.filter((k) => !updating.has(k));
      if (keys.length === 0) return;
      // 命令行工具没有数据、也没有旧镜像，没什么要选的，直接提交。
      if (rows.some((r) => keys.includes(r.key) && r.type === "compose")) setUpdateKeys(keys);
      else run(action, keys);
    } else if (action === "uninstall" || action === "purge") setConfirm({ action, keys });
    else if (action === "stop" && rows.some((r) => keys.includes(r.key) && r.memory)) {
      // 停掉长期记忆不像停别的应用那样只影响它自己：先说清楚。
      askConfirm(t("停掉以后，接着它的 Hermes 每句话会多等几秒，也想不起以前的事。要停很久的话，先到“记忆”里断开。"), { danger: false, confirmLabel: t("停止") }).then((ok) => { if (ok) run(action, keys); });
    } else run(action, keys);
  };
  const selRows = rows.filter((r) => sel.includes(r.key));
  const selCompose = selRows.every((r) => r.type === "compose");

  if (!ready) return <div className="card"><div className="empty">{t("加载中…")}</div></div>;
  return (
    <>
      <AutoUpdateCard {...auto} onChecked={load} rows={rows} installedFresh={fresh && !loading && !err} byName={byName} />
      {owner && <AppAutoReviews requests={reqs} />}
      {updates.length > 0 && (
        <div className="note app-update-notice">
          <ArrowUpCircle />
          <span>{t("{n} 个实例有新版本。", { n: updates.length })}</span>
          <button className="btn sm" disabled={submitting || !fresh || loading || todo.length === 0} onClick={() => ask("update", todo.map((r) => r.key))}>
            {todo.length === 0 ? <><Loader className="spin" />{t("更新中")}</> : t("全部更新")}
          </button>
          {[...new Set(updates.filter((r) => r.update).map((r) => byName.get(r.app)?.upgrade?.note).filter(Boolean))].map((n) => <span key={n} className="hint">{ts(n!)}</span>)}
        </div>
      )}
      {rows.filter((r) => r.blocked).map((r) => (
        <div key={r.key + "-blocked"} className="note warn"><TriangleAlert /><span>
          <b>{byName.get(r.app)?.title ?? r.app} · {r.instance} · {r.host}</b>{t("：有新大版本 {v}，但不能原地升级。", { v: r.blocked! })}{byName.get(r.app)?.upgrade?.note ? " " + ts(byName.get(r.app)!.upgrade!.note!) : ""}
        </span></div>
      ))}
      {errors.map((h) => <div key={h.host} className="note crit"><TriangleAlert /><span><span className="mono">{h.host}</span>{t("：")}{ts(h.error)}</span></div>)}
      <div className="card">
        <div className="card-head wrap">
          <h2>{t("已安装")}</h2>
          <span className="muted num">{data ? rows.length : "…"}</span>
          {/* 进来时没读到自动更新的状态的话，它的开关一直点不了：刷新时一起补读 */}
          <button className="btn ghost icon sm" onClick={() => { load(); if (!auto.fresh) auto.load(); }} disabled={loading} title={t("刷新")} aria-label={t("刷新")}><RefreshCw className={loading ? "spin" : ""} /></button>
          <span className="grow" />
          {sel.length > 0 && (
            <div className="row wrap" style={{ gap: 6 }}>
              <span className="muted">{t("已选 {n} 个", { n: sel.length })}</span>
              <button className="btn sm" onClick={() => ask("update", sel)} disabled={submitting || !fresh || !selRows.every((r) => r.known)}><ArrowUpCircle />{t("更新")}</button>
              {selCompose && <button className="btn sm" disabled={!fresh} onClick={() => run("start", sel)}><Play />{t("启动")}</button>}
              {selCompose && <button className="btn sm" disabled={!fresh} onClick={() => ask("stop", sel)}><Square />{t("停止")}</button>}
              <button className="btn sm" disabled={!fresh} onClick={() => ask("uninstall", sel)}><Trash2 />{t("卸载")}</button>
            </div>
          )}
        </div>
        {!data ? (err ? <div className="card-body"><div className="note crit"><TriangleAlert /><span>{ts(err)}</span></div></div>
            : <div className="empty">{hostsLoaded && hosts.length === 0 ? t("还没有主机") : t("加载中…")}</div>)
          : rows.length === 0 ? <Empty icon={<Package />} title={t("还没有通过应用市场安装的应用")}><button className="btn primary sm" onClick={() => setSp({ tab: "catalog" })}><Search />{t("应用目录")}</button></Empty>
          : (
            <div className="table-wrap">
              <table className="table app-table">
                <thead><tr>
                  <th style={{ width: 32 }}><input type="checkbox" aria-label={t("全选")} checked={sel.length === rows.length} onChange={(e) => setSel(e.target.checked ? rows.map((r) => r.key) : [])} /></th>
                  <th>{t("应用")}</th><th>{t("主机")}</th><th>{t("版本")}</th><th>{t("状态")}</th><th className="act" colSpan={6}>{t("操作")}</th>
                </tr></thead>
                <tbody>
                  {rows.map((r) => {
                    const app = byName.get(r.app);
                    const version = appVersions(r, t);
                    const running = r.containers.filter((c) => c.state === "running").length;
                    const keys = app?.ai?.vault ? t("配置访问令牌") : isCliApp(r.type) ? t("配置 API Key 和模型") : undefined;
                    return (
                      <tr key={r.key} data-key={r.key} className={flash === r.key ? "flash" : undefined}>
                        <td><input type="checkbox" aria-label={t("选择 {name}", { name: r.instance })} checked={sel.includes(r.key)} onChange={() => toggle(r.key)} /></td>
                        <td>
                          <div className="row" style={{ gap: 10 }}>
                            <AppIcon app={app} size={28} />
                            <div style={{ minWidth: 0 }}>
                              <div style={{ fontWeight: 560 }}>{ts(app?.title) || r.app}</div>
                              <div className="muted mono" style={{ fontSize: 12 }}>{r.instance}</div>
                              {owner && r.known && !r.movedTo && (r.app === "aleph" || r.app === "hermes-docker") &&
                                <button type="button" className="binding-entry" disabled={!fresh} onClick={() => setPairing(r.key)}>
                                  <Link2 />{r.binding ? t("已绑定") + " · " + (r.app === "aleph" ? "Hermes" : "Aleph")
                                    : r.app === "aleph" ? t("绑定 Hermes") : t("绑定 Aleph")}
                                </button>}
                              {r.backup && r.app !== "aleph-search" && <BackupBrief b={r.backup} onOpen={() => setBacking(r.key)} />}
                            </div>
                          </div>
                        </td>
                        <td className="mono" style={{ whiteSpace: "nowrap" }}>{r.host}</td>
                        <td>
                          <span className="mono app-version" title={version.manifest}>{version.current}</span>
                          {version.manifestOnly && <span className="muted mono app-manifest">{version.manifest}</span>}
                          {!r.imageVersion && r.tags && Object.keys(r.tags).length > 0 && <span className="muted mono" title={t("按上游的新版本换过镜像标签；目录收录更新的版本后会回到按目录更新。")}> · {Object.values(r.tags).join(", ")}</span>}
                          {updating.has(r.key) && <Link className="badge" style={{ marginLeft: 6 }} to={`/requests/${updating.get(r.key)!.id}`}>{updating.get(r.key)!.state === "running" ? <Loader className="spin" /> : <RotateCw />}{updating.get(r.key)!.state === "running" ? t("更新中") : t("等待批准")}</Link>}
                          {version.target && !r.movedTo && !updating.has(r.key) && <span className="badge accent app-version-update" title={r.update ? (app?.upgrade?.note ? ts(app.upgrade.note) : undefined) : t("上游在同一大版本里发布了新版本，目录还没收录：更新会换成新的镜像标签、按原来的设置重建容器，数据不动。")}><ArrowUpCircle />{t("可更新到 {v}", { v: version.target })}</span>}
                          {r.rebuilt && !r.newer && !r.movedTo && <span className="badge accent" style={{ marginLeft: 6 }} title={t("同一个镜像标签在仓库里有了新的构建（通常是小版本或安全修复），更新会重新拉取并重建容器。")}><ArrowUpCircle />{t("镜像有新构建")}</span>}
                          {r.upstream && <span className="badge neutral" style={{ marginLeft: 6 }} title={t("镜像仓库里已经有这个大版本，但目录还没收录：要先确认能不能原地升级，Hostower 不会自动换过去。")}>{t("上游有新大版本 {v}", { v: r.upstream })}</span>}
                          {r.blocked && <span className="badge warn" style={{ marginLeft: 6 }} title={app?.upgrade?.note ? ts(app.upgrade.note) : undefined}><TriangleAlert />{t("新大版本 {v} 要手动迁移", { v: r.blocked })}</span>}
                        </td>
                        <td>
                          {isCliApp(r.type) ? <span className="badge neutral">{t("命令行工具")}</span>
                            : r.containers.length === 0 ? <span className="badge warn">{t("没有容器")}</span>
                            : <span className={"badge " + (running === r.containers.length ? "ok" : running === 0 ? "neutral" : "warn")}>
                                {running === r.containers.length ? t("运行中") : running === 0 ? t("已停止") : t("{a}/{b} 运行中", { a: running, b: r.containers.length })}</span>}
                          {r.movedTo && <span className="badge neutral" style={{ marginLeft: 6 }} title={t("这个实例已经迁到 {host}：这里的不再启动、不再更新，数据原样留着。确认新主机上没问题以后，可以卸载并删除数据。", { host: r.movedTo })}><ArrowRightLeft />{t("已迁到 {host}", { host: r.movedTo })}</span>}
                          {r.containers[0]?.ports && <div className="muted mono app-ports" style={{ fontSize: 12, marginTop: 2 }}>{r.containers[0].ports}</div>}
                          {running > 0 && !panelEntry(r) && r.guide?.open.filter((o) => !o.local).slice(0, 1).map((o) => {
                            const url = guideUrl(hosts.find((h) => h.name === r.host), o);
                            return <a key={url} className="mono app-open" href={url} target="_blank" rel="noopener noreferrer"><ExternalLink />{t("打开")}</a>;
                          })}
                        </td>
                        {/* 操作分成固定的几格，每格一个单元格：每一行同一种按钮落在同一列，缺的那格留空。
                            常用的放外面（打开面板、上手指南、更新、启停、重启），其余收进“更多”菜单，菜单里每项都有文字。 */}
                        <td className="act-slot">
                          {(() => {
                            const pe = panelEntry(r);
                            if (!pe) return null;
                            const l = panelLink(hosts.find((h) => h.name === r.host), pe, r.panel, r.panel ? undefined : panelSite(sites, r.host, pe));
                            if (!l.url) return <button className="btn sm" disabled={!fresh} title={t("这个应用只在主机本机（127.0.0.1）监听：先设置面板地址（反向代理的域名或 SSH 隧道）")} aria-label={t("打开面板")} onClick={() => setPaneling(r.key)}><ExternalLink /><span className="act-label">{t("打开面板")}</span></button>;
                            return <a className={"btn sm" + (running > 0 ? "" : " disabled")} href={l.url} target="_blank" rel="noopener noreferrer"
                              title={running === 0 ? t("应用已停止") : l.ssh ? t("经由 SSH 隧道：先在自己电脑上运行 {cmd}", { cmd: l.ssh }) : l.url}
                              onClick={(e) => { if (running === 0) e.preventDefault(); }} aria-disabled={running === 0} aria-label={t("打开面板")}><ExternalLink /><span className="act-label">{t("打开面板")}</span></a>;
                          })()}
                        </td>
                        <td className="act-slot">
                          {r.guide && <button className="btn sm" title={t("上手指南：访问地址、初始账号、接下来几步")} aria-label={t("上手指南")} onClick={() => setGuiding(r.key)}><Rocket /><span className="act-label">{t("上手指南")}</span></button>}
                        </td>
                        <td className="act-slot act-opt">
                          {(r.update || r.rebuilt || r.newer) && !r.movedTo && !updating.has(r.key) && <button className="btn ghost icon sm act-update" disabled={submitting || !fresh} title={version.target ? t("更新到 {v}", { v: version.target }) : t("拉取新构建并重建容器")} aria-label={t("更新")} onClick={() => ask("update", [r.key])}><ArrowUpCircle /></button>}
                        </td>
                        <td className="act-slot act-opt">
                          {r.type === "compose" && !r.movedTo && (running > 0
                            ? <button className="btn ghost icon sm" disabled={!fresh} title={t("停止")} aria-label={t("停止")} onClick={() => ask("stop", [r.key])}><Square /></button>
                            : <button className="btn ghost icon sm" disabled={!fresh} title={t("启动")} aria-label={t("启动")} onClick={() => run("start", [r.key])}><Play /></button>)}
                        </td>
                        <td className="act-slot act-opt">
                          {r.type === "compose" && !r.movedTo && <button className="btn ghost icon sm" disabled={!fresh} title={t("重启")} aria-label={t("重启")} onClick={() => run("restart", [r.key])}><RotateCw /></button>}
                        </td>
                        <td className="act-slot act-last">
                          <MoreMenu label={t("更多操作")} items={[
                            (r.update || r.rebuilt || r.newer) && !r.movedTo && !updating.has(r.key) && { icon: <ArrowUpCircle />, label: t("更新"), narrow: true, disabled: !fresh, onClick: () => ask("update", [r.key]) },
                            r.type === "compose" && !r.movedTo && (running > 0
                              ? { icon: <Square />, label: t("停止"), narrow: true, disabled: !fresh, onClick: () => ask("stop", [r.key]) }
                              : { icon: <Play />, label: t("启动"), narrow: true, disabled: !fresh, onClick: () => run("start", [r.key]) }),
                            r.type === "compose" && !r.movedTo && { icon: <RotateCw />, label: t("重启"), narrow: true, disabled: !fresh, onClick: () => run("restart", [r.key]) },
                            panelEntry(r) && { icon: <Link2 />, label: t("面板地址"), title: t("面板地址：反向代理、SSH 隧道、改过的端口和路径"), disabled: !fresh, onClick: () => setPaneling(r.key) },
                            r.known && (r.app !== "aleph-search" || owner) && (r.type === "compose" || app?.ai) && { icon: <Settings2 />, label: keys ?? t("修改设置"), onClick: () => setConfiguring({ host: r.host, instance: r.instance, title: keys }) },
                            r.known && r.type === "compose" && app?.ai && { icon: <Bot />, label: t("配置 API Key 和模型"), onClick: () => setConfiguring({ host: r.host, instance: r.instance, ai: true, title: t("配置 API Key 和模型") }) },
                            r.known && app?.sso && { icon: <ShieldCheck />, label: t("统一登录"), title: t("统一登录：登录要求、Passkey、接入的应用"), onClick: () => setSSO({ host: r.host, instance: r.instance }) },
                            r.memory && !r.movedTo && owner && { icon: <Brain />, label: t("记忆"), title: t("记忆：加人，接上各自的 Hermes，看记了多少"), onClick: () => openMemory(r.key) },
                            r.known && app?.mcp && !r.movedTo && owner && { icon: <Plug />, label: t("连接到 Hostower"), title: t("连接到 Hostower：让它通过 MCP 查看主机、提交请求"), onClick: () => setMcping(r.key) },
                            owner && r.known && r.app === "prowlarr" && !r.movedTo && { icon: <Link2 />, label: t("资源关联"), disabled: !fresh, onClick: () => setSearchSource(r.key) },
                            owner && r.known && r.app === "aleph-search" && !r.movedTo && { icon: <Search />, label: t("接入 Hermes"), disabled: !fresh, onClick: () => setSearchSource(r.key) },
                            owner && r.known && r.app === "hermes-docker" && !r.movedTo && { icon: <Search />, label: t("接入 Aleph 资源"), disabled: !fresh, onClick: () => setResourceBot(r.key) },
                            r.known && app?.ai?.login && { icon: <KeyRound />, label: t("订阅登录"), onClick: () => nav(loginLink(r.host, r.app, r.instance)) },
                            r.type === "compose" && r.params?.port && !r.guide?.private && { icon: <Globe />, label: t("用域名访问（反向代理）"), onClick: () => setSiting({ host: r.host, port: Number(r.params!.port) }) },
                            r.known && r.type === "compose" && !r.movedTo && hosts.length > 1 && panelEntry(r) && !r.guide?.private && app?.params?.some((p) => p.type === "bind") && { icon: <Globe />, label: t("用另一台主机的域名公开"), onClick: () => setExposing(r.key) },
                            r.type === "compose" && r.app !== "aleph-search" && !r.movedTo && { icon: <DatabaseBackup />, label: t("备份和恢复"), onClick: () => setBacking(r.key) },
                            r.type === "compose" && r.app !== "aleph-search" && !r.movedTo && hosts.length > 1 && { icon: <ArrowRightLeft />, label: t("迁移到另一台主机"), onClick: () => setMigrating(r.key) },
                            r.type === "compose" && { icon: <Box />, label: t("在容器页查看"), onClick: () => nav(`/containers?host=${encodeURIComponent(r.host)}`) },
                            { icon: <Trash2 />, label: t("卸载"), danger: true, disabled: !fresh, onClick: () => ask("uninstall", [r.key]) },
                          ]} />
                        </td>
                      </tr>
                    );
                  })}
                </tbody>
              </table>
            </div>
          )}
      </div>
      {data && <BackupCopies data={data} byName={byName} />}
      {(() => {
        const r = rows.find((x) => x.key === pairing && x.known && !x.movedTo);
        return owner && r && (r.app === "aleph" || r.app === "hermes-docker")
          ? <AssistantBinding key={r.app + "/" + r.key} host={r.host} instance={r.instance} aleph={r.app === "aleph"} onClose={() => setPairing(null)} /> : null;
      })()}
      {configuring && <AppConfigureDialog host={configuring.host} instance={configuring.instance} ai={configuring.ai} title={configuring.title} onClose={() => setConfiguring(null)} />}
      {sso && <SSODialog host={sso.host} instance={sso.instance} onClose={() => setSSO(null)} />}
      {paneled && <AppPanelDialog row={paneled} title={ts(byName.get(paneled.app)?.title) || paneled.app} onClose={() => setPaneling(null)} onSaved={load} />}
      {(() => { const m = rows.find((r) => r.key === exposing); return m ? <AppExposeDialog host={m.host} instance={m.instance} title={ts(byName.get(m.app)?.title) || m.app} onClose={() => setExposing(null)} /> : null; })()}
      {(() => { const m = rows.find((r) => r.key === backing); return m ? <AppBackupDialog host={m.host} instance={m.instance} title={ts(byName.get(m.app)?.title) || m.app} copies={copiesOf(m.host, m.instance)} memory={m.memory} onClose={() => setBacking(null)} /> : null; })()}
      {(() => { const m = rows.find((r) => r.key === migrating); return m ? <AppMigrateDialog host={m.host} instance={m.instance} title={ts(byName.get(m.app)?.title) || m.app} memory={m.memory} bind={m.params?.bind} onClose={() => setMigrating(null)} /> : null; })()}
      {(() => { const m = rows.find((r) => r.key === mcping); return m ? <AppMCPDialog host={m.host} instance={m.instance} app={byName.get(m.app)} onClose={() => setMcping(null)} /> : null; })()}
      {(() => {
        const adapter = rows.find((r) => r.key === searchSource && r.app === "aleph-search" && r.known && !r.movedTo);
        if (owner && adapter) return <AdapterLinks key={adapter.key} source={adapter} hosts={data ?? []} onClose={() => setSearchSource(null)}
          onEdit={() => { setSearchSource(null); setConfiguring({ host: adapter.host, instance: adapter.instance }); }} />;
        const m = rows.find((r) => r.key === searchSource && r.app === "prowlarr" && r.known && !r.movedTo);
        return m && owner ? <ProwlarrLinks key={m.key} host={m.host} source={m} hosts={data ?? []}
          onClose={() => setSearchSource(null)} onEdit={() => { setSearchSource(null); setConfiguring({ host: m.host, instance: m.instance }); }} /> : null;
      })()}
      {(() => {
        const m = rows.find((r) => r.key === resourceBot);
        return m && owner ? <AppAlephResources host={m.host} instance={m.instance} adapters={resourcePeers(data ?? [], "aleph-search")}
          local={rows.filter((r) => r.host === m.host && r.app === "aleph" && !r.movedTo && r.containers.some((c) => c.state === "running")).map((r) => r.instance)} onClose={() => setResourceBot(null)} /> : null;
      })()}
      {siting && <AppSiteDialog host={siting.host} port={siting.port} onClose={() => setSiting(null)} />}
      {guided?.guide && <AppGuideDialog host={guided.host} instance={guided.instance} app={byName.get(guided.app)} guide={guided.guide} onMemory={guided.memory && !guided.movedTo && owner ? () => { setGuiding(null); openMemory(guided.key); } : undefined} onClose={() => setGuiding(null)} />}
      {remembering && <AppMemoryDialog key={remembering.key} host={remembering.host} instance={remembering.instance} title={ts(byName.get(remembering.app)?.title) || remembering.app} onClose={closeMemory} />}
      {updateKeys && <AppUpdateDialog rows={rows.filter((r) => updateKeys.includes(r.key)).map((r) => ({ ...r, title: ts(byName.get(r.app)?.title) || r.app }))} onClose={() => setUpdateKeys(null)} onSubmitted={() => setSel([])} />}
      {confirm && (
        <UninstallDialog count={confirm.keys.length} rows={rows.filter((r) => confirm.keys.includes(r.key))}
          onClose={() => setConfirm(null)} onSubmit={(purge, dropBackups) => { setConfirm(null); run(purge ? "purge" : "uninstall", confirm.keys, dropBackups); }} />
      )}
    </>
  );
}

/** 一行小字：上次备份是多久以前、有没有定时备份、没有备份、定时备份出了什么问题。点开就是“备份和恢复”。 */
function BackupBrief({ b, onOpen }: { b: AppBackupBrief; onOpen: () => void }) {
  const t = useT();
  const text = b.problem === "failed" ? t("定时备份失败了") : b.problem === "skipped" ? t("定时备份被跳过了") : b.problem === "late" ? t("很久没有新的备份")
    : b.at ? t("上次备份：{when}", { when: ago(b.at) }) : b.scheduled ? t("还没有备份") : t("没有备份");
  return (
    <button type="button" className={"bak-brief" + (b.problem ? " warn" : b.at ? "" : " none")} title={b.at ? t("上次备份：{when}", { when: stamp(b.at) }) : undefined} onClick={onOpen}>
      {b.problem ? <TriangleAlert /> : <DatabaseBackup />}<span>{text}{b.scheduled && !b.problem && <> · {t("定时@@备份")}</>}</span>
    </button>
  );
}

/** 卸载前问清楚要不要连数据、备份一起删，两样都默认留着。主机上有备份时才问备份。 */
function UninstallDialog({ count, rows, onClose, onSubmit }: { count: number; rows: AppInstalled[]; onClose: () => void; onSubmit: (purge: boolean, dropBackups: boolean) => void }) {
  const t = useT();
  const [purge, setPurge] = useState(false);
  const [drop, setDrop] = useState(false);
  const compose = rows.every((r) => r.type === "compose");
  const backups = compose ? rows.reduce((n, r) => n + (r.backups ?? 0), 0) : 0;
  const label = purge && drop ? t("卸载并删除数据和备份") : drop ? t("卸载并删除备份") : t(actionLabel[purge ? "purge" : "uninstall"]);
  return (
    <Modal title={t("卸载 {n} 个实例", { n: count })} onClose={onClose}
      footer={<><button className="btn" onClick={onClose}>{t("取消")}</button><button className={"btn " + (purge || drop ? "danger" : "primary")} onClick={() => onSubmit(purge, drop)}>{label}</button></>}>
      <p className="dim">{compose
        ? t("默认停掉并移除容器，数据目录留在主机上（~/.hostower/apps/<实例名>），以后用同样的实例名重新安装就能接着用。")
        : t("移除命令和 npm 包，工具自己的配置（比如家目录里的登录信息）不动。")}</p>
      {compose && <label className="check"><input type="checkbox" checked={purge} onChange={(e) => setPurge(e.target.checked)} />{t("连数据一起删除（不可恢复，是高危操作）")}</label>}
      {backups > 0 && (
        <div className="bak-opts">
          <label className="check"><input type="checkbox" checked={drop} onChange={(e) => setDrop(e.target.checked)} />{t("连备份一起删除（{n} 份，不可恢复，是高危操作）", { n: backups })}</label>
          <span className="hint">{t("不勾就留在主机上，以后用同样的实例名重新安装还能用它恢复。复制到别的主机的不受影响。")}</span>
        </div>
      )}
      {rows.some((r) => r.memory) && <div className="note warn"><TriangleAlert /><span>{t("接着它的 Hermes 会记不了东西，每句话还会多等几秒：先到“记忆”里断开。")}{purge && <b>{" "}{t("所有人的记忆会一起删掉。")}</b>}</span></div>}
      {rows.some((r) => r.backupSchedule) && <div className="note warn"><TriangleAlert /><span>{t("设过定时备份。卸载不会停掉它，到点还会运行，不要的话先到“定时”页停掉。")}</span></div>}
    </Modal>
  );
}

/** 自动更新的状态。ready：有东西可画，或者已经知道读不到；fresh：这次进来重新读到了，开关才能动（改选项是整份存回去的，不能拿旧的存）。 */
function useAppAuto() {
  const [st, setSt] = useCached<AppAutoStatus>("apps:auto");
  const [read, setRead] = useState<"" | "ok" | "err">("");
  const load = useCallback(() => {
    // 没有上次的可画时读不到就不显示这张卡片；画着上次的、开关又动不了，就要说一声为什么。
    api.appAuto().then((v) => { setSt(v); setRead("ok"); }).catch((e) => { setRead((r) => r || "err"); if (cached("apps:auto")) fail(e); });
  }, [setSt]);
  useEffect(load, [load]);
  useRequestFinished(load);
  return { st, setSt, load, fresh: read === "ok", ready: !!st || read !== "" };
}

/**
 * 自动发起更新：发现新版本时以系统身份提交更新请求，照常等人批准。
 * 打开“应用更新自动执行”后，内核按等级和实例授权判断是否放行（kernel/appauto.go）。
 */
function AutoUpdateCard({ st, setSt, fresh, onChecked, rows, installedFresh, byName }: {
  st: AppAutoStatus | null; setSt: (v: AppAutoStatus) => void; fresh: boolean; onChecked: () => void;
  rows: (AppInstalled & { host: string })[]; installedFresh: boolean; byName: Map<string, AppItem>;
}) {
  const t = useT();
  const owner = useStore((s) => s.boot?.user?.role === "owner");
  const [busy, setBusy] = useState(false);
  // 点了“立即检查”之后等着：直到出现一次新的检查结果（最多一分钟）。
  const [waitSince, setWaitSince] = useState<number | null>(null);
  useEffect(() => {
    if (waitSince === null) return;
    const started = Date.now();
    const id = setInterval(() => api.appAuto().then((n) => {
      setSt(n);
      if ((!n.running && (n.lastRun ?? 0) > waitSince) || Date.now() - started > 60000) { setWaitSince(null); onChecked(); }
    }).catch(() => {}), 2000);
    return () => clearInterval(id);
  }, [waitSince, onChecked, setSt]);
  // 返回是否成功：失败时不要开始“正在检查”的轮询。
  const act = async (f: () => Promise<AppAutoStatus>) => {
    setBusy(true);
    try { setSt(await f()); return true; } catch (e) { fail(e); return false; } finally { setBusy(false); }
  };
  if (!st) return null;
  const waiting = st.running || waitSince !== null;
  const row = (name: string, desc: string, on: boolean, flip: () => void, more?: ReactNode) => (
    <div className="setting-row flip">
      <div>
        <div className="setting-name">{name}</div>
        <div className="setting-desc">{desc}</div>
        {more}
      </div>
      <button role="switch" aria-checked={on} aria-label={name} className={"switch" + (on ? " on" : "")} disabled={!owner || busy || !fresh} title={owner ? undefined : t("只有所有者能修改")} onClick={flip}><span /></button>
    </div>
  );
  const option = (key: keyof AppAutoOptions, name: string, desc: string) => row(name, desc, st.options[key], () => act(() => api.setAppAutoOptions({ ...st.options, [key]: !st.options[key] })));
  return (
    <div className="card">
      <div className="card-body">
        {row(t("自动发起更新"), t("每 {n} 小时检查一次已安装的应用。发现新版本时以“应用自动更新”的身份提交更新请求；你拒绝过的版本不再提醒。", { n: st.intervalHours }), st.enabled,
          () => { const on = !st.enabled, since = st.lastRun ?? 0; act(() => api.setAppAuto(on)).then((ok) => ok && on && setWaitSince(since)); },
          st.enabled && (
            <div className="auto-last">
              <span>
                {waiting ? t("正在检查…") : st.lastRun ? t("上次检查：{when}，提交了 {n} 个更新请求。", { when: ago(st.lastRun), n: st.submitted }) : t("还没有检查过：打开后两分钟内会查第一次。")}
                {st.error && <span className="crit-text"> {ts(st.error)}</span>}
              </span>
              {owner && <button className="btn sm" disabled={busy || waiting || !fresh} onClick={() => { const since = st.lastRun ?? 0; act(api.checkAppAuto).then((ok) => ok && setWaitSince(since)); }}><RefreshCw className={waiting ? "spin" : ""} />{t("立即检查")}</button>}
            </div>
          ))}
        {st.enabled && row(t("应用更新自动执行"), t("自动执行系统发起的 L1 更新。L2 只对已授权的实例生效。L3 和手动发起的更新仍需批准。"), st.exec.on, async () => {
            const on = !st.exec.on, since = st.lastRun ?? 0;
            setBusy(true);
            try {
              const r = await withVerify(() => api.setAppAutoExec(on));
              setSt(r);
              toast(on ? t("已打开应用更新自动执行") : t("已关闭应用更新自动执行"));
              if (on) setWaitSince(since);
            } catch (e) { if (!(e instanceof VerifyCancelled)) fail(e); } finally { setBusy(false); }
          }, st.exec.on && st.exec.by && <div className="auto-last"><span>{t("{by} 于 {at} 打开", { by: st.exec.by, at: stamp(st.exec.at!) })}</span></div>)}
        {owner && <AppAutoAccess st={st} setSt={setSt} disabled={!fresh || busy} rows={rows} fresh={installedFresh} byName={byName} />}
        {st.enabled && <>
          {option("backup", t("自动更新前先备份数据"), t("备份没成功就不更新。备份存在应用所在的主机上，一直留着；给应用设了定时备份的，会按它保留的份数一起清理。"))}
          {option("removeOld", t("自动更新后删除旧镜像"), t("新容器启动后，删掉换下来的那个镜像。以后要退回旧版本得重新拉取。"))}
        </>}
      </div>
    </div>
  );
}

/** 应用市场实例的卸载（容器页也用它）：提交后跳到请求页。 */
export function AppUninstallDialog({ host, instance, row, onClose }: { host: string; instance: string; row?: AppInstalled; onClose: () => void }) {
  const nav = useNavigate();
  return (
    <UninstallDialog count={1} rows={row ? [row] : []} onClose={onClose} onSubmit={async (purge, dropBackups) => {
      try {
        const r = await api.appAction({ action: purge ? "purge" : "uninstall", targets: [{ host, instance }], dropBackups });
        onClose();
        const reqs = Array.isArray(r.requests) ? r.requests : [];
        await afterSubmit(nav, reqs);
      } catch (e) { fail(e); }
    }} />
  );
}

/** 订阅登录的终端地址：登录命令按应用名从目录里查，容器应用的命令里还要填实例名。 */
function loginLink(host: string, app: string, instance: string): string {
  return `/hosts/${encodeURIComponent(host)}/terminal?login=${encodeURIComponent(app)}&instance=${encodeURIComponent(instance)}`;
}

/** 修改应用市场实例的设置（应用页和容器页共用）：按应用自己的参数改，重新生成 compose 文件后 up -d。
 *  命令行工具改的是 API Key 和模型；容器版的 Agent 两样都有，ai 为真时改 API Key 和模型。
 *  title 是点进来的那一项的叫法：应用的资料要等一下才有，标题一开始就得写对。 */
export function AppConfigureDialog({ host, instance, ai: aiMode, title, onClose }: { host: string; instance: string; ai?: boolean; title?: string; onClose: () => void }) {
  const t = useT();
  const nav = useNavigate();
  const [app, setApp] = useState<AppItem | null>(null);
  const [rec, setRec] = useState<AppInstalled | null>(null);
  const [error, setError] = useState("");
  const [values, setValues] = useState<Record<string, string>>({});
  const [secrets, setSecrets] = useState<Record<string, string>>({});
  const [known, setKnown] = useState<string[]>([]);
  const [preview, setPreview] = useState<AppPlanResult | null>(null);
  const [perr, setPerr] = useState("");
  const [busy, setBusy] = useState(false);
  const [ai, setAI] = useState<AIConfig>({ provider: "" });
  const [was, setWas] = useState(""); // 打开时的模型设置，用来看改没改
  const [backup, setBackup] = useState<BackupRef[] | null>(null); // Hermes 的备用模型；空表示没动过
  const owner = useStore((s) => s.boot?.user?.role === "owner");

  useEffect(() => {
    Promise.all([api.apps(), api.appsInstalled([host]), api.appSecrets().catch(() => ({ secrets: [] as { name: string }[] }))]).then(([c, i, sec]) => {
      const h = i.hosts[0];
      if (h?.error) { setError(h.error); return; }
      const r = h?.installed.find((x) => x.instance === instance);
      const a = c.apps.find((x) => x.name === r?.app);
      if (!r || !a) { setError(t("没有找到这个实例，或者目录里没有这个应用。")); return; }
      setApp(a); setRec(r); setKnown(sec.secrets.map((x) => x.name));
      setValues(Object.fromEntries((a.params ?? []).filter((p) => p.type !== "secret").map((p) => [p.name, r.params?.[p.name] ?? p.default ?? ""])));
      if (a.ai) {
        const cfg = r.config ?? {};
        const prov = a.ai.providers.find((x) => x.id === cfg.provider) ?? a.ai.providers[0];
        const now: AIConfig = { provider: prov.id, baseUrl: prov.custom || a.ai.kind === "dsh" ? (cfg.base_url ?? "") : "", model: cfg.model ?? "", smallModel: cfg.small_model ?? "",
          api: prov.apis ? (cfg.api ?? prov.apis[0]) : undefined };
        setAI(now); setWas(JSON.stringify(now));
      }
    }).catch((e) => setError(e instanceof Error ? e.message : String(e)));
  }, [host, instance, t]);

  const isAI = !!app && !!app.ai && (isCliApp(app.type) || !!aiMode);
  const adapter = app?.name === "aleph-search";
  // 备用模型：只有 Hermes 有，只有所有者能改。只动了它的话，不重写模型设置（订阅登录的 Hermes 没在这里填过供应商）。
  const hermes = isAI && owner && app?.ai?.kind === "hermes", boxed = app?.type === "compose";
  const caps = useCaps(useMemo<ChatPeer[]>(() => (hermes ? [{ host, kind: "hermes", container: boxed ? instance : "" }] : []), [hermes, boxed, host, instance]), true);
  // 备用模型还没取到以前整个弹窗先不画，免得画出来以后又往下顶。
  const loading = !error && (!app || (hermes && !caps.settled));
  const chain = caps.caps?.fallback, moved = JSON.stringify(ai) !== was;
  const main = !moved && caps.caps?.model ? { provider: caps.caps.provider ?? "", model: caps.caps.model } : { provider: ai.provider, model: ai.model ?? "" };
  const body = isAI ? { host, instance, ...(backup && !moved ? {} : { ai }), ...(backup ? { fallback: refs(backup) } : {}) } : { host, instance, ...usedValues(app?.params ?? [], values, secrets) };
  const key = JSON.stringify(body);
  useEffect(() => { setPreview(null); setPerr(""); }, [key]);
  const params = isAI ? [] : (app?.params ?? []).filter((p) => paramShown(p, values)); // 配 API Key 和模型时不显示端口这些参数
  const plain = params.filter((p) => p.type !== "secret");
  const secretParams = params.filter((p) => p.type === "secret");

  const doPreview = async () => {
    setBusy(true); setPerr("");
    try { setPreview(await api.appConfigure({ ...body, preview: true })); } catch (e) { setPerr(e instanceof Error ? e.message : String(e)); } finally { setBusy(false); }
  };
  const submit = async () => {
    setBusy(true);
    try {
      const r = await withVerify(() => api.appConfigure(body));
      const reqs = Array.isArray(r.requests) ? r.requests : [];
      onClose();
      await afterSubmit(nav, reqs);
    } catch (e) { fail(e); } finally { setBusy(false); }
  };
  const pv: Preview | null = preview?.targets ? { level: preview.level!, targets: preview.targets } : null;

  return (
    <Modal wide title={title ?? t("修改 {name} 的设置", { name: instance })} onClose={() => { if (!adapter || !busy) onClose(); }}
      footer={<>
        <button className="btn" disabled={adapter && busy} onClick={onClose}>{t("取消")}</button>
        <button className="btn" onClick={doPreview} disabled={busy || !app || (adapter && (!owner || (values.prowlarr !== rec?.params?.prowlarr && !secrets.key) || (!!values.public_url && !validAdapterURL(values.public_url))))}><Eye />{t("预览")}</button>
        <button className="btn primary" onClick={submit} disabled={busy || !preview?.targets || (adapter && !owner)}>{t("提交")}</button>
      </>}>
      {error && <div className="note crit"><TriangleAlert /><span>{ts(error)}</span></div>}
      {loading && <div className="muted">{t("加载中…")}</div>}
      {!loading && app && rec && (
        <>
          <div className="row" style={{ gap: 12 }}>
            <AppIcon app={app} size={36} />
            <div className="grow" style={{ minWidth: 0 }}>
              <div style={{ fontWeight: 600 }}>{ts(app.title)} <span className="muted mono" style={{ fontWeight: 400 }}>{instance} · {host}</span></div>
              <div className="hint">{isAI
                ? app.type === "compose"
                  ? t("配置写进这个实例的数据卷，保存后就生效（OpenClaw 会重启一次容器）；API Key 不会出现在命令和审计里。订阅登录的凭据和别的设置不动。")
                  : app.ai?.vault
                    ? t("令牌写进主机上只有登录账号可读的文件，下次运行时生效；它不会出现在命令和审计里。这台主机上用同一个账号运行的程序都能用它，所以只给这个令牌需要的权限。")
                    : t("配置写进主机上只有登录账号可读的文件，下次运行时生效；API Key 不会出现在命令和审计里。不碰你自己的配置目录。")
                : t("按新设置重新生成 compose 文件，只重建设置变了的容器；数据目录不动，仍由应用市场管理。")}</div>
            </div>
          </div>
          {isAI && app.ai && <AIConfigForm ai={app.ai} value={ai} onChange={setAI} known={known} current={rec.config} onKnown={setKnown}
            login={app.ai.login ? loginLink(host, app.name, instance) : undefined} />}
          {hermes && (
            <div className="field">
              <label>{t("备用模型")}</label>
              <FallbackBody s={caps}>
                {chain || backup ? <FallbackList s={caps} list={backup ?? chain!.list} odd={chain?.odd} main={main} onChange={setBackup} /> : <NoChain s={caps} />}
                <span className="hint">{t("默认模型限流、额度用完、出错或连不上时，按顺序换下一个；下一条消息再先试默认的。")}</span>
                {boxed && <span className="hint">{t("没单独设过的智能体会一起换。")}</span>}
              </FallbackBody>
            </div>
          )}
          {!isAI && rec.update && <div className="note"><ArrowUpCircle /><span>{t("目录里的版本较新：保存设置会同时更新到 {v}（先拉取新镜像）。", { v: appVersions(rec, t).target ?? rec.update })}</span></div>}
          {!isAI && boxed && !rec.update && !rec.blocked && rec.version !== app.version && <div className="note"><TriangleAlert /><span>{t("保存设置会将清单从 {from} 切换到 {to} 并拉取镜像，应用版本可能回退。", { from: rec.version, to: app.version })}</span></div>}
          {!isAI && plain.length === 0 && <div className="muted">{t("这个应用没有可以修改的参数。")}</div>}
          {adapter ? <AdapterSettings key={host + "/" + instance} host={host} instance={instance} params={params} values={values} installed={rec}
            secret={secrets.key ?? ""} known={known} onKnown={setKnown} busy={busy} onBusy={setBusy}
            onValue={(k, v) => setValues((old) => ({ ...old, [k]: v }))} onSecret={(v) => setSecrets({ key: v })} />
            : <div className="form-grid">
            {plain.map((p) => (
              <div key={p.name} className="field"><label htmlFor={"cfg-" + p.name}>{ts(p.title)}</label>
                {p.name === "aleph_url" && rec.binding ? <>
                  <input className="input mono" id={"cfg-" + p.name} readOnly value={rec.binding.alephHost + " / " + rec.binding.aleph} />
                  <span className="hint">{t("地址由双向绑定管理。要改用手填地址，请先解除绑定。")}</span>
                </> : <>
                  <ParamInput p={p} id={"cfg-" + p.name} host={host} instance={instance} inner={app.private} value={values[p.name] ?? ""} onChange={(v) => setValues({ ...values, [p.name]: v })} />
                  {p.hint && <span className="hint">{ts(p.hint)}</span>}
                </>}
              </div>
            ))}
            {secretParams.map((p) => {
              const id = "cfg-s-" + p.name;
              if (rec.binding && ((rec.app === "hermes-docker" && p.name === "api_key") || (rec.app === "aleph" && p.name === "key"))) {
                return <div key={p.name} className="field"><label htmlFor={id}>{ts(p.title)}</label>
                  <input id={id} className="input" readOnly value={t("保持不变")} />
                  <span className="hint">{t("双向绑定期间不能更换此密钥。")}</span>
                </div>;
              }
              return <SecretField key={p.name} p={p} id={id} instance={instance} value={secrets[p.name] ?? ""} onChange={(v) => setSecrets({ ...secrets, [p.name]: v })}
                known={known} onKnown={setKnown} empty={rec.envs?.includes(p.env ?? "") ? t("保持不变") : p.optional ? t("不设") : undefined} />;
            })}
          </div>}
          <div className="section-title">{t("判级预览")}</div>
          {!preview && !perr ? <div className="muted" style={{ fontSize: 12.5 }}>{t("点“预览”，看每台主机上实际要执行的命令和风险等级。预览没有任何副作用。")}</div> : <PreviewPanel preview={pv} error={perr} />}
          {!!preview?.notes?.length && <div className="note warn"><TriangleAlert /><span>{preview.notes.map((n, i) => <span key={i}>{i > 0 && <br />}{ts(n)}</span>)}</span></div>}
          {preview?.targets && (
            <details className="app-details"><summary>{t("每台主机上的命令和 compose 文件")}</summary><pre className="code" style={{ marginTop: 8 }}>{preview.targets[0].command}</pre></details>
          )}
        </>
      )}
    </Modal>
  );
}
