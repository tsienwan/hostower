// MCP 接入：给 Claude Code、Codex、OpenClaw、Hermes Agent 这类 AI 助手签发令牌，让它们通过 MCP 查看主机、提交请求。
// AI 提交的请求照常判级，L1、L2 仍然要人在网页上批准；令牌只在签发时显示一次。
import { useCallback, useEffect, useState } from "react";
import { Bot, Check, X } from "lucide-react";
import { api, type MCPToken } from "../api";
import { askConfirm } from "../dialogs";
import { fail, toast, touchTiers } from "../store";
import { cached, remember, useCached } from "../cache";
import { CopyButton, IssuedToken, TokenForm, TokenRows } from "../tokens";
import { VerifyCancelled, withVerify } from "../verify";
import { useT } from "../i18n";

function CopyBlock({ text, label }: { text: string; label: string }) {
  return (
    <div className="col" style={{ gap: 6 }}>
      <div className="row" style={{ justifyContent: "space-between" }}>
        <span className="section-title">{label}</span>
        <CopyButton text={text} />
      </div>
      <pre className="code">{text}</pre>
    </div>
  );
}

export function MCPSettings({ owner, settled }: { owner: boolean; settled: (card: string) => void }) {
  const t = useT();
  const [tokens, setTokens] = useCached<MCPToken[]>("settings.mcp");
  const [endpoint, setEndpoint] = useState(() => cached<string>("settings.mcp.endpoint") ?? "");
  const [fresh, setFresh] = useState(false); // 这次打开以后读到过
  const [busy, setBusy] = useState(false);
  const [issued, setIssued] = useState<{ token: string; name: string } | null>(null);

  const load = useCallback(() => {
    if (owner) api.mcpTokens().then((v) => { setTokens(v.tokens); setEndpoint(remember("settings.mcp.endpoint", v.endpoint)); setFresh(true); }).catch(fail).finally(() => settled("mcp"));
  }, [owner, setTokens, settled]);
  useEffect(() => { load(); }, [load]);
  if (!owner || !tokens) return null;

  const create = async (name: string, days: number) => {
    setBusy(true);
    try {
      const v = await withVerify(() => api.mcpTokenCreate(name, days));
      touchTiers();
      setIssued({ token: v.token, name: v.info.name });
      setEndpoint(v.endpoint);
      load();
    } catch (e) {
      if (!(e instanceof VerifyCancelled)) fail(e);
    } finally { setBusy(false); }
  };
  const revoke = async (tk: MCPToken) => {
    if (!(await askConfirm(tk.main ? t("令牌 {name} 是主 Agent 在用的：吊销后它立刻连不上，也就没有主 Agent 了。只想换一个的话，到“助手”里替换。", { name: tk.name }) : t("吊销后，用令牌 {name} 的 AI 助手立刻连不上 Hostower。", { name: tk.name })))) return;
    setBusy(true);
    try {
      await api.mcpTokenRevoke(tk.id);
      touchTiers();
      if (issued?.name === tk.name) setIssued(null);
      toast(t("已吊销"));
      load();
    } catch (e) { fail(e); } finally { setBusy(false); }
  };

  const shown = issued?.token ?? "<token>";
  const claude = `claude mcp add --transport http hostower ${endpoint} --header "Authorization: Bearer ${shown}"`;
  const codex = `# ~/.codex/config.toml\n[mcp_servers.hostower]\nurl = "${endpoint}"\nbearer_token_env_var = "HOSTOWER_MCP_TOKEN"\n\n# ${t("启动 Codex 之前：")}\nexport HOSTOWER_MCP_TOKEN=${shown}`;
  // OpenClaw 和 Hermes Agent 的配置里只写变量名，令牌放进它们各自只有本人可读的 .env。
  const openclaw = `openclaw mcp set hostower '{"url":"${endpoint}","transport":"streamable-http","headers":{"Authorization":"Bearer \${HOSTOWER_MCP_TOKEN}"}}'\n\n# ~/.openclaw/.env\nHOSTOWER_MCP_TOKEN=${shown}`;
  const hermes = `# ~/.hermes/config.yaml\nmcp_servers:\n  hostower:\n    url: "${endpoint}"\n    headers:\n      Authorization: "Bearer \${HOSTOWER_MCP_TOKEN}"\n\n# ~/.hermes/.env\nHOSTOWER_MCP_TOKEN=${shown}`;

  return (
    <div className="card">
      <div className="card-head">
        <h2>{t("MCP 接入")}</h2>
        <span className="muted hide-sm">{t("让 Claude Code、Codex 这类 AI 助手查看主机、提交请求")}</span>
      </div>
      <div className="card-body">
        <TokenForm first="claude-code" busy={busy} issue={create} desc={t("每个 AI 助手用一个令牌，名称会出现在请求和审计里。令牌只显示一次，签发前要先验证身份。")} />
        {issued && <IssuedToken name={issued.name} token={issued.token} done={() => setIssued(null)} />}
        <TokenRows tokens={tokens} icon={<Bot />} busy={busy || !fresh} revoke={revoke} />

        <div className="col" style={{ gap: 14, marginTop: 18 }}>
          <CopyBlock label="Claude Code" text={claude} />
          <CopyBlock label="Codex" text={codex} />
          <CopyBlock label="OpenClaw" text={openclaw} />
          <CopyBlock label="Hermes Agent" text={hermes} />
        </div>

        <div className="cb-scope">
          <div>
            <div className="cb-scope-title ok"><Check />{t("AI 助手能做")}</div>
            <ul>
              <li>{t("列出主机、看指标、预估一条命令的风险等级")}</li>
              <li>{t("提交命令：只读的（L0）直接执行，其他的生成请求，等你在这里批准")}</li>
              <li>{t("查询、取消自己提交的请求")}</li>
            </ul>
          </div>
          <div>
            <div className="cb-scope-title crit"><X />{t("AI 助手不能做")}</div>
            <ul>
              <li>{t("批准任何请求（L1、L2 回网页批准，主机的档位允许时直接执行；L3 只有所有者能批）")}</li>
              <li>{t("开终端、读写文件、改凭据、暂停或恢复执行、改设置")}</li>
              <li>{t("看到别人提交的请求")}</li>
            </ul>
          </div>
        </div>
      </div>
    </div>
  );
}
