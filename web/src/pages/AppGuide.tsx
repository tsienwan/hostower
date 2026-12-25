// 应用的上手指南：装好以后从哪里打开、初始账号是什么、接下来做哪几步。
// 内容来自应用清单（服务端按这个实例的参数渲染好），远端读回来的东西一律按纯文本显示。
import { Fragment, useEffect, useState } from "react";
import { Link } from "react-router-dom";
import { BookOpen, Brain, Copy, ExternalLink, Eye, Globe, Info, KeyRound, Network, TriangleAlert } from "lucide-react";
import { api, type AppGuide, type AppItem, type Host } from "../api";
import { fail, toast, useStore } from "../store";
import { Modal } from "../ui";
import { ts, useT } from "../i18n";

/** 浏览器里用来访问这台主机的地址：清单里的地址去掉账号和 SSH 端口；内置的本机用当前页面的地址。 */
export function browserHost(h?: Host): string {
  if (!h) return "";
  let a = h.addr.trim();
  if (h.executor === "local" || a === "localhost" || a === "127.0.0.1" || a === "") return window.location.hostname;
  a = a.replace(/^[^@]*@/, "");
  if (a.startsWith("[")) return a.replace(/\]:\d+$/, "]");
  if ((a.match(/:/g) ?? []).length === 1) a = a.replace(/:\d+$/, "");
  return a.includes(":") ? `[${a}]` : a;
}

export function guideUrl(h: Host | undefined, o: AppGuide["open"][number]): string {
  return `${o.scheme}://${o.addr || browserHost(h)}:${o.port}${o.path}`;
}

function copy(text: string, done: string) {
  navigator.clipboard?.writeText(text).then(() => toast(done)).catch(() => {});
}

/** 一段能复制的代码：短的（用户名、地址）跟在文字里，长的（命令）单独一行。 */
export function CopyCode({ code }: { code: string }) {
  const t = useT();
  const btn = <button className="btn ghost icon sm" title={t("复制")} aria-label={t("复制")} onClick={() => copy(code, t("已复制"))}><Copy /></button>;
  if (code.length <= 32) return <span className="guide-code"><code className="mono">{code}</code>{btn}</span>;
  return <span className="guide-code block"><code className="mono">{code}</code>{btn}</span>;
}

/** 指南里的一段文字：先翻译，再把反引号括起来的部分显示成能复制的代码。内容一律按纯文本渲染。 */
function GuideText({ text }: { text: string }) {
  const parts = ts(text).split("`");
  return <>{parts.map((p, i) => i % 2 ? <CopyCode key={i} code={p} /> : <Fragment key={i}>{p}</Fragment>)}</>;
}

export function AppGuideDialog({ host, instance, app, guide, onMemory, onClose }: { host: string; instance: string; app?: AppItem; guide: AppGuide; /** 长期记忆服务：去“记忆”里加人、接 Hermes。 */ onMemory?: () => void; onClose: () => void }) {
  const t = useT();
  const h = useStore((s) => s.hosts.find((x) => x.name === host));
  const [revealed, setRevealed] = useState<string | null>(null);
  const [fields, setFields] = useState<{ label: string; value: string }[]>([]);
  const [busy, setBusy] = useState(false);
  // 清单标了 private 的（里面是私人内容、又不限制试密码）：不提示怎么对公网开放。
  const isPrivate = !!guide.private;

  const reveal = () => {
    setBusy(true);
    api.appReveal(host, instance).then((r) => { setRevealed(r.output); setFields(r.fields ?? []); }).catch(fail).finally(() => setBusy(false));
  };
  // 清单标了 auto 的（比如一次性的初始化令牌）：打开指南就读一次，不用再点。
  useEffect(() => {
    if (guide.reveal?.auto) reveal();
  }, []);

  return (
    <Modal wide title={t("{app} 上手指南", { app: ts(app?.title) || instance })} onClose={onClose}
      footer={<>
        {app?.homepage && <a className="btn" href={app.homepage} target="_blank" rel="noopener noreferrer"><BookOpen />{t("官方文档")}</a>}
        <span className="grow" />
        {onMemory && <button className="btn" onClick={onMemory}><Brain />{t("打开“记忆”")}</button>}
        <button className="btn primary" onClick={onClose}>{t("知道了")}</button>
      </>}>
      <div className="col" style={{ gap: 16 }}>
        <div className="muted" style={{ fontSize: 12.5 }}>{t("实例 {instance} · 主机 {host}", { instance, host })}</div>

        {guide.open.length > 0 && (
          <section className="col" style={{ gap: 8 }}>
            <h3 className="guide-h"><Globe />{t("访问地址")}</h3>
            {guide.open.map((o, i) => {
              const url = guideUrl(h, o);
              return (
                <div key={i} className="guide-link">
                  <span className="muted">{ts(o.title)}</span>
                  <a className="mono" href={url} target="_blank" rel="noopener noreferrer">{url}<ExternalLink /></a>
                  <button className="btn ghost icon sm" title={t("复制地址")} aria-label={t("复制地址")} onClick={() => copy(url, t("已复制"))}><Copy /></button>
                </div>
              );
            })}
            {guide.open.some((o) => o.local) && (
              <div className="note warn"><TriangleAlert /><span>
                {t("这个应用只在主机本机（127.0.0.1）监听，上面的地址从外面打不开。")}
                {isPrivate ? t("它不适合对公网开放，打开的办法写在下面的步骤里。") : <>
                  <Link to={`/hosts/${encodeURIComponent(host)}?tab=network&port=${guide.open[0].port}`}>{t("给它配一个域名（反向代理）")}</Link>
                  {t("，或者在“修改设置”里把监听地址改成 0.0.0.0。")}
                </>}
              </span></div>
            )}
            {guide.open.some((o) => o.addr) && (
              <div className="note"><Network /><span>
                {isPrivate
                  ? t("这个应用只在隧道地址 {addr} 上监听：在加入了同一个 Tailscale 网络（或连着 WireGuard）的设备上能打开上面的地址。", { addr: guide.open.find((o) => o.addr)!.addr! })
                  : t("这个应用只在隧道地址 {addr} 上监听：在加入了同一个 Tailscale 网络（或连着 WireGuard）的设备上能打开上面的地址；要从公网用域名访问，在另一台主机的“网络”页加一个反向代理站点，转发到这个地址。", { addr: guide.open.find((o) => o.addr)!.addr! })}
              </span></div>
            )}
            {!isPrivate && guide.open.some((o) => !o.local && !o.addr) && (
              <div className="hint">{t("打不开时先看主机防火墙和云服务商的安全组有没有放行这个端口（主机页的“网络”里可以放行）。")}</div>
            )}
          </section>
        )}

        {(guide.account || guide.reveal) && (
          <section className="col" style={{ gap: 8 }}>
            <h3 className="guide-h"><KeyRound />{t("初始账号")}</h3>
            {guide.account && <div><GuideText text={guide.account} /></div>}
            {guide.reveal && (
              <>
                <div><button className="btn" disabled={busy} onClick={reveal}><Eye />{busy ? t("读取中…") : ts(guide.reveal.title)}</button></div>
                {revealed !== null && fields.length > 0 && (
                  <>
                    {fields.map((f) => (
                      <div key={f.label} className="guide-link">
                        <span className="muted">{ts(f.label)}</span>
                        <code className="mono guide-value">{f.value}</code>
                        <button className="btn ghost icon sm" title={t("复制")} aria-label={t("复制")} onClick={() => copy(f.value, t("已复制"))}><Copy /></button>
                      </div>
                    ))}
                    <details className="guide-raw"><summary className="muted">{t("原始输出")}</summary><pre className="guide-out mono">{revealed}</pre></details>
                  </>
                )}
                {revealed !== null && fields.length === 0 && (revealed
                  ? <div className="row" style={{ gap: 8, alignItems: "center" }}>
                      <pre className="guide-out mono" style={{ flex: 1, minWidth: 0 }}>{revealed}</pre>
                      <button className="btn ghost icon sm" title={t("复制")} aria-label={t("复制")} onClick={() => copy(revealed.trim(), t("已复制"))}><Copy /></button>
                    </div>
                  : <div className="note warn"><TriangleAlert /><span>{t("主机上没有读到。")}{guide.reveal.hint ? <GuideText text={guide.reveal.hint} /> : ""}</span></div>)}
                {revealed === null && <div className="hint">{t("这是一次只读查询：从主机上读出来直接显示在这里，不会保存到塔台。")}</div>}
              </>
            )}
          </section>
        )}

        {guide.steps.length > 0 && (
          <section className="col" style={{ gap: 8 }}>
            <h3 className="guide-h"><Info />{t("接下来")}</h3>
            <ol className="guide-steps">{guide.steps.map((s, i) => <li key={i}><GuideText text={s} /></li>)}</ol>
          </section>
        )}
      </div>
    </Modal>
  );
}
