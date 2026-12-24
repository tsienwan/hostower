// 总览上的“需要处理”：只有真有事时才出现。快到期的主机，和安全体检里要紧的几项。
import { useEffect, useState } from "react";
import { Link } from "react-router-dom";
import { CalendarClock, ChevronRight, ShieldAlert } from "lucide-react";
import { api, type CheckupAlerts } from "../api";
import { cached, remember } from "../cache";
import { useT } from "../i18n";
import { useStore } from "../store";
import { expiryText, expiryTone } from "./HostBilling";
import { checkText } from "./HostCheckup";
import { AliasOf } from "../HostAlias";

const MAX = 5;

export function AttentionCard() {
  const t = useT();
  const [checks, setChecks] = useState<CheckupAlerts | undefined>(() => cached<CheckupAlerts>("checkups"));
  const [all, setAll] = useState(false);
  const hosts = useStore((s) => s.hosts);
  useEffect(() => {
    let live = true, timer = 0;
    // 后台还在查时隔几秒再问一次；查完就不问了。
    const load = () => api.checkups().then((r) => {
      if (!live) return;
      setChecks(remember("checkups", r));
      if (r.checking) timer = window.setTimeout(load, 5000);
    }).catch(() => {});
    load();
    return () => { live = false; window.clearTimeout(timer); };
  }, []);

  const rows = [
    ...hosts.filter((h) => h.billing?.soon).sort((a, b) => a.billing!.days! - b.billing!.days!).map((h) => ({ key: "exp:" + h.name, host: h.name, icon: <CalendarClock className={expiryTone(h.billing!)} />, to: `/hosts/${encodeURIComponent(h.name)}`,
      text: [expiryText(t, h.billing!) + (h.billing!.provider && " · " + h.billing!.provider)] })),
    ...(checks?.hosts ?? []).map((h) => ({ key: "chk:" + h.host, host: h.host, icon: <ShieldAlert className="crit" />, to: `/hosts/${encodeURIComponent(h.host)}?tab=security`, text: h.items.map((i) => checkText(t, i)) })),
  ];
  if (rows.length === 0) return null;
  const shown = all ? rows : rows.slice(0, MAX);
  return (
    <div className="card att">
      <div className="card-head"><h2>{t("需要处理")}</h2><span className="muted num">{rows.length}</span></div>
      <ul className="att-list">
        {shown.map((r) => (
          <li key={r.key}>
            <Link to={r.to} className="att-row">
              {r.icon}
              <span className="host-names"><b>{r.host}</b><AliasOf host={r.host} /></span>
              <span className="att-text">{r.text.map((x) => <span key={x}>{x}</span>)}</span>
              <ChevronRight className="muted" />
            </Link>
          </li>
        ))}
      </ul>
      {rows.length > shown.length && <button className="link-btn att-more" onClick={() => setAll(true)}>{t("再显示 {n} 条", { n: rows.length - shown.length })}</button>}
    </div>
  );
}
