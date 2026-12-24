// 主机的别名：给外面看的名字（Aleph、通知、聊天机器人、监控）。面板自己做事始终用真名，别名只跟在真名后面用小字写。
import { useState } from "react";
import { Tag } from "lucide-react";
import { api, type Host } from "./api";
import { refreshHosts, useStore } from "./store";
import { Modal } from "./ui";
import { ts, useT } from "./i18n";

const MAX = 32; // 和服务端一致（internal/hostalias）

/** 真名或别名里有没有这几个字；q 要先转成小写。 */
export const hostNamed = (h: Host, q: string): boolean => h.name.toLowerCase().includes(q) || !!h.alias?.toLowerCase().includes(q);

/** 跟在真名后面的别名，没设过就什么都不画。只有名字的地方用 AliasOf。 */
export function AliasText({ alias }: { alias?: string }) {
  return alias ? <small className="host-alias">{alias}</small> : null;
}

export function AliasOf({ host }: { host: string }) {
  return <AliasText alias={useStore((s) => s.hosts.find((h) => h.name === host)?.alias)} />;
}

/** 主机详情标题旁边的别名，点它就能改；没设过时是一个小按钮。只有所有者能改，别人只看得到。 */
export function HostAlias({ host }: { host: Host }) {
  const t = useT();
  const owner = useStore((s) => s.boot?.user?.role === "owner");
  const [open, setOpen] = useState(false);
  if (!owner) return <AliasText alias={host.alias} />;
  return (
    <>
      <button type="button" className={"alias-btn" + (host.alias ? "" : " none")} onClick={() => setOpen(true)} title={host.alias ? t("修改别名") : t("起一个别名")}
        aria-label={host.alias ? t("修改别名") + " " + host.alias : t("起一个别名")}>
        {host.alias || <><Tag />{t("别名@@主机")}</>}
      </button>
      {open && <AliasDialog host={host} onClose={() => setOpen(false)} />}
    </>
  );
}

function AliasDialog({ host, onClose }: { host: Host; onClose: () => void }) {
  const t = useT();
  const [v, setV] = useState(host.alias ?? "");
  const [busy, setBusy] = useState(false);
  const [err, setErr] = useState(""); // 写在说明的位置上：重名是常见的，改一个字就能再存
  const save = async (alias: string) => {
    setBusy(true);
    try {
      await api.saveHostAlias(host.name, alias);
      await refreshHosts();
      onClose();
    } catch (e) { setErr(e instanceof Error ? e.message : String(e)); } finally { setBusy(false); }
  };
  return (
    <Modal title={t("{host} 的别名", { host: host.name })} onClose={onClose}
      footer={<>
        {host.alias && <button className="btn" style={{ marginRight: "auto" }} disabled={busy} onClick={() => save("")}>{t("去掉")}</button>}
        <button className="btn" onClick={onClose}>{t("取消")}</button>
        <button className="btn primary" disabled={busy || v.trim() === (host.alias ?? "")} onClick={() => save(v)}>{t("保存")}</button>
      </>}>
      <div className="field">
        <input className="input" autoFocus value={v} maxLength={MAX} placeholder={host.name} aria-label={t("别名@@主机")} aria-describedby="alias-hint" aria-invalid={!!err} spellCheck={false} autoComplete="off"
          onChange={(e) => { setV(e.target.value); setErr(""); }} onKeyDown={(e) => { if (e.key === "Enter" && !e.nativeEvent.isComposing && !busy) save(v); }} />
        <span className={"alias-note" + (err ? " bad" : "")} id="alias-hint">
          <span className="hint">{t("给 Aleph、通知、Telegram 机器人和监控看的名字。面板里的审批、命令和审计始终用原来的名字 {host}。", { host: host.name })}</span>
          <span className="hint" role="status">{ts(err)}</span>
        </span>
      </div>
    </Modal>
  );
}
