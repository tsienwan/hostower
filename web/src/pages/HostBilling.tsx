// 主机的服务商、到期日和费用：所有者自己填的资料，面板不去服务商那边查。只有所有者看得到。
import { useState } from "react";
import { ExternalLink } from "lucide-react";
import { api, type Billing, type Host } from "../api";
import { Select } from "../controls";
import { lang, useT } from "../i18n";
import { fail, refreshHosts, toast, useStore } from "../store";
import { Modal } from "../ui";

type T = ReturnType<typeof useT>;

const cycles: Record<Billing["cycle"], { label: string; months: number }> = {
  month: { label: "每月", months: 1 }, quarter: { label: "每季度", months: 3 }, half: { label: "每半年", months: 6 }, year: { label: "每年", months: 12 }, none: { label: "不续费", months: 0 },
};
const currencies = ["USD", "EUR", "CNY", "JPY", "GBP", "HKD", "TWD", "SGD", "KRW", "CAD", "AUD", "CHF", "INR", "RUB"];

export const money = (n: number, currency: string) => new Intl.NumberFormat(lang(), { style: "currency", currency }).format(n);

/** 离到期还有多久的说法。 */
export function expiryText(t: T, b: Billing): string {
  const d = b.days ?? 0;
  return d < 0 ? t("已经过期 {n} 天（{date}）", { n: -d, date: b.expires }) : d === 0 ? t("今天到期（{date}）", { date: b.expires }) : t("还有 {n} 天到期（{date}）", { n: d, date: b.expires });
}

export const expiryTone = (b: Billing) => ((b.days ?? 0) <= 3 ? "crit" : "warn");

/** 每种币种每月合计多少：按各自的续费周期折算；不续费的、没填价格的不算。 */
export function monthlyCost(hosts: Host[]): { total: string[]; count: number } {
  const sum = new Map<string, number>();
  let count = 0;
  for (const { billing: b } of hosts) {
    const months = b?.price ? cycles[b.cycle].months : 0;
    if (!b || !months) continue;
    sum.set(b.currency, (sum.get(b.currency) ?? 0) + Number(b.price) / months);
    count++;
  }
  return { total: [...sum].sort((a, b) => a[0].localeCompare(b[0])).map(([c, n]) => money(n, c)), count };
}

export function BillingCard({ host }: { host: Host }) {
  const t = useT();
  const owner = useStore((s) => s.boot?.user?.role === "owner");
  const [editing, setEditing] = useState(false);
  const [busy, setBusy] = useState(false);
  const b = host.billing;
  if (!owner) return null;

  const renew = async () => {
    setBusy(true);
    try {
      const r = await api.renewHost(host.name, b!.expires);
      toast(t("到期日改成了 {date}", { date: r.expires }));
    } catch (e) { fail(e); } finally { await refreshHosts().catch(() => {}); setBusy(false); }
  };

  return (
    <div className="card">
      <div className="card-head">
        <h2>{t("服务商和费用")}</h2>
        <span className="grow" />
        {b?.expires && cycles[b.cycle].months > 0 && <button className={"btn sm" + (b.soon ? " primary" : "")} disabled={busy} onClick={renew} title={t("把到期日往后推一个周期。只改这里的记录，不会替你付款")}>{t("已续费")}</button>}
        <button className="btn sm" onClick={() => setEditing(true)}>{b ? t("编辑") : t("填写")}</button>
      </div>
      {!b ? <div className="card-body muted">{t("记下在哪家买的、什么时候到期、多少钱，快到期时会提醒你。")}</div> : (
        <dl className="bill">
          {b.provider && <div><dt>{t("服务商")}</dt><dd>{b.provider}</dd></div>}
          {b.expires && <div><dt>{t("到期日")}</dt><dd className={b.soon ? expiryTone(b) : ""}>{expiryText(t, b)}</dd></div>}
          <div><dt>{t("续费")}</dt><dd>{t(cycles[b.cycle].label)}{b.price && <> · {money(Number(b.price), b.currency)}</>}</dd></div>
          {b.url && <div><dt>{t("续费页面")}</dt><dd><a href={b.url} target="_blank" rel="noopener noreferrer">{new URL(b.url).hostname} <ExternalLink size={12} /></a></dd></div>}
          {b.note && <div className="wide"><dt>{t("备注")}</dt><dd className="pre">{b.note}</dd></div>}
        </dl>
      )}
      {editing && <BillingDialog host={host} onClose={() => setEditing(false)} />}
    </div>
  );
}

function BillingDialog({ host, onClose }: { host: Host; onClose: () => void }) {
  const t = useT();
  const others = useStore((s) => s.hosts).map((h) => h.billing).filter((x) => !!x);
  const [b, setB] = useState<Billing>(host.billing ?? { provider: "", expires: "", cycle: "month", price: "", currency: "", note: "", url: "" });
  const [busy, setBusy] = useState(false);
  const set = (k: keyof Billing) => (v: string) => setB((x) => ({ ...x, [k]: v }));
  // 没填过价格时，先选上别的主机用的币种。
  const currency = b.currency || others.find((x) => x.currency)?.currency || "USD";
  const names = new Intl.DisplayNames(lang(), { type: "currency" });

  const save = async () => {
    setBusy(true);
    try {
      await api.saveHostBilling(host.name, { ...b, currency });
      await refreshHosts();
      onClose();
    } catch (e) { fail(e); } finally { setBusy(false); }
  };

  return (
    <Modal title={t("{host} 的服务商和费用", { host: host.name })} onClose={onClose}
      footer={<><button className="btn" onClick={onClose}>{t("取消")}</button><button className="btn primary" disabled={busy} onClick={save}>{t("保存")}</button></>}>
      <div className="form-grid">
        <div className="field">
          <label htmlFor="b-provider">{t("服务商")}</label>
          <input id="b-provider" className="input" list="b-providers" maxLength={60} value={b.provider} onChange={(e) => set("provider")(e.target.value)} autoComplete="off" autoFocus />
          <datalist id="b-providers">{[...new Set(others.map((x) => x.provider).filter(Boolean))].map((p) => <option key={p} value={p} />)}</datalist>
        </div>
        <div className="field">
          <label htmlFor="b-expires">{t("到期日")}</label>
          <input id="b-expires" className="input" type="date" value={b.expires} onChange={(e) => set("expires")(e.target.value)} />
        </div>
        <div className="field">
          <label htmlFor="b-cycle">{t("续费周期")}</label>
          <Select id="b-cycle" value={b.cycle} onChange={set("cycle")} options={Object.entries(cycles).map(([value, c]) => ({ value, label: t(c.label) }))} />
        </div>
        <div className="field">
          <label htmlFor="b-price">{b.cycle === "none" ? t("价格") : t("每次续费的价格")}</label>
          <div className="bill-price">
            <input id="b-price" className="input num" inputMode="decimal" value={b.price} onChange={(e) => set("price")(e.target.value.replace(",", "."))} autoComplete="off" />
            <Select value={currency} onChange={set("currency")} options={[...new Set([currency, ...currencies])].map((c) => ({ value: c, label: c, hint: names.of(c) }))} />
          </div>
        </div>
      </div>
      <div className="field">
        <label htmlFor="b-url">{t("续费页面")}</label>
        <input id="b-url" className="input mono" type="url" value={b.url} onChange={(e) => set("url")(e.target.value)} placeholder="https://" spellCheck={false} autoComplete="off" />
      </div>
      <div className="field">
        <label htmlFor="b-note">{t("备注")}</label>
        <textarea id="b-note" className="textarea" rows={2} maxLength={500} value={b.note} onChange={(e) => set("note")(e.target.value)} />
      </div>
    </Modal>
  );
}
