import { useCallback, useEffect, useState } from "react";
import { Link } from "react-router-dom";
import { RefreshCw, ShieldAlert, ShieldCheck, ShieldQuestion } from "lucide-react";
import { api, type HostLogins } from "../api";
import { useCached } from "../cache";
import { useT } from "../i18n";

/** 主机详情页的“登录记录”：现在谁登录着、最近的登录、sshd 日志里的失败记录。只读查询，主机上的内容都按纯文本显示。 */
export function LoginsCard({ host, online }: { host: string; online: boolean }) {
  const t = useT();
  const [data, setData] = useCached<HostLogins>("logins:" + host); // 切回概览时先显示上次的，后台再读
  const [err, setErr] = useState("");
  const [busy, setBusy] = useState(false);
  const load = useCallback(() => {
    setBusy(true);
    api.hostLogins(host).then((d) => { setData(d); setErr(""); }).catch((e) => setErr(String(e?.message ?? e))).finally(() => setBusy(false));
  }, [host, setData]);
  useEffect(() => { setErr(""); if (online) load(); }, [host, online, load]);

  const panel = <span className="badge neutral" title={t("来源地址就是 Hostower 连这台主机用的地址，多半是在面板上开的终端")}>{t("来自面板")}</span>;
  return (
    <div className="card">
      <div className="card-head">
        <h2>{t("登录记录")}</h2>
        {/* 离线时不写：手上的是上次的数，不能说成“现在” */}
        {online && data && <span className="muted">{t("现在登录着 {n} 个会话", { n: data.sessions.length })}</span>}
        <span className="grow" />
        <button className="btn icon" disabled={busy || !online} onClick={load} title={t("刷新")} aria-label={t("刷新")}><RefreshCw className={busy ? "spin" : ""} /></button>
      </div>
      {!online ? <div className="empty sm"><span>{t("主机离线，读不了登录记录")}</span></div>
        : err ? <div className="empty sm"><span>{t("读不到登录记录：{err}", { err })}</span></div>
        : !data ? <div className="empty sm"><span>{t("加载中…")}</span></div> : (
          <>
            <div className="card-body logins-failed">
              <div>
                <small className="muted">{data.failedSrc === "file" ? t("登录日志最后 5000 行里的失败记录") : t("最近 24 小时的失败记录")}</small>
                <div className="row" style={{ gap: 8 }}>
                  <strong className="num" style={{ fontSize: 20 }}>{data.failed}</strong>
                  <span className={"badge " + (data.failed === 0 ? "ok" : data.failed >= 100 ? "warn" : "neutral")}>{data.failed === 0 ? t("没有") : data.failed >= 100 ? t("较多") : t("少量")}</span>
                </div>
                <small className="muted">{t("按 sshd 日志里的条数算，一次尝试可能不止一条")}</small>
              </div>
              <div>
                <small className="muted">{t("这些尝试能不能进来")}</small>
                <ul className="logins-risk">
                  {!data.ssh ? (
                    <li><ShieldQuestion className="muted" /><span className="muted">{t("读不到 sshd 生效的配置（要免密 sudo），没法判断")}</span></li>
                  ) : !data.ssh.password && !data.ssh.interactive ? (
                    <li><ShieldCheck className="ok" /><span>{t("SSH 只认密钥，猜密码进不来")}</span></li>
                  ) : (
                    <li title={t("确认自己能用密钥登录后，在 sshd 配置里把 PasswordAuthentication 和 KbdInteractiveAuthentication 设为 no，再重载 sshd")}>
                      <ShieldAlert className="warn" /><span>{t("SSH 还接受密码登录，弱密码可能被猜中")}</span>
                    </li>
                  )}
                  {data.ssh?.rootLogin === "yes" && (data.ssh.password || data.ssh.interactive) && (
                    <li><ShieldAlert className="warn" /><span>{t("root 也能用密码登录")}</span></li>
                  )}
                  {data.fail2ban === "active" ? (
                    <li><ShieldCheck className="ok" /><span>{t("Fail2ban 在运行，会封掉反复失败的地址")}</span></li>
                  ) : data.fail2ban ? (
                    <li>
                      <ShieldQuestion className="muted" />
                      <span>{data.fail2ban === "none" ? t("没装 Fail2ban") : t("Fail2ban 装了但没在运行")}</span>
                      <Link className="btn ghost sm" to={`/hosts/${encodeURIComponent(host)}?tab=network#fail2ban`}>{data.fail2ban === "none" ? t("去安装") : t("去看看")}</Link>
                    </li>
                  ) : null}
                </ul>
              </div>
              {data.failedTop.length > 0 && (
                <div>
                  <small className="muted">{t("失败最多的来源")}</small>
                  <div className="logins-top">
                    {data.failedTop.map((f) => <span key={f.ip} className="mono">{f.ip} <span className="muted num">× {f.count}</span></span>)}
                  </div>
                </div>
              )}
            </div>
            {data.recent.length === 0 ? <div className="empty sm"><span>{t("没有登录记录")}</span></div> : (
              <div className="table-wrap">
                <table className="table">
                  <thead><tr><th>{t("用户")}</th><th>{t("来源")}</th><th>{t("终端")}</th><th>{t("登录时间（主机时区）")}</th><th></th></tr></thead>
                  <tbody>
                    {data.recent.map((l, i) => (
                      <tr key={i}>
                        <td className="mono">{l.user}</td>
                        <td className="mono">{l.from || <span className="muted">{t("本地")}</span>} {l.panel && panel}{l.new && <span className="badge warn" title={t("最近 7 天才第一次有人从这个来源登录这台主机。不是你自己的话，马上换掉这个账号的密钥和密码")}><ShieldAlert />{t("第一次出现")}</span>}</td>
                        <td className="mono muted">{l.tty}</td>
                        <td className="num">{l.at || "—"}</td>
                        <td>{l.still && <span className="badge ok">{t("还在线")}</span>}</td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              </div>
            )}
          </>
        )}
    </div>
  );
}
