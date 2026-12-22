import { useEffect, useRef, useState } from "react";
import { useNavigate } from "react-router-dom";
import { ChevronLeft, CopyPlus, RefreshCw, Trash2, TriangleAlert, Undo2 } from "lucide-react";
import { api, type AppItem, type BackupCopy, type BackupCopyCheck, type HostApps, type Level, type PlanStepView } from "../api";
import { askConfirm } from "../dialogs";
import { fail, useStore } from "../store";
import { Select } from "../controls";
import { LevelBadge, Modal, bytes, stamp } from "../ui";
import { afterSubmit } from "../quick";
import { ts, useT } from "../i18n";
import { AppIcon } from "./AppShared";
import { MigrateRoute } from "./AppMigrate";

// 把一份应用备份复制到另一台主机、从那里取回、删掉复制品。
// 复制品放在目标主机上单独的目录里，“已安装”下面的卡片列出全部；取回之后就是应用自己的一份备份，照常恢复。

type T = ReturnType<typeof useT>;

function blockerText(t: T, code: string, c: BackupCopyCheck): string {
  switch (code) {
    case "exists": return t("目标主机上已经有这份备份了。");
    case "disk": return t("目标主机的剩余空间不够：备份有 {need}，只剩 {free}。", { need: bytes(c.bytes), free: bytes(c.freeKB * 1024) });
    case "no-ssh": return t("目标主机上没有 ssh 或 ssh-keygen。");
    case "no-hostkey": return t("读不到源主机的 SSH 主机密钥。");
    case "no-addr": return t("查不到源主机的公网地址，请在下面填一个目标主机能连上的地址。");
    case "unreachable": return t("目标主机连不上源主机的 SSH（{addr}）。检查地址、端口和防火墙。", { addr: c.addr });
    case "mismatch": return t("这个地址上的 SSH 主机密钥和源主机的不一样，地址可能填错了。");
  }
  return code;
}

/** 分步请求的预览：等级、每一步在哪台主机上跑什么、怎么回滚。 */
export function PlanPreview({ steps, level }: { steps: PlanStepView[]; level: Level }) {
  const t = useT();
  const many = new Set(steps.map((s) => s.host)).size > 1;
  return (
    <>
      <div className="row" style={{ gap: 8 }}><LevelBadge level={level} label />{steps.length > 1 && <span className="dim">{t("{n} 步按顺序执行，失败就回滚", { n: steps.length })}</span>}</div>
      <ol className="plan-steps">
        {steps.map((st, i) => (
          <li key={i}><details><summary><span className="plan-no num">{i + 1}</span><span className="grow">{ts(st.title)}</span>{many && <span className="tag mono">{st.host}</span>}<LevelBadge level={st.level} /></summary>
            <pre className="code"><span className="prompt">$ </span>{st.command}</pre>
            {st.undo && <><div className="muted" style={{ fontSize: 12, margin: "8px 0 4px" }}>{t("回滚命令（这一步或后面的步骤失败时执行）")}</div><pre className="code"><span className="prompt">$ </span>{st.undo}</pre></>}
          </details></li>
        ))}
      </ol>
    </>
  );
}

/** 一份备份：在 host 上；from 非空表示它是从那台主机复制来的（这时是取回，否则是复制出去）。 */
export interface BackupAt { host: string; from?: string; instance: string; name: string; at: string; bytes: number }

export function BackupCopyDialog({ b, title, targets, onBack, onClose }: { b: BackupAt; title: string; targets: string[]; onBack?: () => void; onClose: () => void }) {
  const t = useT();
  const nav = useNavigate();
  const back = !!b.from;
  const [to, setTo] = useState(targets.length === 1 ? targets[0] : targets.includes(b.from ?? "") ? b.from! : "");
  const [addrInput, setAddrInput] = useState("");
  const [addr, setAddr] = useState(""); // 已经用来检查过的地址
  const [check, setCheck] = useState<BackupCopyCheck | null>(null);
  const [checking, setChecking] = useState(false);
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);
  const seq = useRef(0);
  const ref = { host: b.host, from: b.from, instance: b.instance, backup: b.name };

  useEffect(() => {
    if (!to) return;
    const n = ++seq.current;
    setChecking(true); setError("");
    api.appBackupCopy({ ...ref, to, addr: addr || undefined, mode: "check" })
      .then((r) => { if (n === seq.current) setCheck(r.check ?? null); })
      .catch((e) => { if (n === seq.current) { setCheck(null); setError(e instanceof Error ? e.message : String(e)); } })
      .finally(() => { if (n === seq.current) setChecking(false); });
  }, [to, addr]); // eslint-disable-line react-hooks/exhaustive-deps

  const submit = async () => {
    setBusy(true);
    try {
      const r = await api.appBackupCopy({ ...ref, to, addr: addr || undefined, mode: "submit" });
      onClose();
      if (r.request) await afterSubmit(nav, [r.request], { watch: true });
    } catch (e) { fail(e); setBusy(false); }
  };
  const bad = !!error || (check?.blockers.length ?? 0) > 0;
  const ready = !!check && !bad && !checking;
  return (
    <Modal wide="xl" title={back ? t("取回备份 {name}", { name: title }) : t("复制备份 {name}", { name: title })} onClose={onClose}
      footer={<>
        {onBack ? <button className="btn" onClick={onBack}><ChevronLeft />{t("返回")}</button> : <button className="btn" onClick={onClose}>{t("取消")}</button>}
        {targets.length > 0 && <button className="btn primary" onClick={submit} disabled={busy || !ready}>{back ? <Undo2 /> : <CopyPlus />}{back ? t("取回@@备份") : t("复制")}</button>}
      </>}>
      <div className="hint">{back ? t("把 {at} 的这份备份放回应用自己的备份里，之后在“备份和恢复”里照常恢复。放回去的和别的备份一样，会被定时备份按保留的份数清理。", { at: stamp(b.at) })
        : t("把 {at} 的这份备份在别的主机上另存一份，防的是这台主机坏掉。目标主机直接从这里拉，不经过面板，写完核对大小和 SHA-256，对不上就删掉。存在它的 {dir}。", { at: stamp(b.at), dir: `~/.hostower/app-backups-from/${b.host}/${b.instance}` })}</div>
      {targets.length === 0 ? <div className="note warn"><TriangleAlert /><span>{t("没有主机上装着名为 {name} 的这个应用。先在要恢复的主机上装一个，实例名也写 {name}，再回来取。", { name: b.instance })}</span></div> : (
        <MigrateRoute mode={!to ? "idle" : checking ? "probe" : bad ? "failed" : check ? "ready" : "idle"}
          dstOn={!to ? undefined : checking ? "busy" : ready ? "ok" : undefined}
          src={<><span className="muted">{t("源主机")}</span><b className="mono ellipsis">{b.host}</b><span className="mig-state num">{bytes(b.bytes)}</span></>}
          dst={<><label className="muted" htmlFor="copy-to">{t("目标主机@@单台")}</label>
            <Select id="copy-to" mono value={to} placeholder={t("选择主机")} onChange={(v) => { setCheck(null); setAddr(""); setAddrInput(""); setTo(v); }} options={targets.map((h) => ({ value: h, label: h }))} />
            <span className="mig-state">{!to ? "" : checking ? t("正在检查…") : bad ? t("现在还不能复制") : check ? t("剩余 {free}", { free: bytes(check.freeKB * 1024) }) : ""}</span></>} />
      )}
      {error && <div className="note crit"><TriangleAlert /><span>{ts(error)}</span></div>}
      {check && check.blockers.length > 0 && (
        <div className="note crit"><TriangleAlert /><ul style={{ margin: 0, paddingLeft: 18 }}>{check.blockers.map((c) => <li key={c}>{blockerText(t, c, check)}</li>)}</ul></div>
      )}
      {check && !check.local && !check.blockers.some((c) => c === "exists" || c === "no-ssh") && (
        <div className="field">
          <label htmlFor="copy-addr">{t("目标主机用这个地址连源主机的 SSH")}</label>
          <div className="row" style={{ gap: 8 }}>
            <input id="copy-addr" className="input mono grow" value={addrInput} placeholder={check.addr || "203.0.113.10:22"} autoComplete="off" spellCheck={false}
              onChange={(e) => setAddrInput(e.target.value)} onKeyDown={(e) => { if (e.key === "Enter") setAddr(addrInput.trim()); }} />
            <button className="btn" disabled={checking || addrInput.trim() === addr} onClick={() => setAddr(addrInput.trim())}><RefreshCw className={checking ? "spin" : ""} />{t("重新检查")}</button>
          </div>
          <span className="hint">{t("留空就用查到的公网地址。两台主机在同一个内网或隧道里时，可以填那里的地址。")}{" "}{t("目标主机用一把一次性密钥来拉，源主机只允许它读这一份备份，传完就收回。")}</span>
        </div>
      )}
      {check?.steps && <PlanPreview steps={check.steps} level={check.level!} />}
    </Modal>
  );
}

/** “已安装”下面的卡片：各台主机上从别处复制来的备份。没有就不显示。 */
export function BackupCopies({ data, byName }: { data: HostApps[]; byName: Map<string, AppItem> }) {
  const t = useT();
  const nav = useNavigate();
  const hosts = useStore((s) => s.hosts);
  const [taking, setTaking] = useState<(BackupCopy & { host: string }) | null>(null);
  const list = data.flatMap((h) => (h.copies ?? []).map((c) => ({ ...c, host: h.host })))
    .sort((a, b) => a.instance.localeCompare(b.instance) || a.from.localeCompare(b.from) || b.at.localeCompare(a.at));
  if (list.length === 0) return null;
  const titleOf = (c: BackupCopy) => ts(byName.get(c.app ?? "")?.title) || c.app || c.instance;
  // 能放回去的主机：装着同一个应用、实例名也一样。
  const targets = (c: BackupCopy) => data.filter((h) => h.installed.some((x) => x.instance === c.instance && x.app === c.app && !x.movedTo)).map((h) => h.host);
  const remove = async (c: BackupCopy & { host: string }) => {
    if (!(await askConfirm(t("删除 {host} 上 {at} 的这份备份？它是从 {from} 复制来的，原来那份不受影响。", { host: c.host, at: stamp(c.at), from: c.from }), { danger: true, confirmLabel: t("删除") }))) return;
    try {
      const r = await api.appBackupCopy({ host: c.host, from: c.from, instance: c.instance, backup: c.name, mode: "delete" });
      if (r.request) await afterSubmit(nav, [r.request]);
    } catch (e) { fail(e); }
  };
  return (
    <div className="card">
      <div className="card-head"><h2>{t("从别的主机复制来的备份")}</h2><span className="muted num">{list.length}</span></div>
      <div className="card-body"><div className="mig-list bak-list">
        {list.map((c) => (
          <div key={[c.host, c.from, c.instance, c.name].join("/")}>
            <AppIcon app={byName.get(c.app ?? "")} size={28} />
            <span className="bak-when"><b>{titleOf(c)}{c.instance !== c.app && <span className="muted mono"> {c.instance}</span>}</b>
              <span className="muted num">{[stamp(c.at), bytes(c.bytes), c.version].filter(Boolean).join(" · ")}</span></span>
            <span className="grow" />
            <span className="bak-from mono" title={t("从 {from} 复制到 {host}", { from: c.from, host: c.host })}>{c.from} → {c.host}</span>
            <span className="row" style={{ gap: 4 }}>
              <button className="btn sm" onClick={() => setTaking(c)}><Undo2 />{t("取回@@备份")}</button>
              <button className="btn ghost icon sm" title={t("删除")} aria-label={t("删除")} disabled={!hosts.some((h) => h.name === c.host)} onClick={() => remove(c)}><Trash2 /></button>
            </span>
          </div>
        ))}
      </div></div>
      {taking && <BackupCopyDialog b={taking} title={titleOf(taking)} targets={targets(taking)} onClose={() => setTaking(null)} />}
    </div>
  );
}
