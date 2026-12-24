// 告警线：磁盘、内存、CPU 超过多少、持续多久才通知。默认的一套在“设置 → 通知”里改；某台主机可以单独设某一项，或者不看它。
// 恢复线服务端自动按告警线往下留一段，这里只写出来给人看，不让填两个数。
import { useCallback, useEffect, useState } from "react";
import { Gauge, Pencil, Plus } from "lucide-react";
import { api, type AlertKind, type AlertLine, type AlertLines, type AlertLinesConfig } from "../api";
import { fail, refreshHosts, toast, useStore } from "../store";
import { useCached } from "../cache";
import { Modal } from "../ui";
import { Select } from "../controls";
import { t as tr, useT } from "../i18n";

const kinds: AlertKind[] = ["disk", "memory", "cpu"];
const kindNames: Record<AlertKind, string> = { disk: "磁盘", memory: "内存", cpu: "CPU" };
/** 恢复线比告警线低多少，和服务端 notify/lines.go 的 clearGap 一致。 */
const gap: Record<AlertKind, number> = { disk: 5, memory: 10, cpu: 10 };
const durations = [1, 2, 5, 10, 15, 30, 60, 120];
const minOver = 20, maxOver = 99;

const span = (m: number) => (m === 60 ? tr("1 小时") : m > 60 && m % 60 === 0 ? tr("{n} 小时", { n: m / 60 }) : tr("{n} 分钟", { n: m }));
const lineText = (l: AlertLine) => (l.off ? tr("不通知") : `${l.over}% · ${span(l.minutes ?? 0)}`);

/** 设置页的卡片：默认的一套，下面是单独设过的主机。 */
export function AlertLinesCard({ owner, settled }: { owner: boolean; settled: (card: string) => void }) {
  const t = useT();
  const [cfg, setCfg] = useCached<AlertLinesConfig>("settings.alertlines");
  const [editing, setEditing] = useState<{ host: string; pick?: boolean } | null>(null);
  const hosts = useStore((s) => s.hosts);
  const load = useCallback(() => { api.alertLines().then(setCfg).catch(fail).finally(() => settled("lines")); }, [setCfg, settled]);
  useEffect(load, [load]);
  if (!cfg) return null;
  const own = Object.keys(cfg.hosts).sort();
  const free = hosts.filter((h) => !cfg.hosts[h.name]);
  const row = (host: string, lines: AlertLines) => (
    <div key={host} className="nt-row al-item">
      <b className="ellipsis">{host || t("默认@@告警线")}</b>
      <div className="al-values">
        {kinds.map((k) => <span key={k}>{lines[k] && <><span className="muted">{t(kindNames[k])}</span> <span className="num">{lineText(lines[k]!)}</span></>}</span>)}
      </div>
      {owner && <button className="btn ghost icon sm" onClick={() => setEditing({ host })} title={t("编辑")} aria-label={t("编辑")}><Pencil /></button>}
    </div>
  );
  return (
    <div className="card">
      <div className="card-head">
        <h2>{t("告警线")}</h2>
        <span className="muted hide-sm">{t("使用率超过多少、持续多久才通知")}</span>
        <span className="grow" />
        {owner && free.length > 0 && <button className="btn sm" onClick={() => setEditing({ host: "", pick: true })}><Plus />{t("单独设一台主机")}</button>}
      </div>
      <div className="card-body col" style={{ gap: 10 }}>
        {row("", cfg.default)}
        {own.map((h) => row(h, cfg.hosts[h]))}
        <div className="hint">{t("磁盘看用得最满的那个挂载点。降到告警线以下一段（磁盘 5%，内存和 CPU 10%）并保持 5 分钟才算恢复，恢复了再通知一次。")}</div>
      </div>
      {editing && <AlertLinesDialog host={editing.host} pick={editing.pick ? free.map((h) => h.name) : undefined} onClose={() => setEditing(null)} onSaved={(c) => { setCfg(c); setEditing(null); }} />}
    </div>
  );
}

/** 主机页上的入口：写出这台主机现在的告警线，点开就能单独设。 */
export function HostAlertLines({ host }: { host: string }) {
  const t = useT();
  const owner = useStore((s) => s.boot?.user?.role === "owner");
  const lines = useStore((s) => s.hosts.find((h) => h.name === host)?.lines);
  const [open, setOpen] = useState(false);
  if (!lines || !owner) return null;
  const text = kinds.filter((k) => lines[k]).map((k) => `${t(kindNames[k])} ${lineText(lines[k]!)}`).join("  ");
  return (
    <>
      <button className="btn ghost sm" title={text} onClick={() => setOpen(true)}><Gauge />{t("告警线")}</button>
      {open && <AlertLinesDialog host={host} onClose={() => setOpen(false)} onSaved={() => setOpen(false)} />}
    </>
  );
}

type Draft = { mode: "follow" | "own" | "off"; over: string; minutes: number };

/** host 为空改默认的一套；pick 给了就先选一台主机。 */
function AlertLinesDialog({ host: fixed, pick, onClose, onSaved }: { host: string; pick?: string[]; onClose: () => void; onSaved: (c: AlertLinesConfig) => void }) {
  const t = useT();
  const [cfg, setCfg] = useState<AlertLinesConfig | null>(null);
  const [host, setHost] = useState(pick ? pick[0] ?? "" : fixed);
  const [draft, setDraft] = useState<Record<AlertKind, Draft> | null>(null);
  const [busy, setBusy] = useState(false);
  const isDefault = !pick && !fixed;
  useEffect(() => { api.alertLines().then(setCfg).catch((e) => { fail(e); onClose(); }); }, []); // eslint-disable-line react-hooks/exhaustive-deps
  useEffect(() => {
    if (!cfg) return;
    const one = (k: AlertKind): Draft => {
      const base = cfg.default[k]!, own = isDefault ? base : cfg.hosts[host]?.[k];
      return { mode: !own ? "follow" : own.off ? "off" : "own", over: String(own?.over ?? base.over), minutes: own?.minutes ?? base.minutes ?? 5 };
    };
    setDraft({ disk: one("disk"), memory: one("memory"), cpu: one("cpu") });
  }, [cfg, host, isDefault]);
  if (!cfg || !draft) return null;

  const bad = (d: Draft) => d.mode === "own" && !(Number.isInteger(Number(d.over)) && Number(d.over) >= minOver && Number(d.over) <= maxOver);
  const valid = kinds.every((k) => !bad(draft[k]));
  const save = async () => {
    setBusy(true);
    try {
      const lines: AlertLines = {};
      for (const k of kinds) {
        const d = draft[k];
        if (d.mode === "off") lines[k] = { off: true };
        if (d.mode === "own") lines[k] = { over: Number(d.over), minutes: d.minutes };
      }
      const next = await api.setAlertLines(host, lines);
      refreshHosts().catch(() => {});
      toast(t("告警线已保存"));
      onSaved(next);
    } catch (e) { fail(e); } finally { setBusy(false); }
  };

  return (
    <Modal title={isDefault ? t("默认的告警线") : pick ? t("单独设一台主机") : t("{host} 的告警线", { host })} onClose={onClose}
      footer={<><button className="btn" onClick={onClose}>{t("取消")}</button><button className="btn primary" disabled={busy || !valid || (!isDefault && !host)} onClick={save}>{t("保存")}</button></>}>
      {pick && (
        <div className="field"><label htmlFor="al-host">{t("主机")}</label>
          <Select id="al-host" value={host} onChange={setHost} options={pick.map((h) => ({ value: h, label: h }))} />
        </div>
      )}
      <div className="col" style={{ gap: 14, paddingBottom: 12 }}>
        {kinds.map((k) => {
          const d = draft[k], base = cfg.default[k]!;
          const set = (p: Partial<Draft>) => setDraft({ ...draft, [k]: { ...d, ...p } });
          return (
            <div key={k} className="al-row">
              <span className="al-name">{t(kindNames[k])}</span>
              <div className="al-set">
                {!isDefault && (
                  <div className="al-mode"><Select value={d.mode} onChange={(v) => set({ mode: v as Draft["mode"] })} options={[
                    { value: "follow", label: t("跟随默认（{line}）", { line: lineText(base) }) },
                    { value: "own", label: t("单独设") },
                    { value: "off", label: t("不通知") },
                  ]} /></div>
                )}
                {d.mode === "own" && (
                  <div className="al-fields">
                    <span>{t("超过")}</span>
                    <input className="input num" inputMode="numeric" value={d.over} aria-label={t("{kind}的告警线（百分比）", { kind: t(kindNames[k]) })} aria-invalid={bad(d)}
                      onChange={(e) => set({ over: e.target.value.replace(/\D/g, "").slice(0, 3) })} />
                    <span>%</span>
                    <span>{t("持续@@告警线")}</span>
                    <div className="al-span"><Select value={String(d.minutes)} onChange={(v) => set({ minutes: Number(v) })}
                      options={[...new Set([...durations, d.minutes])].sort((a, b) => a - b).map((m) => ({ value: String(m), label: span(m) }))} /></div>
                  </div>
                )}
                {d.mode === "own" && <span className={"hint" + (bad(d) ? " crit-text" : "")}>{bad(d) ? t("填 {min} 到 {max} 之间的整数", { min: minOver, max: maxOver }) : t("降到 {n}% 以下 5 分钟算恢复", { n: Number(d.over) - gap[k] })}</span>}
              </div>
            </div>
          );
        })}
      </div>
    </Modal>
  );
}
