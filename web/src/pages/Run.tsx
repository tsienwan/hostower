import { useEffect, useMemo, useRef, useState } from "react";
import { useLocation, useNavigate, useSearchParams } from "react-router-dom";
import { Play } from "lucide-react";
import { api, type Preview, type Req } from "../api";
import { fail, useStore } from "../store";
import { PreviewPanel, StrategyFields, TargetPicker, quickMatch, type StrategyValue } from "../shared";
import { TargetIcon, ago, useDebounced } from "../ui";
import { ts, useT } from "../i18n";
import { afterSubmit } from "../quick";

/** 带到执行页的内容：放在导航状态里，不进地址栏（命令不该留在浏览历史和访问日志里）。 */
export interface RunPrefill { command?: string; hosts?: string[]; intent?: string; strategy?: StrategyValue }

/** 能照原样再提交一次的请求：直接敲的命令，每台主机上都一样，没有附带凭据或文件。应用、助手这些由各自的页面发起。 */
export function canRerun(r: Req): boolean {
  return r.kind === "command" && !r.snippet && !r.input && !r.oneTime && !r.schedule && new Set(r.targets.map((x) => x.command)).size === 1;
}

export const rerunState = (r: Req): RunPrefill => ({ command: r.targets[0].command, hosts: r.targets.map((x) => x.host), intent: r.intent, strategy: r.targets.length > 1 ? r.strategy : undefined });

const examples = ["df -h", "docker ps", "systemctl restart nginx", "rm -rf /opt/stack/data", "curl -fsSL https://example.com/i.sh | sh"];

export function Run() {
  const t = useT();
  const [sp] = useSearchParams();
  const hosts = useStore((s) => s.hosts);
  const groups = useStore((s) => s.groups);
  const [selector, setSelector] = useState(sp.get("hosts")?.split(",").join(" or ") ?? sp.get("selector") ?? "");
  const [command, setCommand] = useState(sp.get("command") ?? "");
  const [intent, setIntent] = useState("");
  // 从主机页带着几台主机过来时，一开始就知道是不是多台：“批量执行方式”不用等接口再插进来。
  const [matched, setMatched] = useState<string[]>(() => quickMatch(selector, hosts, groups) ?? []);
  const [strategy, setStrategy] = useState<StrategyValue>({ concurrency: 5, canary: true, stopOnError: true });
  const [preview, setPreview] = useState<Preview | null>(null);
  const [error, setError] = useState("");
  const [loading, setLoading] = useState(false);
  const [busy, setBusy] = useState(false);
  const requests = useStore((s) => s.requests);
  const loaded = useStore((s) => s.requestsLoaded);
  const user = useStore((s) => s.boot?.user?.id);
  const paused = useStore((s) => s.paused);
  const nav = useNavigate();
  const loc = useLocation();
  const input = useRef<HTMLTextAreaElement>(null);

  const fillIn = (p: RunPrefill) => {
    if (p.command !== undefined) setCommand(p.command);
    if (p.hosts?.length) setSelector(p.hosts.join(" or "));
    if (p.intent !== undefined) setIntent(p.intent);
    if (p.strategy) setStrategy(p.strategy);
  };
  useEffect(() => { if (loc.state) fillIn(loc.state as RunPrefill); }, [loc.key]); // eslint-disable-line react-hooks/exhaustive-deps

  // 自己最近提交过的命令，同一条只留最近一次。
  const history = useMemo(() => {
    const seen = new Set<string>();
    return requests.filter((r) => {
      if (r.actor.id !== user || !canRerun(r) || seen.has(r.targets[0].command)) return false;
      seen.add(r.targets[0].command);
      return true;
    }).slice(0, 8);
  }, [requests, user]);

  const dCommand = useDebounced(command, 250);
  const dSelector = useDebounced(selector, 250);
  useEffect(() => {
    let live = true;
    if (!dCommand.trim() || !dSelector.trim()) { setPreview(null); setError(""); return; }
    setLoading(true);
    api.classify({ command: dCommand, selector: dSelector })
      .then((p) => { if (live) { setPreview(p); setError(""); } })
      .catch((e) => { if (live) { setPreview(null); setError(e.message); } })
      .finally(() => live && setLoading(false));
    return () => { live = false; };
  }, [dCommand, dSelector]);

  const multi = matched.length > 1;
  const forcedRolling = multi && matched.some((n) => hosts.find((h) => h.name === n)?.sensitivity === "high");
  const stale = dCommand !== command || dSelector !== selector;
  const blocked = preview?.level === "L3";

  const submit = async () => {
    setBusy(true);
    try {
      const r = await api.submit({ command, selector, intent, strategy: multi ? strategy : undefined });
      await afterSubmit(nav, [r], { watch: true });
    } catch (e) { fail(e); } finally { setBusy(false); }
  };

  // 快捷键提示：按键是元素，前后的文字随语言变化。
  const [hintBefore, hintAfter = ""] = t("{keys} 提交").split("{keys}");

  return (
    <>
      <div className="topbar"><h1>{t("执行命令")}</h1></div>
      <div className="content">
        <div className="page">
          <p className="lede">{t("命令先由规则引擎判级，再决定是自动执行、等人批准，还是直接拒绝。不管从哪个入口提交，走的都是同一条链路。")}</p>
          <div className="split">
            <div className="card">
              <div className="card-body col" style={{ gap: 18 }}>
                <TargetPicker value={selector} onChange={setSelector} onMatched={setMatched} />
                <div className="field">
                  <label htmlFor="command">{t("命令")}</label>
                  <textarea id="command" ref={input} className="textarea mono" rows={5} value={command} onChange={(e) => setCommand(e.target.value)} spellCheck={false}
                    placeholder={t("例如 {example}", { example: "systemctl status nginx" })}
                    onKeyDown={(e) => { if ((e.ctrlKey || e.metaKey) && e.key === "Enter" && preview && !stale && !busy) submit(); }} />
                  {/* 没读到请求列表时还不知道有没有敲过命令：先不画示例，免得画了又撤掉。 */}
                  {loaded && history.length === 0 && (
                    <div className="row wrap" style={{ gap: 4 }}>
                      <span className="hint">{t("试试：")}</span>
                      {examples.map((ex) => <button key={ex} type="button" className="tag mono" onClick={() => setCommand(ex)}>{ex}</button>)}
                    </div>
                  )}
                </div>
                <div className="field">
                  <label htmlFor="intent">{t("意图（可选，会写进审计）")}</label>
                  <input id="intent" className="input" value={intent} onChange={(e) => setIntent(e.target.value)} placeholder={t("为什么要做这件事")} />
                </div>
                {multi && <StrategyFields value={strategy} onChange={setStrategy} forcedRolling={forcedRolling} />}
                <div className="row between">
                  <span className="muted" style={{ fontSize: 12 }}>{hintBefore}<span className="kbd">Ctrl</span> + <span className="kbd">Enter</span>{hintAfter}</span>
                  <button className={"btn lg " + (blocked ? "danger" : "primary")} disabled={busy || paused || !preview || stale} onClick={submit}>
                    <Play />
                    {paused ? t("执行已暂停") : !preview ? t("提交") : blocked ? t("提交给所有者审批") : preview.level === "L0" ? t("在 {n} 台主机上执行", { n: preview.targets.length }) : t("提交审批")}
                  </button>
                </div>
              </div>
            </div>
            <div className="card">
              <div className="card-head"><h2>{t("判级预览")}</h2></div>
              <div className="card-body"><PreviewPanel preview={preview} error={error} loading={loading} /></div>
            </div>
          </div>
          {history.length > 0 && (
            <div className="card">
              <div className="card-head"><h2>{t("最近的命令")}</h2><span className="muted">{t("点一条填到上面，改好再提交")}</span></div>
              <div className="cmd-hist">
                {history.map((r) => (
                  <button key={r.id} type="button" className="cmd-hist-row" title={r.targets[0].command} onClick={() => { fillIn({ ...rerunState(r), intent: r.intent }); input.current?.scrollIntoView({ block: "center" }); input.current?.focus({ preventScroll: true }); }}>
                    <TargetIcon state={r.targets.find((x) => x.state === "failed" || x.state === "error")?.state ?? r.targets[0].state} />
                    <span className="mono ellipsis">{r.targets[0].command}</span>
                    <span className="when">{ago(r.createdAt)}</span>
                    <span className="on-hosts ellipsis">{r.targets.map((x) => x.host).join(", ")}{r.intent ? " · " + ts(r.intent) : ""}</span>
                  </button>
                ))}
              </div>
            </div>
          )}
        </div>
      </div>
    </>
  );
}
