// 应用市场。这一页没有自己的执行通道：目录是内置的清单，“已安装”是只读查询，
// 安装、更新、启停、卸载都生成请求，走和手敲命令相同的判级与审批。批量操作是一个请求、一次审批。
import { useEffect, useMemo, useRef, useState } from "react";
import { useSearchParams } from "react-router-dom";
import { Download, Search, ExternalLink, ShieldAlert, TriangleAlert } from "lucide-react";
import { api, type AppItem, type Req } from "../api";
import { fail, useStore } from "../store";
import { Empty } from "../ui";
import { cached, remember } from "../cache";
import { ts, useT } from "../i18n";
import { EnvMatrix } from "./HostEnv";
import { InstallDialog } from "./AppInstall";
import { Installed } from "./AppInstalled";
import { AppIcon, typeLabel } from "./AppShared";

// 已经为哪些安装请求自动打开过上手指南（这次打开页面期间）。
const guidedReqs = new Set<string>();

export function AppsPage() {
  const t = useT();
  const [sp, setSp] = useSearchParams();
  // “已安装”最常用，排在最前、默认打开；目录和环境用 ?tab= 指定。
  const tab = sp.get("tab") === "catalog" ? "catalog" : sp.get("tab") === "env" ? "env" : "installed";
  const [catalog, setCatalog] = useState<AppItem[] | null>(() => cached<AppItem[]>("apps:catalog") ?? null);
  // 分类和目录是同一个接口给的，要一起画。快速跳转只记下了目录：这时从目录里取分类（目录本来就按分类的先后排）。
  const [categories, setCategories] = useState<string[]>(() => cached<string[]>("apps:categories") ?? [...new Set((catalog ?? []).map((a) => a.category))]);
  const [catalogErr, setCatalogErr] = useState("");
  const [installing, setInstalling] = useState<AppItem | null>(null);
  const [installHost, setInstallHost] = useState("");

  useEffect(() => {
    api.apps().then((r) => { setCatalog(remember("apps:catalog", r.apps)); setCategories(remember("apps:categories", r.categories)); })
      .catch((e) => { setCatalogErr(e instanceof Error ? e.message : String(e)); fail(e); });
  }, []);
  const byName = useMemo(() => new Map((catalog ?? []).map((a) => [a.name, a])), [catalog]);
  // 从主机的“环境”页点“安装”过来（?install=应用&host=主机）：直接打开安装框并选好那台主机。
  const wantInstall = sp.get("install");
  useEffect(() => {
    const a = wantInstall ? byName.get(wantInstall) : undefined;
    if (!a) return;
    setInstallHost(sp.get("host") ?? "");
    setInstalling(a);
    setSp({ tab: "catalog" }, { replace: true });
  }, [wantInstall, byName]); // eslint-disable-line react-hooks/exhaustive-deps
  // 在应用页上等到安装完成（批准后回到这一页，或者别处批准的）：切到“已安装”，打开它的上手指南。
  // 只认两种“刚装好”：在这一页上亲眼看着它从未结束变成结束；或者它刚结束不久（刚回到这一页时可能已经结束了）。
  // 之前没见过的请求不算刚结束：页面重新加载、请求列表还没取回来、断线重连后整份重取时，列表里早就装好的请求都是“没见过”的，
  // 把它们当成刚装好会让人一点开应用页就莫名弹出上手指南。每个请求只打开一次。
  const reqs = useStore((s) => s.requests);
  const seenReqs = useRef<Map<string, string> | null>(null);
  useEffect(() => {
    const prev = seenReqs.current;
    seenReqs.current = new Map(reqs.map((r) => [r.id, r.state]));
    // 从请求详情返回“记忆”时，刚装好的其他应用不应把当前弹窗换成上手指南。
    if (sp.has("memory")) return;
    const recent = (r: Req) => !!r.finishedAt && Date.now() - Date.parse(r.finishedAt) < 90_000;
    const fresh = (r: Req) => {
      const was = prev?.get(r.id);
      return was !== undefined ? was !== "done" : recent(r);
    };
    // 来源标记“app:”只用在安装上（服务端 internal/gateway/apps.go 的 appInstall；修改设置是 app-config:、统一登录是 app-sso:）。
    const r = reqs.find((x) => x.state === "done" && x.snippet?.startsWith("app:") && fresh(x) && !guidedReqs.has(x.id));
    const tg = r?.targets.find((x) => x.state === "ok");
    if (!r || !tg) return;
    guidedReqs.add(r.id);
    setSp({ tab: "installed", host: tg.host, app: r.snippet!.slice(4).split("@")[0] }, { replace: true });
  }, [reqs]); // eslint-disable-line react-hooks/exhaustive-deps

  return (
    <>
      <div className="topbar">
        <h1>{t("应用")}</h1>
        <div className="tabs" role="tablist">
          <button role="tab" aria-selected={tab === "installed"} className={"tab" + (tab === "installed" ? " active" : "")} onClick={() => setSp({})}>{t("已安装")}</button>
          <button role="tab" aria-selected={tab === "catalog"} className={"tab" + (tab === "catalog" ? " active" : "")} onClick={() => setSp({ tab: "catalog" })}>{t("应用目录")}</button>
          <button role="tab" aria-selected={tab === "env"} className={"tab" + (tab === "env" ? " active" : "")} onClick={() => setSp({ tab: "env" })}>{t("环境")}</button>
        </div>
      </div>
      <div className="content">
        <div className="page">
          <p className="lede">{t("安装、更新、启停和卸载都会变成请求：先看到每台主机上实际要执行的命令、要写进主机的 compose 文件和风险等级，批准后才执行。应用要的权限由判级引擎看实际内容决定，不由清单自己说了算。")}</p>
          {tab === "catalog"
            ? <Catalog apps={catalog} err={catalogErr} categories={categories} onInstall={(a) => { setInstallHost(""); setInstalling(a); }} />
            : tab === "env" ? <EnvMatrix />
            : <Installed byName={byName} catalogReady={!!catalog || !!catalogErr} />}
        </div>
      </div>
      {installing && <InstallDialog app={installing} initialHost={installHost} onClose={() => setInstalling(null)} />}
    </>
  );
}

// ---------- 目录 ----------

function Catalog({ apps, err, categories, onInstall }: { apps: AppItem[] | null; err: string; categories: string[]; onInstall: (a: AppItem) => void }) {
  const t = useT();
  const owner = useStore((s) => s.boot?.user?.role === "owner");
  const [cat, setCat] = useState("");
  const [query, setQuery] = useState("");
  const shown = (apps ?? []).filter((a) => (!cat || a.category === cat) &&
    (!query.trim() || [a.name, a.title, ts(a.title), ts(a.summary)].some((x) => x.toLowerCase().includes(query.trim().toLowerCase()))));
  return (
    <>
      <div className="row wrap" style={{ gap: 8 }}>
        <div className="row wrap" role="group" aria-label={t("按分类筛选")} style={{ gap: 4 }}>
          <button className={"tag" + (cat === "" ? " on" : "")} onClick={() => setCat("")}>{t("全部")}</button>
          {categories.map((c) => <button key={c} className={"tag" + (cat === c ? " on" : "")} onClick={() => setCat(c)}>{ts(c)}</button>)}
        </div>
        <span className="grow" />
        <div className="search" style={{ width: 240, maxWidth: "100%" }}>
          <Search />
          <input className="input" placeholder={t("搜索应用")} aria-label={t("搜索应用")} value={query} onChange={(e) => setQuery(e.target.value)} />
        </div>
      </div>
      {!apps ? (err ? <div className="note crit"><TriangleAlert /><span>{ts(err)}</span></div> : <div className="card"><div className="empty">{t("加载中…")}</div></div>)
        : shown.length === 0 ? <div className="card"><Empty icon={<Search />} title={t("没有匹配的应用")} /></div>
        : (
          <div className="app-grid">
            {shown.map((a) => (
              <div key={a.name} className="card app-card">
                <div className="row" style={{ gap: 12, alignItems: "flex-start" }}>
                  <AppIcon app={a} />
                  <div className="grow" style={{ minWidth: 0 }}>
                    <div className="app-title">{ts(a.title)}</div>
                    <div className="row wrap" style={{ gap: 4, marginTop: 4 }}>
                      <span className="badge neutral">{ts(a.category)}</span>
                      <span className="badge neutral">{t(typeLabel[a.type])}</span>
                      {a.preview && <span className="badge warn">{t("预览版")}</span>}
                    </div>
                  </div>
                </div>
                <div className="app-summary">{ts(a.summary)}</div>
                {a.permissions.length > 0 && (
                  <div className="app-perm"><ShieldAlert /><span>{t("需要宿主机级权限，安装是高危操作（L2）：")}{[...new Set(a.permissions.map((p) => ts(p.reason)))].join(t("；"))}</span></div>
                )}
                <div className="row app-foot">
                  <span className="muted mono" style={{ fontSize: 12 }}>{a.npm ? a.npm.package : ""} {a.npm?.version ?? a.version}</span>
                  <span className="grow" />
                  {a.homepage && <a className="btn ghost icon sm" href={a.homepage} target="_blank" rel="noopener noreferrer" title={t("官方文档")} aria-label={t("官方文档")}><ExternalLink /></a>}
                  <button className="btn primary sm" disabled={a.name === "aleph-search" && !owner} title={a.name === "aleph-search" && !owner ? t("只有所有者可以执行这个操作") : undefined} onClick={() => onInstall(a)}><Download />{t("安装")}</button>
                </div>
              </div>
            ))}
          </div>
        )}
    </>
  );
}
