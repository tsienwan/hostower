// 主机网络页的“SSH 登录”卡片：面板用长期密钥还是短期证书登录这台主机。
// 这里只读状态；开启、停用、移除和加回原来的密钥都变成请求，走判级和审批（都是 L2）。
import { useCallback, useEffect, useState } from "react";
import { KeyRound, RefreshCw, TriangleAlert } from "lucide-react";
import { api, type SSHCertAction, type SSHCertStatus } from "../api";
import { fail, onHost, toast, useRequestFinished, useStore } from "../store";
import { useCached } from "../cache";
import { ts, useT } from "../i18n";
import { PlanDialog, ReqLink, activeReq } from "./NetShared";

export function SSHCertCard({ host }: { host: string }) {
  const t = useT();
  const reqs = useStore((s) => s.requests);
  // 第一次的状态由网络页先读进缓存（见 NetworkPanel 的 readCert），这张卡片才能和前后两张一起出现。
  const [st, setSt] = useCached<SSHCertStatus>("sshcert:" + host);
  const [dialog, setDialog] = useState<SSHCertAction | null>(null);
  const [busy, setBusy] = useState(false);

  // 读不到时留着上次的，不把卡片撤掉；要改什么都会先由服务端按现状重新预览。
  const load = useCallback(() => { api.hostSSHCert(host).then(setSt).catch(() => {}); }, [host, setSt]);
  useEffect(() => { load(); }, [load]);
  useRequestFinished(load, onHost(host));

  // 面板自己所在的主机、不是用 SSH 连接的主机用不了证书：不显示这张卡片。
  if (!st || !st.supported) return null;

  const req = activeReq(reqs, host, (i) => i.includes("SSH 短期证书") || i.includes("SSH 密钥"));
  const on = st.state === "on";
  const leaving = st.state === "leaving";
  const byCert = st.method === "cert";
  const reconnect = () => {
    setBusy(true);
    api.hostReconnect(host).then(() => { toast(t("已断开，正在重新登录")); setTimeout(load, 4000); }).catch(fail).finally(() => setBusy(false));
  };

  return (
    <div className="card">
      <div className="card-head wrap">
        <h2><KeyRound size={16} style={{ verticalAlign: -2, marginRight: 6 }} />{t("SSH 登录")}</h2>
        {leaving ? <span className="badge warn">{t("正在停用短期证书")}</span>
          : !on ? <span className="badge neutral">{t("长期密钥")}</span>
          : byCert ? <span className="badge ok">{t("短期证书")}</span>
          : st.method === "key" ? <span className="badge warn">{t("已开启，这次登录用的还是密钥")}</span>
          : <span className="badge neutral">{t("已开启，下一次登录时生效")}</span>}
        <span className="grow" />
        {req ? <ReqLink req={req} running={t("执行中")} /> : <>
          {(on || leaving) && <button className="btn sm" onClick={reconnect} disabled={busy} title={t("断开到这台主机的连接再重新登录；正在这台主机上跑的命令会中断")}><RefreshCw className={busy ? "spin" : ""} />{t("重新连接")}</button>}
          {!on && <button className="btn primary sm" onClick={() => setDialog("enable")}>{leaving ? t("重新开启") : t("开启短期证书")}</button>}
          {on && <button className="btn sm" onClick={() => setDialog("dropkey")} disabled={!byCert} title={byCert ? undefined : t("要先用证书连上：开启的请求执行完后点“重新连接”")}>{t("移除原来的密钥")}</button>}
          {on && <button className="btn sm" onClick={() => setDialog("restorekey")}>{t("加回原来的密钥")}</button>}
          {on && <button className="btn sm" onClick={() => setDialog("disable")}>{t("停用短期证书")}</button>}
        </>}
      </div>
      <div className="card-body">
        <p className="dim" style={{ margin: 0 }}>{leaving
          ? t("面板仍然先试证书，等用密钥登录成功之后才真正停用，所以不会连不上。停用的请求执行完后点“重新连接”。")
          : on ? t("面板每次登录这台主机都现签一张 {n} 分钟有效的证书，用完就丢。证书没通过时会退回原来的密钥。", { n: st.minutes })
          : t("面板现在用凭据里那把长期有效的密钥登录这台主机。开启后，每次登录都现签一张 {n} 分钟有效的证书，用完就丢；主机只需要信任面板的签发密钥（CA）。", { n: st.minutes })}</p>
        {on && st.method === "key" && <div className="note warn" style={{ marginTop: 12 }}><TriangleAlert /><span>
          {st.certError ? <>{t("证书没通过：")}{ts(st.certError)}</> : t("这条连接是开启之前建立的。")}
          {" "}{t("开启的请求执行完后点“重新连接”，面板会用证书重新登录。")}</span></div>}
        {st.fingerprint && (on || leaving) && <div className="sshcert-fp"><span>{t("面板的 CA 指纹")}</span><code>{st.fingerprint}</code></div>}
      </div>
      {dialog && <SSHCertDialog host={host} action={dialog} onClose={() => { setDialog(null); load(); }} />}
    </div>
  );
}

function SSHCertDialog({ host, action, onClose }: { host: string; action: SSHCertAction; onClose: () => void }) {
  const t = useT();
  const title = action === "enable" ? t("给 {host} 开启 SSH 短期证书登录", { host })
    : action === "disable" ? t("停用 {host} 的 SSH 短期证书登录", { host })
    : action === "dropkey" ? t("从 {host} 上移除原来的 SSH 密钥", { host })
    : t("把原来的 SSH 密钥加回 {host}", { host });
  return (
    <PlanDialog title={title} onClose={onClose} send={(preview) => api.hostSSHCertAction(host, { action, preview })}>
      {action === "enable" && <>
        <p className="dim" style={{ marginTop: 0 }}>{t("在主机上写入面板 CA 的公钥，让 sshd 信任它（在 /etc/ssh/sshd_config.d 里加一个片段），检查配置后重新读取。只多开一条登录的路：原来的密钥照样能用，已经登录的连接不受影响。")}</p>
        <div className="note"><TriangleAlert /><span>{t("需要 OpenSSH 8.2 或更新，登录账号是 root 或有免密 sudo。主机的时钟要准：证书只有几分钟有效。")}</span></div>
      </>}
      {action === "disable" && <p className="dim" style={{ marginTop: 0 }}>{t("撤掉主机上的 CA。命令会先确认原来的密钥还在 authorized_keys 里；不在就什么都不改，免得面板连不上。")}</p>}
      {action === "dropkey" && <>
        <p className="dim" style={{ marginTop: 0 }}>{t("从 ~/.ssh/authorized_keys 里删掉面板原来那把密钥，别的公钥不动。之后面板只能用短期证书登录这台主机。")}</p>
        <div className="note warn"><TriangleAlert /><span>{t("移除之后，面板的签发密钥就是登录这台主机的唯一凭据。它在数据目录的凭据库里，备份数据目录时会一起备份；丢了它，或者恢复到没有它的旧备份，就只能从主机的控制台进去把密钥加回去。")}</span></div>
      </>}
      {action === "restorekey" && <p className="dim" style={{ marginTop: 0 }}>{t("把面板原来那把密钥加回 ~/.ssh/authorized_keys。已经在里面就不会重复加。")}</p>}
    </PlanDialog>
  );
}
