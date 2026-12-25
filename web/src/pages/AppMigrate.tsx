import { useEffect, useMemo, useRef, useState } from "react";
import { Link, useNavigate } from "react-router-dom";
import { Check, ChevronsRight, Eye, RefreshCw, Server, TriangleAlert, Undo2 } from "lucide-react";
import type { ReactNode } from "react";
import { api, type AppMigrateBody, type AppMigrateCheck, type MigrateMount, type Req } from "../api";
import { fail, useStore } from "../store";
import { Select } from "../controls";
import { LevelBadge, Modal, bytes } from "../ui";
import { afterSubmit } from "../quick";
import { ts, useT } from "../i18n";

// 应用迁移的确认单：把一个容器应用连同选中的数据搬到另一台主机。
// 这里只负责让人看清楚“搬什么、不搬什么”：检查、渲染步骤、判级都在服务端，提交出去的是一个分步请求，照常审批。
// 容器实际挂载的每一项都列出来并写明去向，免得有哪一项被悄悄漏掉。

type T = ReturnType<typeof useT>;

/** 不能迁移的原因（服务端给代码，这里按语言显示）。 */
function blockerText(t: T, code: string, c: AppMigrateCheck): string {
  switch (code) {
    case "no-docker": return t("新主机上没有 Docker 或 docker compose。");
    case "arch": return t("两台主机的处理器架构不同（{a} 和 {b}），同一份镜像搬不过去。", { a: c.source.arch, b: c.target.arch });
    case "exists": return t("新主机上已经有同名的实例。");
    case "stale-volumes": return t("新主机上留着同名实例的旧数据卷（{names}），要先删掉它们。", { names: (c.target.volumes ?? []).join(t("、")) });
    case "no-digest": return t("旧主机上有镜像查不到仓库里的内容摘要（本地构建或导入的镜像），没法保证新主机上是同一个版本。");
    case "no-ssh": return t("新主机上没有 ssh 或 ssh-keygen。");
    case "no-hostkey": return t("读不到旧主机的 SSH 主机密钥。");
    case "no-addr": return t("查不到旧主机的公网地址，请在下面填一个新主机能连上的地址。");
    case "unreachable": return t("新主机连不上旧主机的 SSH（{addr}）。检查地址、端口和防火墙。", { addr: c.addr });
    case "mismatch": return t("这个地址上的 SSH 主机密钥和旧主机的不一样，地址可能填错了。");
    case "disk": return t("新主机的剩余空间不够：要搬大约 {need}，过程中要留出两倍，现在只剩 {free}。", { need: bytes(c.needKB * 1024), free: bytes(c.target.freeKB * 1024) });
    case "unknown-app": return t("应用目录里找不到这个应用，或者它的密钥参数对不上，没法在新主机上重新写密钥。");
  }
  return code;
}

/** 一项挂载的去向。 */
function fate(t: T, m: MigrateMount, chosen: Set<string>, missing: string[]): { text: string; tone: "ok" | "warn" | "neutral" } {
  switch (m.class) {
    case "item": return chosen.has(m.item ?? "") ? { text: t("迁移"), tone: "ok" } : { text: t("不迁移（没有勾选）"), tone: "warn" };
    case "host": return { text: missing.includes(m.source) ? t("主机上的目录，不迁移；新主机上还没有这个路径") : t("主机上的目录，不迁移"), tone: "warn" };
    case "shared": return { text: t("别的应用的数据卷，不迁移"), tone: "neutral" };
    case "anon": return { text: t("匿名数据卷，不迁移"), tone: "warn" };
    case "system": return { text: t("系统路径，不用迁移"), tone: "neutral" };
  }
  return { text: t("没有要搬的内容"), tone: "neutral" };
}

/**
 * 迁移路线：旧主机 ——→ 新主机。连线上的动画只是把状态画得直观一点，每种状态旁边都另有文字。
 * mode：idle 还没选新主机 | probe 正在检查或准备 | ready 可以迁移 | link 两台主机在握手 | flow 数据在传 |
 *       done 完成 | failed 失败 | undo 正在回滚（方向反过来）。
 */
export type RouteMode = "idle" | "probe" | "ready" | "link" | "flow" | "done" | "failed" | "undo";
export function MigrateRoute({ mode, src, dst, srcOn, dstOn }: { mode: RouteMode; src: ReactNode; dst: ReactNode; srcOn?: "busy" | "off" | "ok"; dstOn?: "busy" | "off" | "ok" }) {
  return (
    <div className={"mig-route " + mode}>
      <div className={"mig-node" + (srcOn ? " " + srcOn : "")}><span className="mig-ico"><Server /></span><div className="mig-node-body">{src}</div></div>
      <div className="mig-wire" aria-hidden>
        <span className="mig-line" />
        <i /><i /><i />
        <span className="mig-head">{mode === "undo" ? <Undo2 /> : mode === "done" ? <Check /> : mode === "failed" ? <TriangleAlert /> : <ChevronsRight />}</span>
      </div>
      <div className={"mig-node" + (dstOn ? " " + dstOn : "")}><span className="mig-ico"><Server /></span><div className="mig-node-body">{dst}</div></div>
    </div>
  );
}

// 迁移走到了哪个阶段：按步骤的标题认（服务端的固定写法，见 internal/apps/migrate.go 的 Steps）。
const stageOf = (title = ""): number =>
  title.includes("拉取同一份镜像") ? 0 : /密钥只能|生成一次性密钥|试连/.test(title) ? 1 : title.includes("停止应用") ? 2
  : title.includes("拉取数据") ? 3 : title.includes("启动应用") ? 4 : 5;
const stageNames = ["准备", "连接", "停旧应用", "传数据", "启动", "收尾"];

/** 请求页上迁移的进度：两台主机、中间的连线，下面是阶段和一句话说明。 */
export function MigrateProgress({ r }: { r: Req }) {
  const t = useT();
  const steps = r.targets;
  const to = steps[0]?.host ?? "";
  const from = steps.find((s) => s.host !== to)?.host ?? "";
  const running = steps.find((s) => s.state === "running");
  const undoing = steps.some((s) => s.undoState === "running");
  const undone = steps.filter((s) => s.undoState);
  const done = r.state === "done";
  const ended = r.state !== "running";
  const bad = ended && !done;
  const last = running ?? [...steps].reverse().find((s) => s.state !== "waiting" && s.state !== "skipped") ?? steps[0];
  const stage = done ? 5 : stageOf(last?.title);
  const stages = [...new Set(steps.map((s) => stageOf(s.title)))].sort();
  const stopped = steps.some((s) => stageOf(s.title) === 2 && s.state === "ok");
  const undoOK = undone.length > 0 && undone.every((s) => s.undoState === "ok");
  const mode: RouteMode = undoing ? "undo" : done ? "done" : bad ? "failed" : !running ? "probe" : stage === 1 ? "link" : stage === 3 ? "flow" : "probe";
  const srcState = done ? t("已迁出") : bad ? (undoOK || !stopped ? t("运行中") : t("已停止")) : undoing ? t("恢复中") : stopped ? t("已停止") : stage === 2 ? t("正在停止") : t("运行中");
  const dstState = done ? t("运行中") : bad ? (undoOK ? t("已清理") : undone.length ? t("没有清理干净") : t("停在半路")) : undoing ? t("清理中") : stage === 3 ? t("接收数据") : stage === 4 ? t("正在启动") : t("准备中");
  const say = undoing ? t("有一步没有成功，正在按相反的顺序回滚。")
    : done ? t("迁移完成：应用现在在 {to} 上运行，{from} 上的已经停止并标记为已迁出。", { from, to })
    : bad ? (undoOK ? t("迁移没有成功，已经退回到迁移之前的样子：应用还在 {from} 上。", { from })
      : undone.length ? t("迁移没有成功，回滚也有步骤没成功：请看下面的输出，到主机上手动收拾。")
      : t("迁移停在“{step}”这一步，没有回滚：请看下面的输出。", { step: ts(last?.title) }))
    : !running ? t("排队中，马上开始。")
    : stage === 0 ? t("正在新主机上拉取同一份镜像、写好配置。旧主机上的应用还在运行。")
    : stage === 1 ? t("正在让两台主机直接连上：生成一次性密钥，试连一次。旧主机上的应用还在运行。")
    : stage === 2 ? t("正在停止旧主机上的应用。")
    : stage === 3 ? t("数据正在从 {from} 直接传到 {to}，传完逐个文件核对。", { from, to })
    : stage === 4 ? t("正在新主机上启动应用，核对镜像。")
    : t("正在收尾：收回密钥，把旧主机上的应用标记为已迁出。");
  const srcOn = done || (stopped && !undoOK) ? "off" : stage === 2 && running ? "busy" : undefined;
  const dstOn = done ? "ok" : bad ? "off" : running && (stage === 0 || stage === 4) ? "busy" : undefined;
  return (
    <div className={"card install-prog mig-prog" + (bad ? " failed" : done ? " finished" : " running")} role="group" aria-label={t("迁移进度")}>
      <MigrateRoute mode={mode} srcOn={srcOn} dstOn={dstOn}
        src={<><span className="muted">{t("旧主机")}</span><b className="mono ellipsis">{from}</b><span className="mig-state">{srcState}</span></>}
        dst={<><span className="muted">{t("新主机")}</span><b className="mono ellipsis">{to}</b><span className="mig-state">{dstState}</span></>} />
      <ol className="install-steps" style={{ gridTemplateColumns: `repeat(${stages.length}, minmax(0, 1fr))` }}>
        {stages.map((s) => (
          <li key={s} className={done || s < stage ? "past" : s === stage ? "now" : ""} aria-current={s === stage && !done ? "step" : undefined}>
            <span className="install-dot" /><span>{t(stageNames[s])}</span>
          </li>
        ))}
      </ol>
      <div className="install-say" aria-live="polite">{say}</div>
    </div>
  );
}

export function AppMigrateDialog({ host, instance, title, memory, bind, onClose }: { host: string; instance: string; title: string; /** 长期记忆服务：接着它的 Hermes 要重新接。 */ memory?: boolean; bind?: string; onClose: () => void }) {
  const t = useT();
  const nav = useNavigate();
  const hosts = useStore((s) => s.hosts);
  const owner = useStore((s) => s.boot?.user?.role === "owner");
  const others = hosts.filter((h) => h.name !== host);
  const [to, setTo] = useState("");
  const [addrInput, setAddrInput] = useState("");
  const [addr, setAddr] = useState(""); // 已经用来检查过的地址
  const [items, setItems] = useState<string[] | null>(null); // null：还没动过，全选
  const [secrets, setSecrets] = useState<Record<string, string>>({});
  const [known, setKnown] = useState<string[]>([]);
  const [check, setCheck] = useState<AppMigrateCheck | null>(null);
  const [checking, setChecking] = useState(false);
  const [error, setError] = useState("");
  const [ack, setAck] = useState(false);
  const [preview, setPreview] = useState<AppMigrateCheck | null>(null);
  const [busy, setBusy] = useState(false);
  const seq = useRef(0);

  useEffect(() => { api.appSecrets().then((r) => setKnown(r.secrets.map((x) => x.name))).catch(() => {}); }, []);

  const itemsKey = items === null ? "" : items.join("\n");
  // 换了新主机、地址或选中的数据，就重新检查两台主机（只读）。
  useEffect(() => {
    if (!to) return;
    const n = ++seq.current;
    setChecking(true); setError(""); setPreview(null);
    const timer = setTimeout(() => {
      api.appMigrate({ from: host, instance, to, addr: addr || undefined, items: items ?? undefined, mode: "check" })
        .then((r) => { if (n === seq.current) setCheck(r.check ?? null); })
        .catch((e) => { if (n === seq.current) { setCheck(null); setError(e instanceof Error ? e.message : String(e)); } })
        .finally(() => { if (n === seq.current) setChecking(false); });
    }, items === null ? 0 : 400);
    return () => clearTimeout(timer);
  }, [host, instance, to, addr, itemsKey]); // eslint-disable-line react-hooks/exhaustive-deps

  const all = useMemo(() => (check?.source.items ?? []).map((it) => it.kind + ":" + it.name), [check]);
  const chosenList = items ?? all;
  const chosen = useMemo(() => new Set(chosenList), [chosenList.join("\n")]); // eslint-disable-line react-hooks/exhaustive-deps
  const toggle = (k: string) => setItems(chosen.has(k) ? chosenList.filter((x) => x !== k) : all.filter((x) => x === k || chosen.has(x)));
  const warnings = check?.warnings ?? [];
  const warnKey = warnings.join(",");
  useEffect(() => { setAck(false); }, [warnKey, to]);
  const secretsKey = JSON.stringify(secrets);
  useEffect(() => { setPreview(null); }, [secretsKey]);

  const body = (mode: AppMigrateBody["mode"]): AppMigrateBody => ({ from: host, instance, to, addr: addr || undefined, items: chosenList, secrets, ack, mode });
  const doPreview = async () => {
    setBusy(true); setError("");
    try {
      const r = await api.appMigrate(body("preview"));
      if (r.check) { setCheck(r.check); setPreview(r.check.steps ? r.check : null); }
    } catch (e) { setError(e instanceof Error ? e.message : String(e)); } finally { setBusy(false); }
  };
  const submit = async () => {
    setBusy(true);
    try {
      const r = await api.appMigrate(body("submit"));
      onClose();
      if (r.request) await afterSubmit(nav, [r.request], { watch: true });
    } catch (e) { fail(e); } finally { setBusy(false); }
  };

  const blockers = check?.blockers ?? [];
  const mounts = check?.source.mounts ?? [];
  const missing = check?.target.missing ?? [];
  const hostMounts = check?.source.hostMounts ?? [];
  const anon = mounts.filter((m) => m.class === "anon");
  const ready = !!check && blockers.length === 0 && !checking;

  return (
    <Modal wide="xl" title={t("迁移 {name}", { name: title })} onClose={onClose}
      footer={<>
        <button className="btn" onClick={onClose}>{t("取消")}</button>
        <button className="btn" onClick={doPreview} disabled={busy || !ready}><Eye />{t("预览")}</button>
        <button className="btn primary" onClick={submit} disabled={busy || !ready || !preview || (warnings.length > 0 && !ack)}>{t("提交")}</button>
      </>}>
      <div className="hint">{t("在新主机上拉取同一份镜像，把选中的数据从旧主机直接传到新主机（不经过塔台），核对无误后在新主机上启动。旧主机上的应用会停下来、标记为已迁出，数据原样留着，确认新主机没问题以后再自己卸载。中途任何一步失败，都会退回到迁移之前的样子。")}</div>
      {memory && <div className="note warn"><TriangleAlert /><span>{t("迁完以后，接着它的 Hermes 还连着旧主机：到新主机上打开它的“记忆”，逐个点“重新接上”。")}
        {!!bind && bind !== "127.0.0.1" && " " + t("它现在监听着这台主机的隧道地址，新主机上没有这个地址，会起不来：先在“修改设置”里把监听地址改回 127.0.0.1 再迁。")}</span></div>}
      <MigrateRoute mode={!to ? "idle" : checking ? "probe" : error || blockers.length > 0 ? "failed" : check ? "ready" : "idle"}
        srcOn={to ? undefined : "busy"} dstOn={!to ? undefined : checking ? "busy" : ready ? "ok" : undefined}
        src={<><span className="muted">{t("旧主机")}</span><b className="mono ellipsis">{host}</b><span className="mig-state mono">{instance}</span></>}
        dst={<><label className="muted" htmlFor="mig-to">{t("新主机")}</label>
          <Select id="mig-to" mono value={to} placeholder={others.length ? t("选择主机") : t("没有别的主机")} onChange={(v) => { setItems(null); setCheck(null); setAddr(""); setAddrInput(""); setTo(v); }} options={others.map((h) => ({ value: h.name, label: h.name }))} />
          <span className="mig-state">{!to ? t("选一台要迁过去的主机") : checking ? t("正在检查…") : error || blockers.length > 0 ? t("现在还不能迁移") : check ? t("可以迁移") : ""}</span></>} />
      {error && <div className="note crit"><TriangleAlert /><span>{ts(error)}</span></div>}
      {to && !check && checking && <div className="note"><RefreshCw className="spin" /><span>{t("正在检查两台主机（只读）：镜像、挂载、剩余空间、两台之间的 SSH…")}</span></div>}
      {check && (
        <>
          {blockers.length > 0 && (
            <div className="note crit"><TriangleAlert /><div>
              <b>{t("现在还不能迁移：")}</b>
              <ul style={{ margin: "4px 0 0", paddingLeft: 18 }}>{blockers.map((b) => <li key={b}>{blockerText(t, b, check)}</li>)}</ul>
            </div></div>
          )}

          <div className="section-title">{t("版本")}</div>
          <div className="mig-list">
            {check.source.images.map((img) => (
              <div key={img.ref}>
                <span className="mono path grow">{img.ref}</span>
                <span className="muted mono" style={{ fontSize: 12 }} title={img.pull}>{img.pull ? "sha256:" + (img.pull.split("@sha256:")[1] ?? "").slice(0, 12) + "…" : t("没有内容摘要")}</span>
              </div>
            ))}
          </div>
          <span className="hint">{t("新主机按内容摘要拉取，启动后再核对一遍镜像编号：和旧主机上正在用的是同一份，不会顺便升级。")}</span>

          <div className="section-title">{t("要迁移的数据")}{checking && <RefreshCw size={13} className="spin" style={{ marginLeft: 8 }} />}</div>
          {check.source.items.length === 0 ? <div className="muted">{t("这个应用没有数据卷，应用目录里也没有别的文件：只迁移应用本身。")}</div> : (
            <div className="mig-list">
              {check.source.items.map((it) => {
                const k = it.kind + ":" + it.name;
                return (
                  <label key={k} className="check">
                    <input type="checkbox" checked={chosen.has(k)} onChange={() => toggle(k)} />
                    <span className="mono path grow">{it.name}</span>
                    <span className="muted" style={{ fontSize: 12 }}>{it.kind === "volume" ? t("数据卷") : t("应用目录里的文件")}</span>
                    <span className="muted num" style={{ fontSize: 12, minWidth: 64, textAlign: "right" }}>{it.size || "—"}</span>
                  </label>
                );
              })}
            </div>
          )}
          {check.source.items.length > 0 && <span className="hint">{t("选中的大约 {need}，新主机剩余 {free}。没有勾选的留在旧主机上，新主机上对应的位置是空的。", { need: bytes(check.needKB * 1024), free: bytes(check.target.freeKB * 1024) })}</span>}

          <div className="section-title">{t("容器实际挂载的全部内容")}</div>
          {mounts.length === 0 ? <div className="muted">{t("容器没有挂载任何东西。")}</div> : (
            <div className="table-wrap" style={{ flex: "none" }}>
              <table className="table">
                <thead><tr><th>{t("容器")}</th><th>{t("容器里的路径")}</th><th>{t("来自")}</th><th>{t("去向")}</th></tr></thead>
                <tbody>
                  {mounts.map((m, i) => {
                    const f = fate(t, m, chosen, missing);
                    return (
                      <tr key={i}>
                        <td className="mono" style={{ whiteSpace: "nowrap" }}>{m.container}</td>
                        <td className="mono" style={{ overflowWrap: "anywhere" }}>{m.dest}</td>
                        <td className="mono muted" style={{ overflowWrap: "anywhere" }}>{m.class === "anon" ? t("匿名数据卷") : m.source || m.type}</td>
                        <td><span className={"badge " + f.tone}>{f.tone === "ok" ? <Check /> : f.tone === "warn" ? <TriangleAlert /> : null}{f.text}</span></td>
                      </tr>
                    );
                  })}
                </tbody>
              </table>
            </div>
          )}
          <span className="hint">{t("这份清单是从正在运行的容器上读出来的（docker inspect），不是从 compose 文件里猜的：每一项的去向都写在这里。")}</span>

          {hostMounts.length > 0 && (
            <div className="note warn"><TriangleAlert /><div>
              <b>{t("挂进容器的主机目录不会迁移。")}</b>{" "}{t("它们不归应用市场管，可能很大，也可能是别的程序在用。要用的话，自己先在新主机上准备好同样的路径：")}
              <ul style={{ margin: "4px 0 0", paddingLeft: 18 }}>{hostMounts.map((p) => <li key={p}><span className="mono">{p}</span>{missing.includes(p) ? t("（新主机上还没有：启动时 Docker 会建一个空目录）") : t("（新主机上已经有这个路径）")}</li>)}</ul>
            </div></div>
          )}
          {anon.length > 0 && <div className="note warn"><TriangleAlert /><span><b>{t("匿名数据卷不会迁移。")}</b>{" "}{t("镜像自己声明、compose 文件里没有起名字的数据卷（{paths}）：新容器会得到一个空的。里面要是有要紧的东西，先自己拷出来。", { paths: anon.map((m) => m.dest).join(t("、")) })}</span></div>}
          {(check.source.looseCount ?? 0) > 0 && (
            <div className="note warn"><TriangleAlert /><div>
              <b>{t("容器里有 {n} 处写在挂载之外的改动，不会迁移。", { n: check.source.looseCount ?? 0 })}</b>{" "}{t("这些文件在重建容器（比如更新）时本来就会丢。大多是缓存和运行时文件；如果里面有你的数据，先自己拷出来：")}
              <ul style={{ margin: "4px 0 0", paddingLeft: 18 }}>{(check.source.loose ?? []).map((p) => <li key={p} className="mono" style={{ overflowWrap: "anywhere" }}>{p}</li>)}{(check.source.looseCount ?? 0) > (check.source.loose ?? []).length && <li className="muted">…</li>}</ul>
            </div></div>
          )}
          {(check.source.skipped ?? []).length > 0 && <div className="note warn"><TriangleAlert /><span><b>{t("应用目录里有名字不规范的条目，不会迁移：")}</b><span className="mono">{(check.source.skipped ?? []).join(t("、"))}</span></span></div>}

          {chosenList.length > 0 && (
            <>
              <div className="section-title">{t("两台主机之间的连接")}</div>
              <div className="field">
                <label htmlFor="mig-addr">{t("新主机用这个地址连旧主机的 SSH")}</label>
                <div className="row" style={{ gap: 8 }}>
                  <input id="mig-addr" className="input mono grow" value={addrInput} placeholder={check.addr || "203.0.113.10:22"} autoComplete="off" spellCheck={false}
                    onChange={(e) => setAddrInput(e.target.value)} onKeyDown={(e) => { if (e.key === "Enter") setAddr(addrInput.trim()); }} />
                  <button className="btn" disabled={checking || addrInput.trim() === addr} onClick={() => setAddr(addrInput.trim())}><RefreshCw className={checking ? "spin" : ""} />{t("重新检查")}</button>
                </div>
                <span className="hint">
                  {check.target.reach === "ok" ? t("已经试过：新主机能连上 {addr}，主机密钥和旧主机的一致。", { addr: check.addr }) : t("留空就用查到的公网地址。两台主机在同一个内网时，可以填内网地址。")}{" "}
                  {t("迁移时新主机生成一把一次性密钥，旧主机只允许它读取选中的数据{from}，传完就收回。", { from: check.target.from ? t("、只允许从 {ip} 连进来", { ip: check.target.from }) : "" })}
                </span>
              </div>
            </>
          )}

          {check.secrets.length > 0 && (
            <>
              <div className="section-title">{t("应用密钥")}</div>
              <span className="hint">{t("密钥不从旧主机拷贝：新主机上的环境文件由塔台从凭据库重新写。请选回这个应用现在用的那几条，选错了应用会连不上自己的数据。")}</span>
              <div className="form-grid">
                {check.secrets.map((p) => (
                  <div key={p.name} className="field"><label htmlFor={"mig-s-" + p.name}>{ts(p.title)}</label>
                    <Select id={"mig-s-" + p.name} mono value={secrets[p.name] ?? ""} placeholder={t("选择密钥")} onChange={(v) => setSecrets({ ...secrets, [p.name]: v })} options={known.map((k) => ({ value: k, label: k }))} />
                  </div>
                ))}
              </div>
              {known.length === 0 && <span className="hint">{owner ? <>{t("还没有应用密钥，先到 ")}<Link to="/credentials" style={{ color: "var(--accent)" }}>{t("凭据")}</Link>{t(" 页添加。")}</> : t("还没有应用密钥，请所有者先到 ")}</span>}
            </>
          )}

          {warnings.length > 0 && (
            <label className="check"><input type="checkbox" checked={ack} onChange={(e) => setAck(e.target.checked)} />{t("我已经看过上面不会迁移的内容")}</label>
          )}

          <div className="section-title">{t("步骤预览")}</div>
          {!preview ? <div className="muted" style={{ fontSize: 12.5 }}>{t("点“预览”，看每一步在哪台主机上执行什么命令、风险等级是多少。预览没有任何副作用。")}</div> : (
            <>
              <div className="row" style={{ gap: 8 }}><LevelBadge level={preview.level!} label /><span className="dim">{t("{n} 步按顺序执行，失败就回滚", { n: preview.steps!.length })}</span></div>
              <ol className="plan-steps">
                {preview.steps!.map((st, i) => (
                  <li key={i}>
                    <details>
                      <summary><span className="plan-no num">{i + 1}</span><span className="grow">{ts(st.title)}</span><span className="tag mono">{st.host}</span><LevelBadge level={st.level} /></summary>
                      <pre className="code"><span className="prompt">$ </span>{st.command}</pre>
                      {st.undo && <><div className="muted" style={{ fontSize: 12, margin: "8px 0 4px" }}>{t("回滚命令（这一步或后面的步骤失败时执行）")}</div><pre className="code"><span className="prompt">$ </span>{st.undo}</pre></>}
                    </details>
                  </li>
                ))}
              </ol>
            </>
          )}
        </>
      )}
    </Modal>
  );
}
