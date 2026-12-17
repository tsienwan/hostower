import { useEffect, useRef, useState } from "react";
import { Link, useNavigate } from "react-router-dom";
import { Eye, RefreshCw, TriangleAlert } from "lucide-react";
import { api, type AppExposeBody, type AppExposeCheck } from "../api";
import { fail, useStore } from "../store";
import { Select } from "../controls";
import { Check } from "./NetShared";
import { LevelBadge, Modal } from "../ui";
import { afterSubmit } from "../quick";
import { ts, useT } from "../i18n";
import { MigrateRoute } from "./AppMigrate";

// 用另一台主机的域名公开一个应用：选入口主机、填域名，服务端排出分步请求（改监听地址 → 在入口主机上加站点），批准一次。
// 两台主机之间要先有隧道；检查、渲染步骤、判级都在服务端，这里只负责说清楚会做什么。

const domainRe = /^([a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?\.)+[a-z]{2,63}$/;

export function AppExposeDialog({ host, instance, title, onClose }: { host: string; instance: string; title: string; onClose: () => void }) {
  const t = useT();
  const nav = useNavigate();
  const hosts = useStore((s) => s.hosts);
  const others = hosts.filter((h) => h.name !== host);
  const [entry, setEntry] = useState("");
  const [domain, setDomain] = useState("");
  const [check, setCheck] = useState<AppExposeCheck | null>(null);
  const [checking, setChecking] = useState(false);
  const [error, setError] = useState("");
  const [preview, setPreview] = useState<AppExposeCheck | null>(null);
  const [busy, setBusy] = useState(false);
  const [setURL, setSetURL] = useState(true);
  const seq = useRef(0);
  const d = domain.trim().toLowerCase();
  const domainOk = domainRe.test(d);

  // 换了入口主机就重新检查两台主机（只读）：有没有隧道、入口主机上有没有 Caddy、443 是不是由 nginx 分流。
  useEffect(() => {
    if (!entry) return;
    const n = ++seq.current;
    setChecking(true); setError(""); setCheck(null); setPreview(null);
    api.appExpose({ host, instance, entry, domain: "", mode: "check" })
      .then((r) => { if (n === seq.current) setCheck(r.check ?? null); })
      .catch((e) => { if (n === seq.current) setError(e instanceof Error ? e.message : String(e)); })
      .finally(() => { if (n === seq.current) setChecking(false); });
  }, [host, instance, entry]);
  useEffect(() => { setPreview(null); }, [d, setURL]);

  const body = (mode: AppExposeBody["mode"]): AppExposeBody => ({ host, instance, entry, domain: d, mode, publicUrl: !!check?.public && setURL });
  const doPreview = async () => {
    setBusy(true); setError("");
    try {
      const r = await api.appExpose(body("preview"));
      setPreview(r.check?.steps ? r.check : null);
    } catch (e) { setError(e instanceof Error ? e.message : String(e)); } finally { setBusy(false); }
  };
  const submit = async () => {
    setBusy(true);
    try {
      const r = await api.appExpose(body("submit"));
      onClose();
      if (r.request) await afterSubmit(nav, [r.request], { watch: true });
    } catch (e) { fail(e); } finally { setBusy(false); }
  };
  const ready = !!check && !checking && domainOk;
  const via = check?.via === "tailscale" ? "Tailscale" : "WireGuard";
  const noTunnel = error.includes("还没有隧道");

  return (
    <Modal wide title={t("用另一台主机的域名公开 {name}", { name: title })} onClose={onClose}
      footer={<>
        <button className="btn" onClick={onClose}>{t("取消")}</button>
        <button className="btn" onClick={doPreview} disabled={busy || !ready}><Eye />{t("预览")}</button>
        <button className="btn primary" onClick={submit} disabled={busy || !ready || !preview}>{t("提交")}</button>
      </>}>
      <div className="hint">{t("应用留在这台主机上，外面经入口主机的域名打开它：入口主机负责 HTTPS 证书，再经隧道转过来。应用的面板端口改成只在隧道里监听，不再对公网开放。所有步骤合成一个请求，批准一次；中途失败会退回原来的样子。")}</div>
      <MigrateRoute mode={!entry ? "idle" : checking ? "probe" : error ? "failed" : check ? "ready" : "idle"}
        srcOn={entry ? undefined : "busy"} dstOn={!entry ? undefined : checking ? "busy" : check ? "ok" : undefined}
        src={<><span className="muted">{t("应用所在的主机")}</span><b className="mono ellipsis">{host}</b><span className="mig-state mono">{instance}</span></>}
        dst={<><label className="muted" htmlFor="exp-entry">{t("入口主机")}</label>
          <Select id="exp-entry" mono value={entry} placeholder={others.length ? t("选择主机") : t("没有别的主机")} onChange={setEntry} options={others.map((h) => ({ value: h.name, label: h.name }))} />
          <span className="mig-state">{!entry ? t("选一台有域名、对外提供网站的主机") : checking ? t("正在检查…") : error ? t("现在还不能公开") : check ? t("经 {via} 连通", { via }) : ""}</span></>} />
      {error && <div className="note crit"><TriangleAlert /><span>{ts(error)}{noTunnel && <>{" "}<Link to={`/hosts/${encodeURIComponent(host)}?tab=network`} style={{ color: "var(--accent)" }}>{t("去网络页")}</Link></>}</span></div>}
      {entry && checking && <div className="note"><RefreshCw className="spin" /><span>{t("正在检查两台主机（只读）：隧道、入口主机上的 Caddy 和 443 端口…")}</span></div>}
      {check && (
        <>
          <div className="field"><label htmlFor="exp-domain">{t("域名")}</label>
            <input id="exp-domain" className="input mono" value={domain} onChange={(e) => setDomain(e.target.value)} placeholder="app.example.com" spellCheck={false} autoComplete="off" />
            <span className="hint">{t("先把这个域名解析到 {entry} 的公网地址，Caddy 才能申请证书。", { entry })}</span>
          </div>
          <ul className="muted" style={{ margin: 0, paddingLeft: 18, fontSize: 13, lineHeight: 1.7 }}>
            <li>{check.bind === check.tunnel
              ? t("{name} 已经只在隧道地址 {addr} 上监听，不用改。", { name: title, addr: check.tunnel })
              : t("{name} 的监听地址从 {from} 改成隧道地址 {addr}（会重建一次容器，数据不受影响）。", { name: title, from: check.bind, addr: check.tunnel })}</li>
            {check.retarget?.map((s) => <li key={s}>{t("{host} 上的站点 {site} 原来转发到 {from}，监听地址改了以后会连不上：一起改成转发到 {addr}。", { host, site: s, from: `${check.bind}:${check.port}`, addr: `${check.tunnel}:${check.port}` })}</li>)}
            <li>{t("在 {entry} 上用 Caddy 添加站点 {domain}，经 {via} 转到 {addr}。", { entry, domain: d || "app.example.com", via, addr: `${check.tunnel}:${check.port}` })}</li>
            {check.sni && <li>{t("{entry} 的 443 端口由 nginx 按域名分流：站点放在 Caddy 的端口上，并在分流表里加一行这个域名。", { entry })}</li>}
            <li>{t("完成后“打开面板”会自动用 {url}。", { url: "https://" + (d || "app.example.com") })}</li>
          </ul>
          {!!check.manual?.length && <div className="note warn"><TriangleAlert /><span>{t("{host} 上这些站点改完以后会连不上，要自己到网络页把转发目标改成 {addr}：", { host, addr: `${check.tunnel}:${check.port}` })}{check.manual.map((m) => <span key={m}><br />{ts(m)}</span>)}</span></div>}
          {check.public && <div className="field"><label>{t("对外地址")}</label>
            <Check checked={setURL} onChange={setSetURL}>{t("同时把 {name} 的对外地址改成 {url}", { name: title, url: "https://" + (d || "app.example.com") })}</Check>
            <span className="hint">{check.public.current
              ? t("现在是 {url}。这个应用只认一个对外地址：Passkey、登录 Cookie 和分享链接都按它生成，从别的地址打开时这些会用不了。不改的话，新域名只能打开页面。", { url: check.public.current })
              : t("这个应用只认一个对外地址：Passkey、登录 Cookie 和分享链接都按它生成，从别的地址打开时这些会用不了。")}</span></div>}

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
