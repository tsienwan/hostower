// 应用页各部分共用的小组件：图标、参数输入、应用标识、AI 工具的配置表单。
import { useEffect, useState } from "react";
import { Link } from "react-router-dom";
import { Activity, Bot, Box, Check, Database, Dices, Network, Package, Plus, KeyRound, Search, Shield, Sparkles, SquareTerminal } from "lucide-react";
import { api, type AIConfig, type AppItem, type AppParam, type NetworkView } from "../api";
import { cached, remember } from "../cache";
import { fail, toast, useStore } from "../store";
import { Combo, Select } from "../controls";
import { stamp } from "../ui";
import { AlephPicker } from "./AppProwlarr";
import { TrustedAlephInput } from "./AppPeerPicker";
import { ts, useT } from "../i18n";

const icons: Record<string, typeof Bot> = { bot: Bot, sparkles: Sparkles, search: Search, activity: Activity, database: Database, network: Network, box: Box, shield: Shield, terminal: SquareTerminal };

/** 官方图标放在白底的方块里（深色模式下也能看清深色的品牌色）；自带方形底图的铺满整个方块；没有就用通用图标。 */
export function AppIcon({ app, size = 40 }: { app?: AppItem; size?: number }) {
  const Ico = icons[app?.icon ?? ""] ?? Package;
  return (
    <span className={"app-icon" + (app?.logo ? (app.logoFill ? " logo fill" : " logo") : "")} style={{ width: size, height: size }} aria-hidden="true">
      {app?.logo ? <img src={app.logo} alt="" /> : <Ico />}
    </span>
  );
}

/** 清单里的说明可以引用参数：{{ .port }}。 */
export function fill(text: string, values: Record<string, string>) {
  return text.replace(/\{\{\s*\.([a-z0-9_]+)\s*\}\}/g, (m, k) => values[k] ?? m);
}

export const typeLabel = { compose: "容器应用", npm: "命令行工具", script: "命令行工具", binary: "命令行工具" } as const;

/**
 * 一台主机现在的隧道地址（Tailscale 已连上的 100.x、正在运行的 WireGuard 网卡地址）：监听地址可以选它们。
 * 先用网络页留下的缓存，没有就读一次这台主机的网络状态（只读）。
 */
export function useTunnelAddrs(host?: string): { addr: string; label: string }[] {
  const [view, setView] = useState<NetworkView | undefined>(() => host ? cached<NetworkView>("net:" + host) : undefined);
  useEffect(() => {
    if (!host) { setView(undefined); return; }
    const c = cached<NetworkView>("net:" + host);
    setView(c);
    if (c) return;
    let on = true;
    api.hostNetwork(host).then((r) => { if (on) setView(remember("net:" + host, r)); }).catch(() => {});
    return () => { on = false; };
  }, [host]);
  const st = view?.status;
  const out: { addr: string; label: string }[] = [];
  if (st?.tailscale?.state === "Running") for (const ip of st.tailscale.ips) if (/^100\.\d+\.\d+\.\d+$/.test(ip)) out.push({ addr: ip, label: "Tailscale" });
  for (const i of st?.wireguard?.ifaces ?? []) {
    const a = i.address.replace(/\/\d+$/, "");
    if (i.up && /^\d+\.\d+\.\d+\.\d+$/.test(a)) out.push({ addr: a, label: "WireGuard " + i.name });
  }
  return out;
}

/** 监听地址：只在本机、所有网卡（inner 时不给），或者这台主机的一个隧道地址。 */
function BindInput({ id, host, inner, value, onChange }: { id: string; host?: string; inner?: boolean; value: string; onChange: (v: string) => void }) {
  const t = useT();
  const tunnels = useTunnelAddrs(host);
  const opts = [
    { value: "127.0.0.1", label: "127.0.0.1", hint: t("只在本机") },
    ...(inner ? [] : [{ value: "0.0.0.0", label: "0.0.0.0", hint: t("所有网卡，包括公网") }]),
    ...tunnels.map((x) => ({ value: x.addr, label: x.addr, hint: t("只在隧道里（{via}）", { via: x.label }) })),
  ];
  // 装好以后隧道断了、地址暂时读不到：照样显示现在设的值，不偷偷换掉。
  if (value && !opts.some((o) => o.value === value)) opts.push({ value, label: value, hint: t("隧道地址（现在读不到）") });
  return <Select id={id} mono value={value} onChange={onChange} options={opts} />;
}

/** inner：这个应用不适合对公网开放（目录里的 private）。 */
export function ParamInput({ p, id, value, onChange, host, instance, inner }: { instance?: string; p: AppParam; id: string; value: string; onChange: (v: string) => void; host?: string; inner?: boolean }) {
  if (p.name === "creator_browser" || p.name === "no_hosts") {
    const on = value === "on";
    return <button id={id} type="button" role="switch" aria-checked={on} aria-label={ts(p.title)}
      className={"switch app-param-toggle" + (on ? " on" : "")} onClick={() => onChange(on ? "off" : "on")}><span /></button>;
  }
  if (p.name === "aleph_url") return <TrustedAlephInput key={host ?? ""} {...{ id, host, value, onChange }} />;
  if (p.name === "aleph" || p.name === "remote_aleph") return <AlephPicker key={host ?? ""} remote={p.name === "remote_aleph"} {...{ id, value, onChange, host, instance }} />;
  if (p.type === "bind") return <BindInput id={id} host={host} inner={inner} value={value} onChange={onChange} />;
  return p.type === "enum"
    ? <Select id={id} mono value={value} onChange={onChange} options={(p.options ?? []).map((o) => ({ value: o, label: o }))} />
    : <input id={id} className="input mono" value={value} onChange={(e) => onChange(e.target.value)} spellCheck={false} inputMode={p.type === "port" ? "numeric" : undefined} />;
}

/** 这一项现在用不用得上：清单里写了 when（“参数名=值”）的，那个参数选了这个值才显示。 */
export function paramShown(p: AppParam, values: Record<string, string>): boolean {
  if (!p.when) return true;
  const i = p.when.indexOf("=");
  return values[p.when.slice(0, i)] === p.when.slice(i + 1);
}

/** 只留下现在用得上的参数和密钥；没选的密钥不带上。 */
export function usedValues(params: AppParam[], values: Record<string, string>, secrets: Record<string, string>) {
  const on = params.filter((p) => paramShown(p, values));
  return {
    params: Object.fromEntries(on.filter((p) => p.type !== "secret").map((p) => [p.name, values[p.name] ?? ""])),
    secrets: Object.fromEntries(on.filter((p) => p.type === "secret" && secrets[p.name]).map((p) => [p.name, secrets[p.name]])),
  };
}

/** 随机生成一个只含字母和数字的密码（在浏览器里生成，保存前你能看到它）。 */
function randomSecret(n = 24) {
  const chars = "ABCDEFGHJKLMNPQRSTUVWXYZabcdefghijkmnpqrstuvwxyz23456789";
  const buf = new Uint32Array(n);
  crypto.getRandomValues(buf);
  return Array.from(buf, (x) => chars[x % chars.length]).join("");
}

/** 一个密钥参数：从应用密钥里选一个；所有者可以当场新建，新建的框就开在这一项下面。
 *  empty 是“不选”的那一项（保持不变、不设）；不给就是必须选。 */
export function SecretField({ p, id, instance, value, onChange, known, onKnown, empty, manual, onSaving }: {
  p: AppParam; id: string; instance: string; value: string; onChange: (v: string) => void; known: string[]; onKnown: (k: string[]) => void; empty?: string;
  manual?: boolean; onSaving?: (busy: boolean) => void;
}) {
  const t = useT();
  const owner = useStore((s) => s.boot?.user?.role === "owner");
  const [draft, setDraft] = useState<{ name: string; value: string } | null>(null);
  const [busy, setBusy] = useState(false);
  const start = () => {
    // 名字已经有了就往后编号：同名保存会把原来那个的值换掉。
    const base = `${instance}-${p.name}`.toLowerCase().replace(/[^a-z0-9._-]/g, "-");
    let name = base;
    for (let i = 2; known.includes(name); i++) name = base + "-" + i;
    setDraft({ name, value: manual ? "" : randomSecret() });
  };
  const save = async () => {
    if (!draft) return;
    setBusy(true);
    onSaving?.(true);
    try {
      await api.putAppSecret(draft.name, draft.value);
      onKnown((await api.appSecrets()).secrets.map((x) => x.name));
      onChange(draft.name);
      setDraft(null);
      toast(t("已保存应用密钥"));
    } catch (e) { fail(e); } finally { setBusy(false); onSaving?.(false); }
  };
  const opts = known.map((k) => ({ value: k, label: k }));
  return (
    <div className="field"><label htmlFor={id}>{ts(p.title)}</label>
      <div className="row" style={{ gap: 6 }}>
        <div className="grow" style={{ minWidth: 0 }}>
          <Select id={id} mono value={value} placeholder={t("选择密钥")} onChange={onChange} options={empty ? [{ value: "", label: empty }, ...opts] : opts} />
        </div>
        {owner && !draft && <button className="btn sm" onClick={start}><Plus />{t("新建")}</button>}
      </div>
      {draft && (
        <div className="card app-secret">
          <div className="section-title">{t("新建应用密钥")}</div>
          <div className="field"><label htmlFor={id + "-name"}>{t("名称")}</label>
            <input id={id + "-name"} className="input mono" value={draft.name} onChange={(e) => setDraft({ ...draft, name: e.target.value })} spellCheck={false} /></div>
          <div className="field"><label htmlFor={id + "-val"}>{t("值")}</label>
            <div className="row" style={{ gap: 6 }}>
              <input id={id + "-val"} type={manual ? "password" : "text"} className="input mono grow" value={draft.value} onChange={(e) => setDraft({ ...draft, value: e.target.value })} spellCheck={false} autoComplete={manual ? "new-password" : "off"} />
              {!manual && <button className="btn ghost icon sm" title={t("随机生成")} aria-label={t("随机生成")} onClick={() => setDraft({ ...draft, value: randomSecret() })}><Dices /></button>}
            </div>
            <span className="hint">{t("保存后就再也读不出来了（只写不读）：需要的话现在把它记到密码管理器里。")}</span>
          </div>
          <div className="row" style={{ justifyContent: "flex-end", gap: 6 }}>
            <button className="btn sm" onClick={() => setDraft(null)}>{t("取消")}</button>
            <button className="btn primary sm" onClick={save} disabled={busy || !draft.name || !draft.value || draft.value.includes("'") || (manual && (known.includes(draft.name) || draft.name.startsWith("aleph-res-")))}><Check />{t("保存")}</button>
          </div>
        </div>
      )}
      {p.hint && <span className="hint">{ts(p.hint)}</span>}
    </div>
  );
}

/** 容器带的应用标签（docker ps 的 Labels 是 “k=v,k=v” 的文本）：返回应用市场的实例名。 */
export function appInstanceOf(labels?: string): string | undefined {
  const m = /(?:^|,)com\.hostower\.app=([a-z0-9-]+)(?:,|$)/.exec(labels ?? "");
  return m?.[1];
}

/** 应用市场实例的小标识：容器页里用。 */
export function AppBadge({ instance }: { instance: string }) {
  const t = useT();
  return <Link to="/apps?tab=installed" className="badge accent" title={t("由应用市场安装，在应用页管理")}><Package />{instance}</Link>;
}

/** 接口协议的显示名（协议名本身是 DeepSeek Harness 配置里的写法）。 */
function apiLabel(api: string): string {
  return ({ "openai-completions": "OpenAI Chat Completions", "openai-responses": "OpenAI Responses", "anthropic-messages": "Anthropic Messages" } as Record<string, string>)[api] ?? api;
}

/** AI 命令行工具的配置表单：供应商、接口地址、模型、API Key（应用密钥）。安装和配置共用。
 * 密钥管理工具（ai.vault）用的是同一张表：没有模型，Key 叫访问令牌。 */
export function AIConfigForm({ ai, value, onChange, known, onKnown, current, login }: {
  ai: NonNullable<AppItem["ai"]>; value: AIConfig; onChange: (v: AIConfig) => void; known: string[]; onKnown: (k: string[]) => void;
  current?: Record<string, string>; login?: string;
}) {
  const t = useT();
  const owner = useStore((s) => s.boot?.user?.role === "owner");
  const [newKey, setNewKey] = useState<{ name: string; value: string } | null>(null);
  // 模型候选：内置的预置在前（第一个是默认），后面接公开目录里更新的。目录查不到就只有预置。
  const [live, setLive] = useState<{ providers: Record<string, string[]>; at?: string } | null>(null);
  useEffect(() => { if (ai.vault) return; let on = true; api.appModels(ai.kind).then((r) => { if (on) setLive(r); }).catch(() => {}); return () => { on = false; }; }, [ai.kind, ai.vault]);
  const prov = ai.providers.find((p) => p.id === value.provider) ?? ai.providers[0];
  const set = (patch: Partial<AIConfig>) => onChange({ ...value, ...patch });
  // 现在用的 Key 能不能沿用：同一个供应商（同一种 Key）且已经配过。
  const keepable = !!current?.secret && current.provider === prov?.id;
  const saveKey = async () => {
    if (!newKey) return;
    try {
      await api.putAppSecret(newKey.name, newKey.value);
      const r = await api.appSecrets();
      onKnown(r.secrets.map((x) => x.name));
      set({ secret: newKey.name });
      setNewKey(null);
      toast(t("已保存应用密钥"));
    } catch (e) { fail(e); }
  };
  if (!prov) return null;
  // 必须填模型：Codex 的自定义供应商；DeepSeek Harness 的第三方提供商（模型就是默认模型）。
  // OpenClaw 和 Hermes Agent 的模型就是默认模型，也必须填。
  const agentKind = ai.kind === "openclaw" || ai.kind === "hermes";
  const needsModel = (p: typeof prov) => (!!p.custom && ai.kind === "codex") || (ai.kind === "dsh" && p.id !== "deepseek") || agentKind;
  const modelRequired = needsModel(prov);
  const fresh = live?.providers[prov.id] ?? [];
  const models = [...(prov.models ?? []), ...fresh.filter((m) => !(prov.models ?? []).includes(m))];
  // 换供应商：必须填模型、又有预置的，先填上第一个当默认，免得卡在“必填”上；可以再改成别的或手输。
  const pickProvider = (id: string) => {
    const p = ai.providers.find((x) => x.id === id);
    onChange({ provider: id, secret: value.secret, api: p?.apis?.[0], model: p && needsModel(p) ? p.models?.[0] : undefined });
  };
  return (
    <div className="col" style={{ gap: 12 }}>
      <div className="form-grid">
        <div className="field"><label htmlFor="ai-prov">{ai.vault ? t("服务") : t("模型供应商")}</label>
          <Select id="ai-prov" value={prov.id} onChange={pickProvider}
            options={ai.providers.map((p) => ({ value: p.id, label: ts(p.title) }))} />
          {prov.note && <span className="hint">{ts(prov.note)}</span>}
        </div>
        {prov.apis && (
          <div className="field"><label htmlFor="ai-api">{t("接口协议")}</label>
            <Select id="ai-api" mono value={value.api ?? prov.apis[0]} onChange={(v) => set({ api: v })}
              options={prov.apis.map((a) => ({ value: a, label: apiLabel(a) }))} />
            <span className="hint">{t("大多数网关和自己部署的服务（vLLM、Ollama、LiteLLM 等）选 OpenAI Chat Completions。")}</span>
          </div>
        )}
        {(!ai.vault || prov.custom || prov.baseUrl) && <div className="field"><label htmlFor="ai-base">{ai.vault ? t("服务器地址") : t("接口地址")}</label>
          {prov.custom || ai.kind === "dsh"
            ? <input id="ai-base" className="input mono" value={value.baseUrl ?? ""} onChange={(e) => set({ baseUrl: e.target.value.trim() })} spellCheck={false}
                placeholder={ai.kind === "dsh" && !prov.custom ? t("留空用官方地址") : "https://"} />
            : <input id="ai-base" className="input mono" value={prov.baseUrl ?? t("官方默认")} disabled />}
          {prov.baseUrl && <span className="hint">{t("预置的地址以供应商的文档为准。")}</span>}
        </div>}
        {!ai.vault && <div className="field"><label htmlFor="ai-model">{t("模型")}</label>
          <Combo id="ai-model" mono value={value.model ?? ""} onChange={(v) => set({ model: v.trim() })} options={models}
            placeholder={modelRequired ? (prov.models?.[0] ? t("必填，例如 {name}", { name: prov.models[0] }) : t("必填")) : t("留空用工具的默认模型")} />
          <span className="hint">{fresh.length > 0 ? t("列表来自公开的模型目录（{at} 更新），前面几个是常用的；没有你要的就直接输入模型名，以供应商的文档为准。", { at: stamp(live!.at!) })
            : models.length > 0 ? t("列表里是常用的几个，随 Hostower 的版本更新；没有你要的就直接输入模型名，以供应商的文档为准。") : t("直接输入模型名，以供应商的文档为准。")}</span>
          {ai.kind === "dsh" && prov.id !== "deepseek" && <span className="hint">{t("作为默认模型；运行时还可以在 dsh 里切换。")}</span>}
          {agentKind && <span className="hint">{t("作为默认模型，合并进它自己的配置里，别的设置不动。")}</span>}
        </div>}
        {ai.kind === "claude" && prov.id !== "anthropic" && (
          <div className="field"><label htmlFor="ai-small">{t("轻量模型（后台任务用）")}</label>
            <Combo id="ai-small" mono value={value.smallModel ?? ""} onChange={(v) => set({ smallModel: v.trim() })} options={models} placeholder={t("留空和上面的模型相同")} />
          </div>
        )}
        <div className="field"><label htmlFor="ai-key">{ai.vault ? t("访问令牌") : "API Key"}</label>
          <div className="row" style={{ gap: 6 }}>
            <div className="grow" style={{ minWidth: 0 }}>
              <Select id="ai-key" mono value={value.secret ?? ""} onChange={(v) => set({ secret: v })}
                options={[{ value: "", label: keepable ? t("保持不变（{name}）", { name: current!.secret }) : prov.key === "optional" ? t("不填（用订阅登录）") : t("选择密钥") }, ...known.map((k) => ({ value: k, label: k }))]} />
            </div>
            {owner && <button className="btn sm" onClick={() => setNewKey({ name: (ai.vault ? ai.kind + "-token" : prov.id + "-key").replace(/[^a-z0-9._-]/g, "-"), value: "" })}><Plus />{t("新建")}</button>}
          </div>
          <span className="hint">{ai.vault ? t("令牌存在塔台的凭据库里，执行时才写进主机上只有登录账号可读的文件；命令和审计里只有名字。") : t("Key 存在塔台的凭据库里，执行时才写进主机上只有登录账号可读的文件；命令和审计里只有名字。")}</span>
        </div>
      </div>
      {newKey && (
        <div className="card app-secret">
          <div className="section-title">{t("新建应用密钥")}</div>
          <div className="form-grid">
            <div className="field"><label htmlFor="ak-name">{t("名称")}</label><input id="ak-name" className="input mono" value={newKey.name} onChange={(e) => setNewKey({ ...newKey, name: e.target.value })} spellCheck={false} /></div>
            <div className="field"><label htmlFor="ak-val">{ai.vault ? t("访问令牌") : "API Key"}</label><input id="ak-val" className="input mono" type="password" value={newKey.value} onChange={(e) => setNewKey({ ...newKey, value: e.target.value })} spellCheck={false} autoComplete="off" />
              <span className="hint">{t("保存后就再也读不出来了（只写不读）。")}</span></div>
          </div>
          <div className="row" style={{ justifyContent: "flex-end", gap: 6 }}>
            <button className="btn sm" onClick={() => setNewKey(null)}>{t("取消")}</button>
            <button className="btn primary sm" onClick={saveKey} disabled={!newKey.name || !newKey.value || newKey.value.includes("'")}><Check />{t("保存")}</button>
          </div>
        </div>
      )}
      {login && ai.login && (
        <div className="note"><KeyRound /><span>{t("用订阅（ChatGPT、Claude 订阅）而不是 API Key：")}
          <Link to={login} style={{ color: "var(--accent)" }}>{t("打开终端登录")}</Link>{t("。终端里会预先填好登录命令，回车由你来按；开终端要按高危操作审批，全程录制。")}
          {ai.loginHint && <span className="hint" style={{ display: "block", marginTop: 4 }}>{ts(ai.loginHint)}</span>}
          {prov.key === "optional" && <span className="hint" style={{ display: "block", marginTop: 4 }}>{t("用订阅时，上面的 API Key 选“不填”。")}</span>}
        </span></div>
      )}
    </div>
  );
}
