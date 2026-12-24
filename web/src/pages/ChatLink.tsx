// 会话接入：给自己的另一个应用（比如 Aleph）签发会话令牌，让它接进“助手”的会话。
// 从那边发的消息照常判级、审批；令牌只在签发时显示一次。
import { useCallback, useEffect, useState } from "react";
import { Check, MessagesSquare, X } from "lucide-react";
import { api, type MCPToken } from "../api";
import { askConfirm } from "../dialogs";
import { fail, toast, touchTiers } from "../store";
import { useCached } from "../cache";
import { CopyButton, IssuedToken, TokenForm, TokenRows } from "../tokens";
import { VerifyCancelled, withVerify } from "../verify";
import { useT } from "../i18n";

export function ChatLinkSettings({ owner, settled }: { owner: boolean; settled: (card: string) => void }) {
  const t = useT();
  const [info, setInfo] = useCached<{ tokens: MCPToken[]; url: string }>("settings.chatlink");
  const [fresh, setFresh] = useState(false); // 这次打开以后读到过
  const [busy, setBusy] = useState(false);
  const [issued, setIssued] = useState<{ token: string; name: string } | null>(null);
  const load = useCallback(() => { if (owner) api.chatTokens().then((v) => { setInfo(v); setFresh(true); }).catch(fail).finally(() => settled("chatlink")); }, [owner, settled]); // eslint-disable-line react-hooks/exhaustive-deps
  useEffect(() => { load(); }, [load]);
  if (!owner || !info) return null;

  const run = async (act: () => Promise<void>) => {
    setBusy(true);
    try { await act(); load(); } catch (e) { if (!(e instanceof VerifyCancelled)) fail(e); } finally { setBusy(false); }
  };
  const issue = (name: string, days: number) => run(async () => {
    const v = await withVerify(() => api.chatTokenCreate(name, days));
    touchTiers();
    setIssued({ token: v.token, name: v.info.name });
  });
  const revoke = async (tk: MCPToken) => {
    if (!(await askConfirm(t("吊销后，用令牌 {name} 的应用立刻看不到这里的会话，也发不了消息。", { name: tk.name })))) return;
    run(async () => {
      await api.chatTokenRevoke(tk.id);
      touchTiers();
      if (issued?.name === tk.name) setIssued(null);
      toast(t("已吊销"));
    });
  };
  return (
    <div className="card">
      <div className="card-head">
        <h2>{t("会话接入")}</h2>
        <span className="muted hide-sm">{t("让自己的另一个应用（比如 Aleph）接进“助手”的会话")}</span>
      </div>
      <div className="card-body">
        <TokenForm first="aleph" busy={busy} issue={issue} desc={t("一个应用用一个令牌，把它和面板的地址一起填进那个应用。从那边发的消息算这个名称发起的，照常判级、审批；要让只读以外的不用每次批准，到“助手的档位”里给它设。令牌只显示一次，签发前要先验证身份。")} />
        {issued && (
          <IssuedToken name={issued.name} token={issued.token} done={() => setIssued(null)}>
            <span className="row" style={{ gap: 6, flexWrap: "wrap" }}>{t("面板的地址")}<span className="mono" style={{ overflowWrap: "anywhere" }}>{info.url}</span><CopyButton text={info.url} /></span>
          </IssuedToken>
        )}
        <TokenRows tokens={info.tokens} icon={<MessagesSquare />} busy={busy || !fresh} revoke={revoke} />
        <div className="cb-scope">
          <div>
            <div className="cb-scope-title ok"><Check />{t("接入的应用能做")}</div>
            <ul>
              <li>{t("列出助手和它们能用的模型")}</li>
              <li>{t("看你的会话、发消息，取回复里提到的文件")}</li>
              <li>{t("停止它自己发出的消息")}</li>
              <li>{t("在 Hermes 里新建和修改智能体，照常判级、审批")}</li>
            </ul>
          </div>
          <div>
            <div className="cb-scope-title crit"><X />{t("接入的应用不能做")}</div>
            <ul>
              <li>{t("批准或拒绝任何请求")}</li>
              <li>{t("开终端、暂停或恢复执行，改设置、凭据和档位")}</li>
              <li>{t("看到会话以外的请求")}</li>
            </ul>
          </div>
        </div>
      </div>
    </div>
  );
}
