// 登录着面板的设备：是什么设备、从哪里来、什么时候登录和最近使用，可以单独退出某一个。
// 设备名是服务端从浏览器自报的 User-Agent 看出来的，只给人看；一律按纯文本渲染。
import { useCallback, useEffect, useState } from "react";
import { LogOut, Monitor, Smartphone } from "lucide-react";
import { api, type PanelSession } from "../api";
import { useCached } from "../cache";
import { askConfirm } from "../dialogs";
import { useT } from "../i18n";
import { fail, toast } from "../store";
import { ago, stamp } from "../ui";

const methodNames: Record<string, string> = {
  passkey: "Passkey", password: "密码", "password+totp": "密码 + 动态码", oidc: "单点登录", dev: "开发模式",
};

export function SessionsCard({ settled }: { settled: (card: string) => void }) {
  const t = useT();
  const [list, setList] = useCached<PanelSession[]>("security.sessions");
  const [fresh, setFresh] = useState(false); // 这次打开以后读到过
  const [busy, setBusy] = useState(false);
  const load = useCallback(() => api.sessions().then((r) => { setList(r.sessions); setFresh(true); }).catch(fail).finally(() => settled("sessions")), [setList, settled]);
  useEffect(() => { load(); }, [load]);
  if (!list) return null;

  const name = (s: PanelSession) => s.device || s.ua.slice(0, 80) || t("还不知道是什么设备");
  const end = async (s: PanelSession) => {
    if (!(await askConfirm(t("让“{name}”退出登录？它要重新登录才能再用面板。", { name: name(s) }), { danger: true, confirmLabel: t("退出") }))) return;
    setBusy(true);
    try { await api.endSession(s.id); toast(t("已退出")); } catch (e) { fail(e); } finally { await load(); setBusy(false); }
  };
  return (
    <div className="card">
      <div className="card-head"><h2>{t("登录着的设备")}</h2><span className="muted num">{list.length}</span></div>
      <div className="card-body">
        {list.map((s) => (
          <div key={s.id} className="session-row">
            {/iPhone|iPad|Android/.test(s.device) ? <Smartphone className="muted" /> : <Monitor className="muted" />}
            <div className="session-main">
              <div className="session-name"><span title={s.ua || undefined}>{name(s)}</span>{s.current && <span className="badge ok">{t("当前这个")}</span>}</div>
              <div className="setting-desc">
                {s.seenIp && <><span className="mono">{s.seenIp}</span>{s.seenIp !== s.ip && t("（登录时是 {ip}）", { ip: s.ip })} · </>}
                {t(methodNames[s.method] ?? s.method)} · <span title={stamp(s.createdAt)}>{t("{when}登录", { when: ago(s.createdAt) })}</span>
                {s.seenAt > 0 && <> · <span title={stamp(s.seenAt)}>{t("最近使用 {when}", { when: ago(s.seenAt) })}</span></>}
              </div>
            </div>
            {!s.current && <button className="btn sm" disabled={busy || !fresh} aria-label={t("让“{name}”退出登录", { name: name(s) })} onClick={() => end(s)}><LogOut />{t("退出")}</button>}
          </div>
        ))}
        <div className="hint" style={{ marginTop: 14 }}>{t("有不认识的，先让它退出，再改密码、检查 Passkey。没登录过的设备或地址登录成功时，会按“通知与机器人”里的设置通知你。")}</div>
      </div>
    </div>
  );
}
