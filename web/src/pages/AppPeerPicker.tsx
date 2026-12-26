// 选择实际安装的容器。主机和实例名共同标识一项，别名只用于显示和检索。
import { useEffect, useState, type ReactNode } from "react";
import { Bot, Check, ChevronRight, Loader2, Network, Server, Search } from "lucide-react";
import { api, type HostApps } from "../api";
import { useStore } from "../store";
import { AliasText } from "../HostAlias";
import { useT } from "../i18n";
import { Modal } from "../ui";

export type PeerOption = {
  host: string; name: string; selected?: boolean; disabled?: boolean;
  note?: string; pick: () => void;
};

export function PeerPicker({ items, id, label, local, offline = [], loading, actions, compact, icon, showHosts }: {
  items: PeerOption[]; id?: string; label: string; local: string; offline?: string[]; loading?: boolean; actions?: boolean; compact?: boolean;
  icon?: ReactNode; showHosts?: boolean;
}) {
  const t = useT();
  const [query, setQuery] = useState("");
  const hosts = useStore((s) => s.hosts);
  const alias = new Map(hosts.map((h) => [h.name, h.alias]));
  const q = query.toLowerCase().trim();
  const groups = new Map<string, PeerOption[]>();
  for (const item of items) {
    if (q && ![item.name, item.host, alias.get(item.host)].some((s) => s?.toLowerCase().includes(q))) continue;
    const group = groups.get(item.host) ?? [];
    group.push(item);
    groups.set(item.host, group);
  }
  const names = [...groups.keys()].sort((a, b) => Number(b === local) - Number(a === local) || a.localeCompare(b));
  const grouped = showHosts || items.some((item) => item.host !== local);
  const filter = t("搜索主机、别名或容器");
  return <div className="peer-directory" role="group" aria-label={label}>
    {(items.length > 4 || query || grouped) && <div className="peer-filter">
      <Search /><input className="input" type="search" value={query} aria-label={filter} placeholder={filter}
        onChange={(e) => setQuery(e.target.value)} />
    </div>}
    {!!names.length && <div className={compact ? "prow-picker" : "peer-list"}>
      {names.map((name, i) => {
        const options = groups.get(name)!;
        return <div className="peer-host" key={name}>
          {grouped && <div className="peer-title"><Server /><strong>{name}</strong><AliasText alias={alias.get(name)} /><span>{options.length}</span></div>}
          {options.map((v, j) => <button className={compact ? undefined : "prow-entry"} type="button" key={v.name}
            id={!i && !j ? id : undefined} disabled={v.disabled} aria-pressed={actions ? undefined : !!v.selected}
            aria-label={name + " / " + v.name + (v.note ? " · " + v.note : "")} onClick={v.pick}>
            {!compact && (icon ?? (actions ? <Bot /> : <Network />))}<span>{v.name}{v.note && <small>{v.note}</small>}</span>
            {actions ? <ChevronRight /> : compact ? <i>{v.selected && <Check />}</i> : v.selected && <Check />}
          </button>)}
        </div>;
      })}
    </div>}
    {loading && <span className="hint"><Loader2 className="spin" size={14} /> {t("正在读取…")}</span>}
    {!loading && !names.length && <span className="hint">{t("没有匹配的容器")}</span>}
    {!!offline.length && <details className="hint peer-offline"><summary>{t("无法读取的主机")} · {offline.length}</summary>
      {offline.map((name) => <div key={name}>{name} <AliasText alias={alias.get(name)} /></div>)}
    </details>}
  </div>;
}

// 每批先显示已返回的主机，单台离线不影响其他主机。关闭面板后不再请求下一批。
export function useAlephPeers(host: string, remote: boolean, enabled: boolean) {
  const hosts = useStore((s) => s.hosts);
  const names = remote ? hosts.map((h) => h.name).filter((h) => h !== host).join(",") : host;
  return usePeerRows(names, enabled, api.appAlephPeers);
}

export function usePeerRows(names: string, enabled: boolean, read = api.appsInstalled) {
  const [state, setState] = useState<{ key: string; rows: HostApps[]; loading: boolean }>();
  useEffect(() => {
    if (!enabled || !names) { setState(undefined); return; }
    let active = true;
    const list = names.split(",");
    const results: HostApps[] = [];
    setState({ key: names, rows: [], loading: true });
    void (async () => {
      for (let i = 0; active && i < list.length; i += 16) {
        const batch = list.slice(i, i + 16);
        try {
          results.push(...(await read(batch)).hosts);
        } catch {
          results.push(...batch.map((h) => ({ host: h, installed: [], error: "offline" })));
        }
        if (active) setState({ key: names, rows: [...results], loading: i + 16 < list.length });
      }
    })();
    return () => { active = false; };
  }, [names, enabled, read]);
  const rows = state?.key === names && enabled ? state.rows : [];
  return { rows, offline: rows.filter((h) => h.error).map((h) => h.host),
    loading: enabled && !!names && (state?.key !== names || state.loading) };
}

export function RemoteAlephPicker({ host, value, onChange }: { host: string; value: string; onChange: (v: string) => void }) {
  const t = useT();
  const { rows, offline, loading } = useAlephPeers(host, true, true);
  const items = rows.flatMap((h) => h.installed.map((x) => {
    const base = x.params?.public_url;
    const endpoint = base ? base + "/agent-resources" : "";
    const stopped = x.containers[0]?.state !== "running";
    return { host: h.host, name: x.instance, selected: !!base && value === endpoint, disabled: stopped || !base,
      note: stopped ? t("未运行") : base || t("请先为 Aleph 配置 HTTPS 对外地址"), pick: () => onChange(endpoint) };
  }));
  return <PeerPicker compact local={host} label={t("其他主机上的 Aleph")} {...{ items, offline, loading }} />;
}

// 旧的单向信任仍可手填，也可从已安装的实例选一个已校验的 HTTPS 根地址。
export function TrustedAlephInput({ id, host, value, onChange }: {
  id: string; host?: string; value: string; onChange: (v: string) => void;
}) {
  const t = useT();
  const owner = useStore((s) => s.boot?.user?.role === "owner");
  const [open, setOpen] = useState(false);
  const hosts = useStore((s) => s.hosts);
  const names = host ? [host, ...hosts.map((h) => h.name).filter((s) => host !== s)] : [];
  const { rows, offline, loading } = usePeerRows(names.join(","), owner && open, api.appAlephPeers);
  const items = rows.flatMap((h) => h.installed.map((x) => {
    const url = x.params?.public_url;
    const stopped = x.containers[0]?.state !== "running";
    return { host: h.host, name: x.instance, disabled: stopped || !url,
      note: stopped ? t("未运行") : url || t("请先为 Aleph 配置 HTTPS 对外地址"),
      pick: () => { if (url) { onChange(url); setOpen(false); } } };
  }));
  const label = t("选择 Aleph 实例");
  const tip = t("同机容器可留空。安装后在“已安装”里点“绑定 Aleph”，通过 Docker 专网连接。");
  return <>
    <div className="binding-address">
      <input id={id} className="input mono" type="url" value={value} onChange={(e) => onChange(e.target.value)}
        placeholder="https://" spellCheck={false} autoComplete="off" />
      {owner && host && <button type="button" className="btn sm" onClick={() => setOpen(true)} aria-label={label} title={label}><Search />{t("选择实例")}</button>}
    </div>
    {owner && <span className="hint">{tip}</span>}
    {owner && host && open && <Modal title={label} onClose={() => setOpen(false)}
      footer={<button type="button" className="btn" onClick={() => setOpen(false)}>{t("取消")}</button>}>
      <div className="binding"><span className="hint">{tip}</span>
        <PeerPicker local={host} showHosts actions icon={<Network />} {...{ label, items, loading, offline }} />
      </div>
    </Modal>}
  </>;
}
