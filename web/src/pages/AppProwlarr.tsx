// 同机加入独立网络，异机只记录选择和连接地址。Hermes 按选定 Aleph 的地址单独授权。
import { useState } from "react";
import { Search, Settings2 } from "lucide-react";
import type { AppInstalled, HostApps } from "../api";
import { useT } from "../i18n";
import { useStore } from "../store";
import { Modal } from "../ui";
import { AppAlephResources } from "./AppAlephResources";
import { PeerPicker, useAlephPeers } from "./AppPeerPicker";

const peers = (value = "") => value.split(",").map((s) => s.trim()).filter(Boolean);
const running = (x: AppInstalled) => x.app === "aleph"
  ? x.containers.some((c) => c.name === x.instance && c.state === "running")
  : x.containers.length > 0 && x.containers.every((c) => c.state === "running");
const isAleph = (x: AppInstalled) => x.app === "aleph" && x.type === "compose" && x.known && !x.movedTo &&
  x.containers.some((c) => c.name === x.instance) && (x.params?.creator_browser === "on"
    ? x.containers.length === 2 && x.containers.some((c) => c.name === x.instance + "-creator-browser")
    : x.containers.length === 1);

export function AlephPicker({ id, host, remote, value, onChange, instance }: {
  id: string; host?: string; instance?: string; remote: boolean; value: string; onChange: (value: string) => void;
}) {
  const t = useT();
  const owner = useStore((s) => s.boot?.user?.role === "owner");
  const [expanded, setExpanded] = useState(!remote || !!value);
  const { rows, offline, loading } = useAlephPeers(host ?? "", remote, owner && !!host && expanded);
  if (!owner) return <span className="hint">{t("只有所有者可以执行这个操作")}</span>;
  if (!host) return <span className="hint">{t("请先选择主机，多台主机请分别设置")}</span>;
  if (!expanded) return <button id={id} type="button" className="btn sm" onClick={() => setExpanded(true)}><Search />{t("选择远端容器")}</button>;
  const selected = peers(value);
  const available = new Map(rows.flatMap((h) => h.installed.map((a) => [remote ? h.host + "/" + a.instance : a.instance, a] as const)));
  const items = [...new Set([...available.keys(), ...selected])].sort().map((key) => {
    const checked = selected.includes(key);
    const target = available.get(key);
    const busy = !remote && target?.searchOwner && target.searchOwner !== instance;
    const [at, name] = remote ? key.split("/") : [host, key];
    return { host: at, name, selected: checked, disabled: !checked && (!!busy || selected.length >= 16),
      note: busy ? t("已关联其他 Prowlarr") : !target ? (loading ? "" : t("实例不可用，取消选择后可移除")) : !running(target) ? t("未运行") : "",
      pick: () => onChange((checked ? selected.filter((v) => v !== key) : [...selected, key]).sort().join(",")) };
  });
  return <div className="peer-field">
    <PeerPicker compact local={host} label={remote ? t("其他主机上的 Aleph") : t("关联 Aleph 实例")} {...{ items, offline, loading, id }} />
    {!!items.length && <span className="hint">{t("已选实例")} · {selected.length}</span>}
  </div>;
}

export function ProwlarrLinks({ host, source, hosts, onClose, onEdit }: {
  host: string; source: AppInstalled; hosts: HostApps[]; onClose: () => void; onEdit: () => void;
}) {
  const t = useT();
  const [pair, setPair] = useState<{ bot: string; peer: string; url?: string }>();
  const [chosen, setChosen] = useState("");
  const rows = hosts.flatMap((h) => h.error ? [] : h.installed.map((x) => ({ ...x, host: h.host, key: h.host + "/" + x.instance })));
  const names = [...peers(source.params?.aleph).map((v) => host + "/" + v), ...peers(source.params?.remote_aleph)];
  const alephs = rows.filter(isAleph);
  const bots = rows.filter((x) => x.app === "hermes-docker" && x.type === "compose" && x.known && !x.movedTo);
  const peer = chosen || (names.length === 1 ? names[0] : "");
  const active = (key: string) => alephs.find((x) => x.key === key && names.includes(key) && running(x) && running(source)
    && (x.host !== host || source.searchPeers?.includes(x.instance)));
  const target = active(peer);
  const base = target?.params?.public_url;
  const url = base?.startsWith("https://") ? base + "/agent-resources" : undefined;
  const bot = bots.find((x) => x.key === pair?.bot && running(x));
  if (target && bot && pair?.peer === peer && (target.host === bot.host || (url && pair.url === url))) {
    const local = alephs.filter((x) => x.host === bot.host && running(x)).map((x) => x.instance);
    return <AppAlephResources host={bot.host} instance={bot.instance} local={local}
      {...(target.host === bot.host ? { alephInstance: target.instance } : { alephUrl: url })}
      onClose={() => setPair(undefined)} />;
  }
  const remote = source.params?.search_url || "http://" + source.params?.bind + ":" + source.params?.port;
  const selected = names.map((key) => {
    const [at, name] = key.split("/");
    const available = !!active(key);
    return { host: at, name, selected: peer === key && available, disabled: !available,
      note: !available ? t("请检查实例状态和网络关联") : at === host ? t("已加入网络") : t("远端地址") + " · " + remote,
      pick: () => { setPair(undefined); setChosen(key); } };
  });
  const items = bots.map((x) => {
    const needsURL = !!target && x.host !== target.host && !url;
    return { host: x.host, name: x.instance, disabled: !target || !running(x) || needsURL,
      note: !running(x) ? t("未运行") : needsURL ? t("请先为 Aleph 配置 HTTPS 对外地址")
        : x.searchPeers?.length ? "Aleph · " + x.searchPeers.join(" / ") : t("接入 Aleph 资源"),
      pick: () => setPair({ bot: x.key, peer, url }) };
  });
  const offline = hosts.filter((h) => h.error).map((h) => h.host);
  return (
    <Modal title={t("资源关联")} onClose={onClose} footer={<button type="button" className="btn" onClick={onClose}>{t("关闭")}</button>}>
      <div className="prow-links">
        <div className="prow-source"><Search /><div><strong>{source.instance}</strong><small>{host}{source.params?.aleph && " · http://" + source.instance + ":9696"}</small></div></div>
        <section>
          <div className="prow-heading"><b>Aleph · {names.length}</b>
            <button className="btn sm" type="button" onClick={onEdit}><Settings2 />{t("修改设置")}</button></div>
          <p>{names.length ? t("在各 Aleph 中填写对应地址和 Prowlarr 密钥，测试连接后再为助手授权。") : t("请先在修改设置中选择 Aleph 实例")}</p>
          {!!source.params?.remote_aleph && <p>{t("移除远端记录不会撤销密钥。请在对端断开，必要时更换 Prowlarr 密钥。")}</p>}
          {!!selected.length && <PeerPicker label="Aleph" local={host} items={selected} />}
        </section>
        <section>
          <div className="prow-heading"><b>Hermes · {bots.length}</b>{target && <small dir="ltr">{target.host} / {target.instance}</small>}</div>
          <p>{t("每位助手单独授权。网络连接不代表已获权限，请在接入后检查连接。")}</p>
          <PeerPicker label="Hermes" local={host} actions {...{ items, offline }} />
        </section>
      </div>
    </Modal>
  );
}
