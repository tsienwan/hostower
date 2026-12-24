// 主机详情的“磁盘”：谁占了空间、最大的几个文件，以及几样有把握能清的东西。
// 查看是只读查询（限时，不跨分区）；清理生成一个请求，照常判级和审批。
import { Fragment, useCallback, useEffect, useMemo, useState, type ReactNode } from "react";
import { Link, useNavigate, useSearchParams } from "react-router-dom";
import { Eraser, Folder, HardDrive, RefreshCw, TriangleAlert } from "lucide-react";
import { api, type Req, type DiskCleanItem, type DiskClean, type DiskFiles, type DiskInfo, type DiskUsage } from "../api";
import { cached, remember } from "../cache";
import { fail, onHost, useRequestFinished } from "../store";
import { ts, useT } from "../i18n";
import { afterSubmit } from "../quick";
import { Empty, Pager, ago, bytes, pctText, usePaged } from "../ui";

const itemText: Record<DiskCleanItem["key"], { name: string; desc: string }> = {
  apt: { name: "软件包缓存", desc: "安装过的软件留下的安装包。删掉不影响已经装好的软件" },
  dnf: { name: "软件包缓存", desc: "安装包和软件源信息。删掉不影响已经装好的软件，下次安装时会重新下载" },
  journal: { name: "旧的系统日志", desc: "systemd 日志，留下最近的 200 MB，更早的删掉" },
  tmp: { name: "旧的临时文件", desc: "/tmp 和 /var/tmp 里 30 天没动过的文件，隐藏文件和锁文件不动" },
  images: { name: "Docker 悬空镜像", desc: "更新镜像后留下的旧层：没有标签，也没有容器在用" },
  build: { name: "Docker 构建缓存", desc: "构建镜像时的中间结果。删掉以后，下次构建会慢一些" },
};

/** 算过的结果留着，点回上一层不用重算；清理过以后，之前算的都作废。 */
let staleBefore = 0;
interface Kept<T> { at: number; data: T }
const kept = <T,>(key: string) => { const k = cached<Kept<T>>(key); return k && k.at > staleBefore ? k.data : null; };
const keep = <T,>(key: string, data: T) => remember<Kept<T>>(key, { at: Date.now(), data }).data;
const cleaned = (host: string) => (r: Req) => onHost(host)(r) && r.intent.startsWith("清理");

/** 算一次、留着结果；清理执行完自动重算。换主机、换目录时用 key 重新挂载。 */
function useScan<T>(key: string, host: string, scan: () => Promise<T>) {
  const [data, setData] = useState<T | null>(() => kept<T>(key));
  const [err, setErr] = useState("");
  const [loading, setLoading] = useState(false);
  const load = () => {
    setLoading(true);
    scan().then((r) => { setData(keep(key, r)); setErr(""); }).catch((e) => setErr(e instanceof Error ? e.message : String(e))).finally(() => setLoading(false));
  };
  // 只在挂载时算：scan 每次渲染都是新函数，内容由 key 决定。
  // eslint-disable-next-line react-hooks/exhaustive-deps
  useEffect(() => { if (kept(key) === null) load(); }, [key]);
  useRequestFinished(() => { staleBefore = Date.now(); load(); }, cleaned(host));
  return { data, err, loading, load };
}

export function DiskPanel({ host, online, disks }: { host: string; online: boolean; disks: DiskInfo[] }) {
  const t = useT();
  const [sp, setSp] = useSearchParams();
  // 没指定目录时先看最满的那个分区。
  const fullest = useMemo(() => [...disks].sort((a, b) => b.used - a.used)[0]?.mount ?? "/", [disks]);
  const [first] = useState(fullest);
  const path = sp.get("path") || first;
  const mount = useMemo(() => mountOf(disks, path), [disks, path]);
  const go = (p: string) => setSp({ tab: "disk", path: p });
  if (!online) return <div className="card"><Empty icon={<HardDrive />} title={t("主机离线，看不了磁盘")} /></div>;
  return (
    <>
      <CleanCard host={host} />
      <UsageCard key={"dir:" + path} host={host} path={path} mount={mount} disks={disks} go={go} />
      <FilesCard key={"files:" + mount} host={host} mount={mount} />
    </>
  );
}

/** 一个目录在哪个分区上：挂载点里最长的那个前缀。 */
function mountOf(disks: DiskInfo[], path: string): string {
  return disks.map((d) => d.mount).filter((m) => m === "/" || path === m || path.startsWith(m + "/")).sort((a, b) => b.length - a.length)[0] ?? "/";
}

function CleanCard({ host }: { host: string }) {
  const t = useT();
  const nav = useNavigate();
  const [data, setData] = useState<DiskClean | null>(() => cached<DiskClean>("disk-clean:" + host) ?? null);
  const [err, setErr] = useState("");
  // 记的是“不要清的”：默认全选，刷新以后新出现的也选上。
  const [off, setOff] = useState<string[]>([]);
  const [busy, setBusy] = useState(false);
  const [loading, setLoading] = useState(false);
  const [fresh, setFresh] = useState(false); // 这次进来重新读到了没有：没读到之前画的是上次的，先不能清
  const load = useCallback(() => {
    setLoading(true);
    api.hostDiskClean(host).then((r) => { setData(remember("disk-clean:" + host, r)); setErr(""); setFresh(true); }).catch((e) => setErr(e instanceof Error ? e.message : String(e))).finally(() => setLoading(false));
  }, [host]);
  useEffect(load, [load]);
  useRequestFinished(load, cleaned(host));
  const items = data?.items ?? [];
  const picked = items.filter((i) => !off.includes(i.key));
  const total = picked.reduce((n, i) => n + i.bytes, 0);
  const run = async () => {
    setBusy(true);
    try { await afterSubmit(nav, [await api.hostDiskCleanRun(host, picked.map((i) => i.key))]); } catch (e) { fail(e); } finally { setBusy(false); }
  };
  return (
    <div className="card">
      <div className="card-head">
        <h2>{t("可以清理的")}</h2><span className="grow" />
        <button className="btn ghost icon sm" onClick={load} disabled={loading} title={t("刷新")} aria-label={t("刷新")}><RefreshCw className={loading ? "spin" : ""} /></button>
      </div>
      {err && !data ? <div className="empty sm"><span>{ts(err)}</span></div> : !data ? <div className="empty sm"><span>{t("加载中…")}</span></div> : (
        <div className="card-body disk-clean">
          {items.length === 0 && <span className="muted">{data.root || data.sudo ? t("没有什么好清理的：缓存、旧日志和旧临时文件都很小") : t("登录账号不是 root、也不能免密 sudo，系统的缓存和日志清不了")}</span>}
          {items.map((i) => (
            <label key={i.key} className="disk-item">
              <input type="checkbox" checked={!off.includes(i.key)} onChange={(e) => setOff((l) => (e.target.checked ? l.filter((k) => k !== i.key) : [...l, i.key]))} />
              <span className="cell-2"><b>{t(itemText[i.key].name)}</b><small>{t(itemText[i.key].desc)}</small></span>
              <span className="num">{t("约 {n}", { n: bytes(i.bytes) })}</span>
            </label>
          ))}
          {items.length > 0 && <div className="row wrap"><button className="btn primary" disabled={busy || !fresh || picked.length === 0} onClick={run}><Eraser />{picked.length ? t("清理选中的，约 {n}", { n: bytes(total) }) : t("先选要清理的")}</button></div>}
          {(data.unused ?? 0) > 100e6 && <span className="hint">{t("另外还有约 {n} 的镜像没有容器在用。里面可能有你自己构建的，删了找不回来，所以不放在这里一起清：", { n: bytes(data.unused!) })} <Link to={`/containers?host=${encodeURIComponent(host)}`}>{t("去容器页挑着删")}</Link></span>}
        </div>
      )}
    </div>
  );
}

function UsageCard({ host, path, mount, disks, go }: { host: string; path: string; mount: string; disks: DiskInfo[]; go: (p: string) => void }) {
  const t = useT();
  const { data, err, loading, load } = useScan<DiskUsage>(`disk:${host}:${path}`, host, () => api.hostDisk(host, path));

  const join = (n: string) => (path === "/" ? "/" + n : path + "/" + n);
  // 另一个分区的目录只留真正的磁盘，/proc、/sys 这些不占磁盘的不列。
  const rows = (data?.dirs ?? []).filter((d) => !d.mount || disks.some((x) => x.mount === join(d.name)));
  const paged = usePaged(rows, 15);
  const top = data ? Math.max(data.totalKB, 1) : 1;
  // 从分区的挂载点开始往下的每一层。
  const below = path === mount ? [] : path.slice(mount === "/" ? 1 : mount.length + 1).split("/");
  const row = (name: ReactNode, kb: number) => (
    <><span className="disk-name">{name}</span><div className="meter-track"><div className="meter-fill" style={{ width: `${Math.min(100, (100 * kb) / top)}%` }} /></div><span className="num">{bytes(kb * 1024)}</span><span className="num muted hide-sm">{pctText((100 * kb) / top)}</span></>
  );
  return (
    <div className="card">
      <div className="card-head wrap">
        <h2>{t("谁占了空间")}</h2>
        <div className="row wrap" role="group" aria-label={t("分区")} style={{ gap: 4 }}>
          {disks.map((d) => <button key={d.mount} className={"tag" + (d.mount === mount ? " on" : "")} aria-pressed={d.mount === mount} onClick={() => go(d.mount)}><span className="mono">{d.mount}</span><span className="num" style={{ marginLeft: 6, opacity: 0.7 }}>{pctText(d.used)}</span></button>)}
        </div>
        <span className="grow" />
        <Link className="btn ghost sm" to={`/hosts/${encodeURIComponent(host)}?tab=files&path=${encodeURIComponent(path)}`}><Folder />{t("在文件页打开")}</Link>
        <button className="btn ghost icon sm" onClick={load} disabled={loading} title={t("重新算一遍")} aria-label={t("重新算一遍")}><RefreshCw className={loading ? "spin" : ""} /></button>
      </div>
      <div className="disk-path mono">
        <button className="link-btn" onClick={() => go(mount)} disabled={path === mount}>{mount}</button>
        {below.map((p, i) => <Fragment key={i}>{(i > 0 || mount !== "/") && <span className="muted">/</span>}<button className="link-btn" disabled={i === below.length - 1} onClick={() => go((mount === "/" ? "" : mount) + "/" + below.slice(0, i + 1).join("/"))}>{p}</button></Fragment>)}
        {data && !data.missing && <span className="num muted disk-total">{data.partial ? t("已经算出 {n}", { n: bytes(data.totalKB * 1024) }) : bytes(data.totalKB * 1024)}</span>}
      </div>
      {err ? <div className="empty sm"><span>{ts(err)}</span></div>
        : !data ? <div className="empty disk-wait"><RefreshCw className="spin" /><span>{t("正在算每个目录的大小，文件多时要十几秒…")}</span></div>
        : data.missing ? <div className="empty sm"><span>{t("主机上没有这个目录")}</span></div> : (
          <div className="card-body">
            {(data.partial || data.denied) && <div className="note" style={{ marginBottom: 12 }}><TriangleAlert /><span>{data.partial ? t("这一层太大，限定的时间里没算完：标着“还没算到”的可以点进去单独看。") : t("登录账号不是 root、也不能免密 sudo，有些目录看不进去，数字会偏小。")}</span></div>}
            {rows.length === 0 && data.filesKB === 0 && <span className="muted">{t("这里是空的")}</span>}
            <div className="disk-list">
              {paged.rows.map((d) => d.mount
                ? <button key={d.name} className="disk-dir other" onClick={() => go(join(d.name))}><span className="disk-name mono">{d.name}</span><span className="muted">{t("另一个分区，单独算")}</span></button>
                : d.pending
                  ? <button key={d.name} className="disk-dir other" onClick={() => go(join(d.name))}><span className="disk-name mono">{d.name}</span><span className="badge warn">{t("还没算到")}</span></button>
                  : <button key={d.name} className="disk-dir" title={join(d.name)} onClick={() => go(join(d.name))}>{row(<span className="mono">{d.name}</span>, d.kb)}</button>)}
              {data.filesKB > 4096 && paged.page === paged.pages - 1 && <div className="disk-dir flat">{row(<span className="muted">{t("直接放在这一层的文件")}</span>, data.filesKB)}</div>}
            </div>
            {data.more ? <span className="hint">{t("还有 {n} 个很小的目录没列出来", { n: data.more })}</span> : null}
          </div>
        )}
      <Pager p={paged} />
    </div>
  );
}

function FilesCard({ host, mount }: { host: string; mount: string }) {
  const t = useT();
  const { data, err, loading, load } = useScan<DiskFiles>(`disk-files:${host}:${mount}`, host, () => api.hostDiskFiles(host, mount));
  const paged = usePaged(data?.files ?? [], 10);
  return (
    <div className="card">
      <div className="card-head">
        <h2>{t("最大的文件")}</h2><span className="muted hide-sm">{t("{mount} 分区里 50 MB 以上的", { mount })}</span><span className="grow" />
        <button className="btn ghost icon sm" onClick={load} disabled={loading} title={t("重新找一遍")} aria-label={t("重新找一遍")}><RefreshCw className={loading ? "spin" : ""} /></button>
      </div>
      {err ? <div className="empty sm"><span>{ts(err)}</span></div> : !data ? <div className="empty sm"><span>{t("正在找…")}</span></div> : data.files.length === 0 ? <div className="empty sm"><span>{data.partial ? t("限定的时间里没找完，还没找到大文件") : t("没有 50 MB 以上的文件")}</span></div> : (
        <div className="table-wrap">
          <table className="table disk-files">
            <tbody>
              {paged.rows.map((f) => {
                const cut = f.path.lastIndexOf("/");
                return (
                  <tr key={f.path}>
                    <td><div className="cell-2">
                      <Link className="link-btn mono ellipsis" title={f.path} to={`/hosts/${encodeURIComponent(host)}?tab=files&path=${encodeURIComponent(f.path.slice(0, cut) || "/")}`}>{f.path.slice(cut + 1)}</Link>
                      <small className="mono ellipsis" title={f.path}>{f.path.slice(0, cut) || "/"}</small>
                    </div></td>
                    <td className="num">{bytes(f.bytes)}</td>
                    <td className="muted hide-sm">{t("改于 {when}", { when: ago(f.mtime * 1000) })}</td>
                  </tr>
                );
              })}
            </tbody>
          </table>
          <Pager p={paged} />
        </div>
      )}
      {data?.partial && data.files.length > 0 && <div className="card-body"><span className="hint">{t("限定的时间里没找完，可能还有更大的")}</span></div>}
    </div>
  );
}
