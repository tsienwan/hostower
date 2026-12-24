// 容器页的“数据卷”：每个卷多大、哪些容器在用、什么时候建的、属于哪个应用；没人用的可以删（一个请求，按 L2 批准）。
import { useEffect, useMemo, useState } from "react";
import { Database, Search, SquareCheck, Trash2, TriangleAlert } from "lucide-react";
import { api, type ContainerAction, type Volume } from "../api";
import { cached, remember } from "../cache";
import { useT } from "../i18n";
import { Empty, Pager, SortTh, ago, bytes, stamp, usePaged, useSort } from "../ui";
import { AppBadge } from "./AppShared";

type Filter = "all" | "used" | "unused";
const label = (v: Volume) => (v.anonymous ? v.name.slice(0, 12) : v.name);

export function VolumeTable({ host, tick, onAct }: { host: string; /** 变一次就重新查一遍。 */ tick: number; onAct: (a: Omit<ContainerAction, "host">) => void }) {
  const t = useT();
  const [list, setList] = useState<Volume[] | undefined>(() => cached<Volume[]>("volumes:" + host));
  const [sizes, setSizes] = useState<Record<string, number> | undefined>(() => cached("volume-sizes:" + host));
  const [error, setError] = useState("");
  const [query, setQuery] = useState("");
  const [filter, setFilter] = useState<Filter>("all");
  const [sel, setSel] = useState<string[]>([]);
  const [fresh, setFresh] = useState(false); // 这次重新读到了没有：没读到之前画的是上次的，先不能删

  useEffect(() => {
    let live = true;
    setList(cached<Volume[]>("volumes:" + host));
    setSizes(cached("volume-sizes:" + host));
    setError("");
    setFresh(false);
    api.volumes(host).then(async (r) => {
      if (!live) return;
      setList(remember("volumes:" + host, r.volumes));
      setFresh(true);
      if (r.volumes.length === 0) return;
      // Docker 要把每个卷数一遍才知道多大，慢：列表先显示，大小随后补上；查不到就显示“—”。
      const s = await api.volumeSizes(host).catch(() => ({ sizes: {} }));
      if (live) setSizes(remember("volume-sizes:" + host, s.sizes));
    }).catch((e) => { if (live) setError(e.message); });
    return () => { live = false; };
  }, [host, tick]);
  useEffect(() => setSel([]), [host]);

  const all = useMemo(() => list ?? [], [list]);
  // 还装着的应用的卷不在这里删：应用停用时没有容器，看起来像没人用。
  const free = (v: Volume) => v.usedBy.length === 0 && v.app !== "installed";
  const picked = sel.filter((n) => all.some((v) => v.name === n && free(v)));
  const anon = all.filter((v) => v.anonymous && free(v)).map((v) => v.name);
  const shown = useMemo(() => {
    const q = query.trim().toLowerCase();
    return all
      .filter((v) => filter === "all" || (filter === "used") === v.usedBy.length > 0)
      .filter((v) => !q || [v.name, v.project ?? "", ...v.usedBy.map((u) => u.name)].some((x) => x.toLowerCase().includes(q)));
  }, [all, filter, query]);
  const sorter = useSort(shown, {
    name: (v) => v.name.toLowerCase(),
    usage: (v) => v.usedBy.length,
    size: (v) => sizes?.[v.name],
    created: (v) => v.created,
  });
  const paged = usePaged(sorter.sorted, 10);
  const toggle = (n: string) => setSel(picked.includes(n) ? picked.filter((x) => x !== n) : [...picked, n]);
  const nUsed = all.filter((v) => v.usedBy.length > 0).length;
  const tabs: { key: Filter; label: string; n: number }[] = [
    { key: "all", label: t("全部"), n: all.length },
    { key: "used", label: t("使用中"), n: nUsed },
    { key: "unused", label: t("未使用"), n: all.length - nUsed },
  ];
  const usage = (v: Volume) => {
    const names = v.usedBy.map((u) => (u.running ? u.name : t("{name}（已停止）", { name: u.name })));
    return v.usedBy.length > 0
      ? <div className="cell-2"><span><span className="badge ok">{t("使用中")}</span></span><small className="mono ellipsis" title={names.join(", ")}>{names.slice(0, 2).join(", ")}{names.length > 2 ? ` +${names.length - 2}` : ""}</small></div>
      : <span className="badge neutral">{t("未使用")}</span>;
  };

  return (
    <div className="card">
      <div className="card-head wrap">
        <h2>{t("数据卷@@列表")}</h2>
        {all.length > 0 && <div className="row wrap" role="group" aria-label={t("按使用情况筛选")} style={{ gap: 4 }}>
          {tabs.map((x) => <button key={x.key} className={"tag" + (filter === x.key ? " on" : "")} aria-pressed={filter === x.key} onClick={() => { setFilter(x.key); paged.setPage(0); }}>{x.label}<span className="num" style={{ marginLeft: 6, opacity: 0.7 }}>{x.n}</span></button>)}
        </div>}
        <span className="grow" />
        {picked.length > 0 ? (
          <div className="row wrap" style={{ gap: 6 }}>
            <span className="muted">{t("已选 {n} 个", { n: picked.length })}</span>
            <button className="btn sm" disabled={!fresh} onClick={() => { onAct({ action: "volume-rm", volumes: picked }); setSel([]); }}><Trash2 />{t("删除")}</button>
            <button className="btn sm ghost" onClick={() => setSel([])}>{t("取消选择")}</button>
          </div>
        ) : anon.length > 1 && (
          <button className="btn sm" title={t("匿名卷是容器没指定名字时自动建的，删掉容器后常常留下来。删除前先确认里面没有要留的数据")} onClick={() => { setSel(anon.slice(0, 100)); setFilter("unused"); paged.setPage(0); }}><SquareCheck />{t("选中没人用的匿名卷")}<span className="btn-n">{anon.length}</span></button>
        )}
        {all.length > 0 && <div className="search" style={{ width: 240, maxWidth: "100%" }}>
          <Search />
          <input className="input" placeholder={t("搜索数据卷、项目或容器")} value={query} onChange={(e) => { setQuery(e.target.value); paged.setPage(0); }} aria-label={t("搜索数据卷")} />
        </div>}
      </div>
      {error ? <div className="card-body"><div className="note crit"><TriangleAlert /><span>{error}</span></div></div>
        : !list ? <div className="empty">{t("加载中…")}</div>
        : all.length === 0 ? <Empty icon={<Database />} title={t("还没有数据卷")} />
        : shown.length === 0 ? <Empty icon={<Search />} title={t("没有匹配的数据卷")} /> : (
        <div className="table-wrap">
          <table className="table img-table vol-table">
            <thead><tr>
              <th className="sel" aria-hidden="true" />
              <SortTh s={sorter} k="name">{t("数据卷")}</SortTh><SortTh s={sorter} k="usage" desc className="hide-sm">{t("使用情况")}</SortTh><SortTh s={sorter} k="size" desc>{t("大小")}</SortTh><SortTh s={sorter} k="created" desc className="hide-sm">{t("创建@@时间")}</SortTh><th className="act" aria-label={t("操作")} />
            </tr></thead>
            <tbody>
              {paged.rows.map((v) => {
                const why = v.usedBy.length > 0 ? t("正在被容器 {names} 使用：先删除这些容器（运行中、已停止的都算），才能删除这个数据卷", { names: v.usedBy.map((u) => u.name).join(", ") })
                  : v.app === "installed" ? t("属于应用 {name}：要连数据一起删，在“应用”页卸载并删除数据", { name: v.project ?? "" }) : "";
                const size = sizes?.[v.name];
                return (
                  <tr key={v.name}>
                    <td className="sel"><input type="checkbox" aria-label={t("选择 {name}", { name: label(v) })} disabled={!free(v)} title={why || undefined} checked={picked.includes(v.name)} onChange={() => toggle(v.name)} /></td>
                    <td className="vol-name">
                      <div className="mono ellipsis" style={{ fontWeight: 600 }} title={v.name}>{label(v)}</div>
                      {v.app === "installed" ? <AppBadge instance={v.project ?? ""} />
                        : v.app === "removed" ? <small className="muted" title={t("重新安装同名应用时会接着用这份数据")}>{t("应用 {name} 卸载后留下的", { name: v.project ?? "" })}</small>
                        : v.project ? <small className="muted ellipsis">{t("Compose 项目 {name}", { name: v.project })}</small>
                        : v.anonymous ? <small className="muted">{t("匿名卷")}</small> : null}
                      {v.device && <small className="mono muted ellipsis" title={v.device}>{v.device}</small>}
                      <div className="vol-use-sm">{usage(v)}</div>
                    </td>
                    <td className="hide-sm">{usage(v)}</td>
                    <td className="num">{size !== undefined ? bytes(size) : sizes ? "—" : "…"}</td>
                    <td className="hide-sm dim" title={v.created ? stamp(v.created * 1000) : undefined}>{ago(v.created && v.created * 1000)}</td>
                    <td className="act"><button className="btn ghost icon sm" title={why || t("删除数据卷")} aria-label={t("删除数据卷")} disabled={!fresh || !free(v)} onClick={() => onAct({ action: "volume-rm", volumes: [v.name] })}><Trash2 /></button></td>
                  </tr>
                );
              })}
            </tbody>
          </table>
          <Pager p={paged} />
        </div>
      )}
    </div>
  );
}
