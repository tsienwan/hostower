// 独立搜索适配器：先应用只读授权，再从 Hermes 侧按助手接入。
import { useEffect, useState } from "react";
import { Check, KeyRound, Plus, Search, Settings2, TriangleAlert } from "lucide-react";
import { api, type AppInstalled, type AppParam, type BotCard, type HostApps } from "../api";
import { Select } from "../controls";
import { ts, useT } from "../i18n";
import { fail, toast, useStore } from "../store";
import { Modal } from "../ui";
import { AppAlephResources } from "./AppAlephResources";
import { PeerPicker, usePeerRows } from "./AppPeerPicker";
import { adapterAddress, adapterScope, createGrant, grantsOf, matchingGrants, resourcePeers, resourcePrefix, running, shortName, unhealthy, validAdapterURL, type ResourcePeer } from "./AppResourceKeys";
import { SecretField } from "./AppShared";

type Values = Record<string, string>;
type Assistant = { profile: string; label: string; peer: string; scope: string };
type Binding = Assistant & { name: string };

// 只在主机、实例、助手、地址和密钥摘要全部匹配时显示归属。读不到时仍可按短名撤销。
function useBindings(host: string, instance: string, params: Values, peers: ResourcePeer[], refs: string[]) {
  const t = useT();
  const [bots, setBots] = useState<BotCard[]>([]);
  const [state, setState] = useState<{ key: string; links: Binding[] }>();
  useEffect(() => {
    if (!host) return;
    let active = true;
    api.crew().then((r) => { if (active) setBots(r.bots.filter((b) => b.ready && !!b.profile && b.profile !== "default")); }).catch(fail);
    return () => { active = false; };
  }, [host]);
  const assistants = peers.flatMap((p) => {
    const to = adapterAddress(p.host, host, instance, params.public_url);
    if (!to.ready) return [];
    return [{ profile: "", label: t("默认助手") }, ...bots.filter((b) => b.host === p.host && b.container === p.instance)
      .map((b) => ({ profile: b.profile, label: b.name + " · " + b.profile }))].map((a) => ({ ...a, peer: p.key,
        scope: adapterScope(host, instance, p.host, p.instance, a.profile, to.local, to.endpoint) }));
  });
  const key = JSON.stringify([assistants, params.grants, refs.filter((v) => v.startsWith("aleph-res-"))]);
  useEffect(() => {
    if (!crypto.subtle || !params.grants) return;
    let active = true;
    const grants = grantsOf(params.grants);
    Promise.all(assistants.map(async (a) => matchingGrants(grants, await resourcePrefix(a.scope), refs)
      .map((g) => ({ ...a, name: g.name })))).then((lists) => {
        if (active) setState({ key, links: lists.flat() });
      }).catch(fail);
    return () => { active = false; };
  }, [key]);
  return { assistants, links: state?.key === key ? state.links : [] };
}

function suggestName(instance: string, profile: string, used: string[]) {
  const base = [instance, profile].filter(Boolean).join("-").toLowerCase().replace(/[^a-z0-9-]+/g, "-").slice(0, 31);
  let name = base;
  for (let i = 2; used.includes(name); i++) name = base.slice(0, 30 - String(i).length) + "-" + i;
  return name;
}

export function AdapterSettings({ host, instance, params, values, installed, secret, known, busy, onBusy, onKnown, onSecret, onValue, onInstance }: {
  host: string; instance: string; params: AppParam[]; values: Values; installed?: AppInstalled; secret: string; known: string[]; busy: boolean;
  onBusy: (busy: boolean) => void; onKnown: (refs: string[]) => void; onSecret: (name: string) => void;
  onValue: (name: string, value: string) => void; onInstance?: (name: string) => void;
}) {
  const t = useT();
  const original = installed ? installed.params ?? {} : undefined;
  const owner = useStore((s) => s.boot?.user?.role === "owner");
  const hosts = useStore((s) => s.hosts);
  const [adding, setAdding] = useState(false);
  const [chosen, choose] = useState("");
  const [profile, setProfile] = useState("");
  const [name, setName] = useState("");
  const [remoteNames, setRemoteNames] = useState<string[]>([]);
  const [error, setError] = useState(false);
  const local = usePeerRows(host, !!host && owner);
  const remote = usePeerRows(hosts.filter((h) => h.name !== host).map((h) => h.name).join(","), !!host && owner && (adding || !!values.grants));
  const upstreams = resourcePeers(local.rows, "prowlarr");
  const peers = resourcePeers([...local.rows, ...remote.rows], "hermes-docker");
  const { assistants, links } = useBindings(owner ? host : "", instance.trim(), values, peers, known);
  const grants = grantsOf(values.grants);
  const locked = !!original?.grants;
  const lockURL = (locked && !!original?.public_url) || grants.some((g) => remoteNames.includes(g.name));
  const changed = !!original && original.prowlarr !== values.prowlarr;
  const fields = Object.fromEntries(params.map((p) => [p.name, p]));
  const source = upstreams.find((x) => x.instance === values.prowlarr);
  const invalidURL = !!values.public_url && !validAdapterURL(values.public_url);
  const canGrant = !!source && running(source) && (!installed || running(installed)) && !invalidURL &&
    !!crypto.subtle && shortName.test(instance.trim()) && ![instance.trim(), instance.trim() + "-relay", instance.trim() + "-search"].includes(source.instance) &&
    grants.length < 32 && (!values.grants || !!grants.length);
  const target = peers.find((p) => p.key === chosen);
  const options = assistants.filter((a) => a.peer === chosen);
  const assistant = options.find((a) => a.profile === profile);
  const valid = shortName.test(name) && !grants.some((g) => g.name === name);
  const reset = () => { choose(""); setProfile(""); setName(""); setError(false); };
  const pick = (p: ResourcePeer, v: string) => {
    choose(p.key); setProfile(v); setError(false);
    setName(suggestName(p.instance, v, grants.map((g) => g.name)));
  };
  const save = async () => {
    if (busy || !canGrant || !assistant || !valid || !target || !running(target)) return;
    onBusy(true);
    try {
      // 面板可能已经打开很久。写入凭据前再次确认所选实例和上游，停机时仍能移除已有授权。
      const current = (await api.appsInstalled([...new Set([host, target.host])])).hosts;
      const available = (app: string, at: string, name: string) => resourcePeers(current, app)
        .some((p) => p.host === at && p.instance === name && running(p));
      if (!available("prowlarr", host, values.prowlarr) || !available("hermes-docker", target.host, target.instance) ||
        (installed && !available("aleph-search", host, installed.instance))) {
        toast(t("请检查实例状态和网络关联"), "err");
        return;
      }
      const next = await createGrant(assistant.scope, name, values.grants, async (ref, token) => {
        await api.putAppSecret(ref, token);
        onKnown([...known, ref]);
      });
      if (!next) { setError(true); return; }
      if (target.host !== host) setRemoteNames((old) => [...old, name]);
      onValue("grants", next);
      reset(); setAdding(false);
    } catch (e) { fail(e); } finally { onBusy(false); }
  };
  if (!owner) return <span className="hint">{t("只有所有者可以执行这个操作")}</span>;
  if (!host) return <span className="hint">{t("先选择主机。")}</span>;
  const unavailable = !source && !local.loading;
  const needsURL = t("跨主机接入需要适配器的 HTTPS 对外地址。");
  return <div className="search-adapter" inert={busy}>
    <div className="form-grid">
      {onInstance && <div className="field"><label htmlFor="app-inst">{t("实例名")}</label>
        <input id="app-inst" className="input mono" value={instance} disabled={!!values.grants}
          onChange={(e) => { reset(); onInstance(e.target.value); }} spellCheck={false} /></div>}
      <div className="field"><label htmlFor="adapter-prowlarr">{ts(fields.prowlarr.title)}</label>
        <Select id="adapter-prowlarr" mono disabled={locked || !!values.grants || !upstreams.length} value={values.prowlarr}
          placeholder={local.loading ? t("正在读取…") : t("请选择")} onChange={(v) => {
            if (v !== values.prowlarr) { reset(); onValue("prowlarr", v); onSecret(""); }
          }} options={[...upstreams.map((p) => ({ value: p.instance, label: p.instance, hint: unhealthy(p) ? t("不健康") : running(p) ? "" : t("未运行") })),
            ...(original && !source && values.prowlarr ? [{ value: values.prowlarr, label: values.prowlarr }] : [])]} />
        <span className="hint">{unavailable ? t("请选择同机已安装的 Prowlarr。") : source && !running(source) ? unhealthy(source) ? t("不健康") : t("未运行") : ts(fields.prowlarr.hint)}</span>
      </div>
      {["port", "public_url"].map((key) => <div className="field" key={key}><label htmlFor={"adapter-" + key}>{ts(fields[key].title)}</label>
        <input className="input mono" id={"adapter-" + key} value={values[key]} disabled={key === "public_url" && lockURL}
          aria-invalid={key === "public_url" && invalidURL} aria-describedby={key === "public_url" && invalidURL ? "adapter-url-hint" : undefined}
          inputMode={key === "port" ? "numeric" : "url"} autoComplete="off" spellCheck={false}
          onChange={(e) => { if (key === "public_url") reset(); onValue(key, e.target.value); }} />
        {key === "public_url" && invalidURL ? <span className="hint" id="adapter-url-hint" role="alert">{t("请填写小写 HTTPS 地址，使用域名或 IPv4，可带端口，最长 128 个字符，不含路径。")}</span> :
          fields[key].hint && <span className="hint">{ts(fields[key].hint)}</span>}</div>)}
      {(!!source || !!original) && <SecretField key={JSON.stringify([instance, values.prowlarr])} manual p={fields.key} id="adapter-key" instance={instance.trim() || "aleph-search"}
        value={secret} onChange={onSecret} known={known.filter((k) => !k.startsWith("aleph-res-"))} onKnown={onKnown} onSaving={onBusy}
        empty={original && !changed ? t("保持不变") : undefined} />}
    </div>
    {changed && <div className="note"><TriangleAlert /><span>{t("已更换 Prowlarr，请重新选择 API 密钥。")}</span></div>}
    {locked && <span className="hint">{t("更换来源或已有地址前，请先移除授权并应用设置。")}</span>}
    <section className="adapter-grants">
      <div className="adapter-heading"><KeyRound /><strong>{t("助手授权")}</strong><span className="muted num">{grants.length} / 32</span>
        {!adding && <button type="button" className="btn sm" disabled={!canGrant}
          onClick={() => setAdding(true)}><Plus />{t("添加授权")}</button>}
      </div>
      <p>{t("先应用授权，再到已安装的适配器中选择“接入 Hermes”。每位助手只能搜索。")}</p>
      {installed && !running(installed) && <span className="hint">{t("搜索适配器")} · {unhealthy(installed) ? t("不健康") : t("未运行")}</span>}
      {!!values.grants && !grants.length && <div className="note crit"><TriangleAlert /><span>{t("授权列表格式有误，请检查适配器配置。")}</span></div>}
      {!crypto.subtle && <span className="hint">{t("请通过 HTTPS 或本机回环地址打开面板")}</span>}
      {!!grants.length && <div className="adapter-list">{grants.map((g) => {
        const match = links.find((l) => l.name === g.name);
        return <div className="adapter-row" key={g.name}><div><b className="mono">{g.name}</b>
          {match && <small>{match.peer} · {match.label}</small>}</div>
          <button className="btn danger ghost sm" type="button" onClick={() => {
            setRemoteNames((old) => old.filter((n) => n !== g.name));
            onValue("grants", grants.filter((x) => x !== g).map((x) => x.name + ":" + x.hash).join(","));
          }}>{t("移除")}</button></div>;
      })}</div>}
      {locked && <span className="hint">{t("移除后需应用设置才能撤销。请另行断开助手并删除应用密钥。")}</span>}
      {adding && <div className="adapter-add">
        <strong>Hermes</strong>
        <PeerPicker local={host} label="Hermes" loading={local.loading || remote.loading} offline={[...local.offline, ...remote.offline]}
          items={peers.map((p) => {
            const to = adapterAddress(p.host, host, instance.trim(), values.public_url);
            return { host: p.host, name: p.instance, selected: p.key === chosen, disabled: !running(p) || !to.ready,
              note: unhealthy(p) ? t("不健康") : !running(p) ? t("未运行") : !to.ready ? needsURL : links.filter((l) => l.peer === p.key).map((l) => l.name).join(" · "),
              pick: () => pick(p, "") };
          })} />
        {target && assistant && <>
          <div className="hint">{target.key} · {target.host === host ? t("同机 · {name}", { name: instance.trim() }) : values.public_url}</div>
          <div className="form-grid">
            <div className="field"><label htmlFor="adapter-assistant">{t("助手")}</label>
              <Select id="adapter-assistant" value={profile} onChange={(v) => pick(target, v)}
                options={options.map((a) => ({ value: a.profile, label: a.label }))} /></div>
            <div className="field"><label htmlFor="adapter-name">{t("授权短名")}</label>
              <input id="adapter-name" className="input mono" autoComplete="off" spellCheck={false} maxLength={31} value={name}
                onChange={(e) => { setName(e.target.value); setError(false); }} />
              {(!valid || error) && <span className="hint">{t("短名不能重复。使用 1–31 位小写字母、数字或连字符，不能以连字符开头。")}</span>}</div>
          </div>
        </>}
        <span className="hint">{t("生成的密钥会立即存入凭据库。取消安装或修改不会删除密钥。")}</span>
        <div className="adapter-actions">
          <button className="btn sm" type="button" onClick={() => { reset(); setAdding(false); }}>{t("取消")}</button>
          <button className="btn primary sm" type="button" disabled={!canGrant || !assistant || !valid || !target || !running(target) || busy} onClick={save}>
            <Check />{t("生成授权")}</button>
        </div>
      </div>}
    </section>
  </div>;
}

export function AdapterLinks({ source, hosts, onClose, onEdit }: {
  source: ResourcePeer; hosts: HostApps[]; onClose: () => void; onEdit: () => void;
}) {
  const t = useT();
  const [peer, choose] = useState("");
  const [refs, setRefs] = useState<string[]>([]);
  useEffect(() => {
    let active = true;
    api.appSecrets().then((r) => { if (active) setRefs(r.secrets.map((s) => s.name)); }).catch(fail);
    return () => { active = false; };
  }, []);
  const bots = resourcePeers(hosts, "hermes-docker");
  const { links } = useBindings(source.host, source.instance, source.params ?? {}, bots, refs);
  const bot = bots.find((b) => b.key === peer && running(b));
  if (bot) return <AppAlephResources host={bot.host} instance={bot.instance} adapter={source} local={[]} onClose={() => choose("")} onSubmitted={onClose} />;
  const grants = grantsOf(source.params?.grants);
  return <Modal title={t("接入 Hermes")} onClose={onClose} footer={<button className="btn" type="button" onClick={onClose}>{t("关闭")}</button>}>
    <div className="prow-links">
      <div className="prow-source"><Search /><div><strong>{source.instance}</strong><small>{source.host} · Prowlarr / {source.params?.prowlarr}</small></div></div>
      <section>
        <div className="prow-heading"><b>{t("助手授权")} · {grants.length}</b>
          <button type="button" className="btn sm" onClick={onEdit}><Settings2 />{t("修改设置")}</button></div>
        {!!grants.length && <div className="adapter-tags">{grants.map((g) => <span className="badge neutral" key={g.name}>{g.name}</span>)}</div>}
        <p>{t("每位助手单独授权。网络连接不代表已获权限，请在接入后检查连接。")}</p>
        {!running(source) && <div className="note"><TriangleAlert /><span>{unhealthy(source) ? t("不健康") : t("未运行")}</span></div>}
      </section>
      <section>
        <b>Hermes · {bots.length}</b>
        <PeerPicker local={source.host} actions label="Hermes" offline={hosts.filter((h) => h.error).map((h) => h.host)}
          items={bots.map((p) => {
            const to = adapterAddress(p.host, source.host, source.instance, source.params?.public_url);
            const network = p.host === source.host && p.searchPeers?.includes(source.instance);
            const granted = links.filter((l) => l.peer === p.key).map((l) => l.name + " · " + l.label);
            return { host: p.host, name: p.instance, disabled: !running(p), pick: () => choose(p.key),
              note: unhealthy(p) ? t("不健康") : !running(p) ? t("未运行") : !to.ready ? t("跨主机接入需要适配器的 HTTPS 对外地址。") :
                [...granted, ...(network ? [t("已加入网络")] : [])].join(" / ") || t("检查连接") };
          })} />
      </section>
    </div>
  </Modal>;
}
