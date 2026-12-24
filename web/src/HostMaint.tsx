// 主机页上的“系统维护”：登录账号的权限、主机名能不能解析、可升级的软件包、要不要重启。
// 检查是只读查询；升级、重启、修复主机名都生成请求，看过实际命令、批准后才执行。
import { useCallback, useEffect, useState } from "react";
import { Link, useNavigate } from "react-router-dom";
import { CircleAlert, CircleCheck, Download, Power, RefreshCw, ShieldAlert, Wrench } from "lucide-react";
import { api, type HostMaint, type HostMaintAction, type Req } from "./api";
import { askConfirm } from "./dialogs";
import { backAfterApproval, fail, useRequestFinished, useStore } from "./store";
import { useCached } from "./cache";
import { ts, useT } from "./i18n";
import { afterSubmit } from "./quick";
import { ago } from "./ui";
import { MaintenanceRow } from "./Maintenance";

/** 服务端各操作的意图（固定写法），用来在请求列表里认出它们。 */
const intents: Record<HostMaintAction, string> = { upgrade: "升级系统软件包", reboot: "重启主机", "fix-hostname": "修复主机名解析" };

/** 这台主机上某个操作最近一次还在等批准或执行中的请求。 */
function pendingOf(reqs: Req[], host: string, action: HostMaintAction): Req | null {
  let latest: Req | null = null;
  for (const r of reqs) {
    if (r.intent !== intents[action] || r.targets.length !== 1 || r.targets[0].host !== host) continue;
    if (!latest || r.createdAt > latest.createdAt) latest = r;
  }
  return latest && (latest.state === "pending" || latest.state === "running") ? latest : null;
}

export function MaintCard({ host, online, local }: { host: string; online: boolean; local: boolean }) {
  const t = useT();
  const nav = useNavigate();
  const reqs = useStore((s) => s.requests);
  // 切回概览时先显示上次的结果，卡片不会先矮一截、再把下面的图推下去。
  const [st, setSt] = useCached<HostMaint>("maint:" + host);
  const [err, setErr] = useState("");
  const [busy, setBusy] = useState(false);
  // 正在检查：这时画的可能是上次的结果（离开期间也许刚升级、重启过），升级、重启、修复先不让点。
  const [checking, setChecking] = useState(online);
  const [showPkgs, setShowPkgs] = useState(false);
  const load = useCallback(() => {
    if (!online) return;
    setChecking(true);
    api.hostMaint(host).then((r) => { setSt(r); setErr(""); }).catch((e) => setErr(e instanceof Error ? e.message : String(e))).finally(() => setChecking(false));
  }, [host, online, setSt]);
  useEffect(load, [load]);
  useRequestFinished(load, (r) => Object.values(intents).includes(r.intent) && r.targets[0]?.host === host);

  const run = async (action: HostMaintAction) => {
    if (action === "reboot") {
      const msg = local
        ? t("这是 Hostower 自己所在的主机：重启期间面板打不开，大约一两分钟后恢复。批准后一分钟开始重启。")
        : t("批准后一分钟开始重启，期间这台主机上的服务会中断，大约一两分钟后恢复。");
      if (!await askConfirm(msg, { title: t("重启 {host}", { host }), confirmLabel: t("提交重启请求") })) return;
    }
    setBusy(true);
    try { await afterSubmit(nav, [await api.hostMaintAction(host, action)]); } catch (e) { fail(e); } finally { setBusy(false); }
  };
  const button = (action: HostMaintAction, label: string, icon: React.ReactNode, primary = false) => {
    const p = pendingOf(reqs, host, action);
    if (p) return (
      <Link className="btn sm" to={`/requests/${p.id}`} state={backAfterApproval}>
        {p.state === "pending" ? <ShieldAlert /> : <RefreshCw className="spin" />}{p.state === "pending" ? t("等待批准") : t("正在执行…")}
      </Link>
    );
    return <button className={"btn sm" + (primary ? " primary" : "")} disabled={busy || checking || !canRun} onClick={() => run(action)}>{icon}{label}</button>;
  };

  const canRun = !!st && (st.root || st.sudo);
  const ok = (text: string) => <span className="badge ok"><CircleCheck />{text}</span>;
  const warn = (text: string, title?: string) => <span className="badge warn" title={title}><CircleAlert />{text}</span>;

  return (
    <div className="card">
      <div className="card-head wrap">
        <h2>{t("系统维护")}</h2>
        <span className="muted hide-sm" style={{ fontSize: 12.5 }}>{t("账号权限、主机名、系统更新和重启；操作都会生成请求，批准后才执行")}</span>
        <span className="grow" />
        <button className="btn ghost icon sm" title={t("重新检查")} aria-label={t("重新检查")} disabled={!online || checking} onClick={load}><RefreshCw className={online && checking ? "spin" : ""} /></button>
      </div>
      <div className="card-body maint-list">
        <MaintenanceRow host={host} />
        {!online ? <div className="empty sm"><span>{t("主机离线，检查不了")}</span></div>
          : err ? <div className="note crit"><CircleAlert /><span>{ts(err)}</span></div>
          : !st ? [t("登录账号"), t("主机名"), t("系统更新"), t("重启")].map((name, i) => (
            // 要经 SSH 现查，比页面别处慢：先把四行的位置占住，查完只换里面的字，下面的图不挪。
            <div key={name} className="maint-row maint-wait"><span className="maint-label">{name}</span><div className="maint-body"><span className="muted">{i ? "…" : t("检查中…")}</span></div></div>
          )) : (
          <>
            <div className="maint-row">
              <span className="maint-label">{t("登录账号")}</span>
              <div className="maint-body">
                <span className="mono">{st.user || "—"}</span>
                {st.root ? ok("root") : st.sudo ? ok(t("能免密 sudo")) : warn(t("不能免密 sudo"), t("升级、重启这类操作需要 root 或免密 sudo"))}
                {st.docker && !st.root && (st.inGroup ? ok(t("在 docker 组里")) : <Link to={`/containers?host=${encodeURIComponent(host)}`} title={t("去容器页处理")}>{warn(t("不在 docker 组里"))}</Link>)}
              </div>
            </div>
            <div className="maint-row">
              <span className="maint-label">{t("主机名")}</span>
              <div className="maint-body">
                <span className="mono">{st.hostname || "—"}</span>
                {st.resolves ? ok(t("能解析")) : warn(t("解析不了"), t("sudo 每次都会提示 unable to resolve host，还会多等一会儿"))}
                {!st.resolves && st.hostname && <span className="hint">{t("修复会把它加进 /etc/hosts（127.0.1.1）。")}</span>}
              </div>
              <div className="maint-act">{!st.resolves && st.hostname && button("fix-hostname", t("修复"), <Wrench />)}</div>
            </div>
            <div className="maint-row">
              <span className="maint-label">{t("系统更新")}</span>
              <div className="maint-body">
                {!st.pm ? <span className="muted">{t("不认识这台主机的包管理器（目前支持 apt 和 dnf）")}</span>
                  : st.upgrades.length === 0 && !st.security ? ok(t("已经是最新"))
                  : <>
                    {warn(t("{n} 个可升级", { n: st.upgrades.length }))}
                    {st.security > 0 && <span className="badge crit"><ShieldAlert />{t("其中 {n} 个安全更新", { n: st.security })}</span>}
                    <button className="link-btn" onClick={() => setShowPkgs((v) => !v)}>{showPkgs ? t("收起") : t("看看是哪些")}</button>
                  </>}
                {st.lists ? <span className="hint">{t("软件源信息 {when} 更新；升级时会先刷新。", { when: ago(st.lists * 1000) })}</span> : null}
              </div>
              <div className="maint-act">{st.pm && st.upgrades.length > 0 && button("upgrade", t("升级"), <Download />, st.security > 0)}</div>
            </div>
            {showPkgs && st.upgrades.length > 0 && (
              <div className="maint-pkgs">
                {st.upgrades.map((p) => <span key={p.name} className={"tag mono" + (p.security ? " crit" : "")} title={p.version}>{p.name}</span>)}
              </div>
            )}
            <div className="maint-row">
              <span className="maint-label">{t("重启")}</span>
              <div className="maint-body">
                {st.reboot ? warn(t("系统要求重启")) : ok(t("不需要重启"))}
                {st.reboot && st.rebootPkgs?.length ? <span className="hint">{t("由这些包要求：{pkgs}", { pkgs: st.rebootPkgs.join(", ") })}</span> : null}
              </div>
              <div className="maint-act">{button("reboot", t("重启"), <Power />, st.reboot)}</div>
            </div>
            {!canRun && <div className="hint">{t("登录账号不是 root、也不能免密 sudo，这里的操作做不了。")}</div>}
          </>
        )}
      </div>
    </div>
  );
}
