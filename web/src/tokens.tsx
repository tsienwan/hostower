// 签发和吊销令牌的几块界面（MCP 接入、会话接入共用）：名称和期限、只显示一次的令牌、已签发的列表。
import { useState, type ReactNode } from "react";
import { Copy, Plus, Trash2, TriangleAlert } from "lucide-react";
import type { MCPToken } from "./api";
import { Select } from "./controls";
import { toast } from "./store";
import { stamp } from "./ui";
import { useT } from "./i18n";

const NAME_RE = /^[A-Za-z0-9._-]{1,40}$/;

export function CopyButton({ text }: { text: string }) {
  const t = useT();
  return <button className="btn ghost icon sm" title={t("复制")} aria-label={t("复制")} onClick={() => navigator.clipboard.writeText(text).then(() => toast(t("已复制")))}><Copy /></button>;
}

/** 签发一个：名称、期限。 */
export function TokenForm({ first, busy, desc, issue }: { first: string; busy: boolean; desc: string; issue: (name: string, days: number) => void }) {
  const t = useT();
  const [name, setName] = useState(first);
  const [days, setDays] = useState("30");
  const ok = NAME_RE.test(name.trim());
  return (
    <div className="setting-row">
      <div>
        <div className="setting-name">{t("签发令牌")}</div>
        <div className="setting-desc">{desc}</div>
      </div>
      <div className="col" style={{ gap: 8 }}>
        <div className="token-form">
          <input className="input mono" value={name} aria-label={t("令牌名称")} placeholder={first} onChange={(e) => setName(e.target.value)} />
          <Select value={days} disabled={busy} onChange={setDays} options={[
            { value: "7", label: t("{n} 天", { n: 7 }) }, { value: "30", label: t("{n} 天", { n: 30 }) },
            { value: "90", label: t("{n} 天", { n: 90 }) }, { value: "365", label: t("{n} 天", { n: 365 }) }, { value: "0", label: t("永久") },
          ]} />
          <button className="btn primary" disabled={busy || !ok} onClick={() => issue(name.trim(), Number(days))}><Plus />{t("签发")}</button>
        </div>
        {!ok && name !== "" && <div className="hint">{t("名称只能用字母、数字、点、横线和下划线，最多 40 个字符")}</div>}
      </div>
    </div>
  );
}

/** 刚签发的令牌：只显示这一次。children 放在令牌下面。 */
export function IssuedToken({ name, token, done, children }: { name: string; token: string; done: () => void; children?: ReactNode }) {
  const t = useT();
  return (
    <div className="note warn" style={{ marginTop: 14 }}>
      <TriangleAlert />
      <div className="col" style={{ gap: 8, minWidth: 0, flex: 1 }}>
        <span>{t("令牌 {name} 已签发。它只显示这一次，关掉这个提示就再也看不到了；丢了就吊销重新签发。", { name })}</span>
        <div className="cb-code" style={{ maxWidth: "100%" }}>
          <span className="mono" style={{ fontSize: 13, letterSpacing: 0, minWidth: 0, overflowWrap: "anywhere" }}>{token}</span>
          <CopyButton text={token} />
        </div>
        {children}
        <div><button className="btn sm" onClick={done}>{t("我已保存好")}</button></div>
      </div>
    </div>
  );
}

/** 已签发的令牌。 */
export function TokenRows({ tokens, icon, busy, revoke }: { tokens: MCPToken[]; icon: ReactNode; busy: boolean; revoke: (tk: MCPToken) => void }) {
  const t = useT();
  if (!tokens.length) return null;
  const now = Date.now();
  return (
    <div className="cb-bind">
      {tokens.map((tk) => {
        const expired = !!tk.expiresAt && new Date(tk.expiresAt).getTime() < now;
        return (
          <div className="nt-row" key={tk.id}>
            <span className="cb-key">{icon}</span>
            <div className="cell-2" style={{ minWidth: 0, flex: 1 }}>
              <b className={"ellipsis" + (tk.bot ? "" : " mono")}>{tk.bot ?? tk.name}</b>
              <small className="ellipsis">
                {[tk.bot && tk.name, t("代表 {user} 发起", { user: tk.userName }),
                  expired ? t("已过期") : tk.expiresAt ? t("{time} 到期", { time: stamp(tk.expiresAt) }) : t("永久有效"),
                  tk.lastUsedAt ? t("最后使用 {time}", { time: stamp(tk.lastUsedAt) }) : t("还没用过")].filter(Boolean).join(" · ")}
              </small>
            </div>
            {expired && <span className="badge neutral">{t("已过期")}</span>}
            <button className="btn sm danger" disabled={busy} onClick={() => revoke(tk)}><Trash2 />{t("吊销")}</button>
          </div>
        );
      })}
    </div>
  );
}
