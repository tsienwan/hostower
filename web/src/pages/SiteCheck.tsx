// “网络”页站点表里的网站检查：上次检查的结果、响应时间，和对某个站点关掉检查的按钮。
// 检查由服务端做（internal/gateway/sitewatch.go），没有通知渠道订阅时不检查，这里也就不显示结果。
import { HeartOff, HeartPulse } from "lucide-react";
import { useState } from "react";
import { Link } from "react-router-dom";
import { api, type SiteCheck } from "../api";
import { fail, toast, useStore } from "../store";
import { ago } from "../ui";
import { useT } from "../i18n";

export function SiteCheckLine({ check }: { check: SiteCheck }) {
  const t = useT();
  if (check.off) return <small className="site-check muted">{t("没有检查能不能打开")}</small>;
  if (!check.at) return null;
  if (check.problem === "private") return <small className="site-check muted">{t("域名指向内网地址，没有检查")}</small>;
  const what = check.problem === "http" ? t("返回 {code}", { code: check.code ?? 0 }) : check.problem === "cert" ? t("证书有问题") : check.problem ? t("打不开") : t("能打开");
  return (
    <small className="site-check muted" title={check.error}>
      <span className={"dot " + (check.problem ? "crit" : "ok")} />
      <span className={check.problem ? "crit-text" : undefined}>{what}</span>
      {!check.problem && check.ms ? <span>{check.ms} ms</span> : null}
      <span>{ago(check.at)}</span>
      {check.error && <span className="site-check-err">{check.error}</span>}
    </small>
  );
}

export function SiteCheckButton({ host, address, check, onChange }: { host: string; address: string; check: SiteCheck; onChange: (c: SiteCheck) => void }) {
  const t = useT();
  const can = useStore((s) => s.boot?.user?.role === "owner" || s.boot?.user?.role === "ops");
  const [busy, setBusy] = useState(false);
  if (!can) return null;
  const label = check.off ? t("检查这个网站能不能打开") : t("不再检查能不能打开");
  const flip = async () => {
    setBusy(true);
    try {
      await api.setSiteCheck(host, address, !!check.off);
      onChange({ at: 0, off: !check.off });
      toast(check.off ? t("会检查 {site}，几分钟后看得到结果", { site: address }) : t("不再检查 {site}", { site: address }));
    } catch (e) { fail(e); } finally { setBusy(false); }
  };
  return <button className="btn ghost icon sm" title={label} aria-label={label} disabled={busy} onClick={flip}>{check.off ? <HeartOff /> : <HeartPulse />}</button>;
}

export function SiteCheckHint({ on }: { on: boolean }) {
  const t = useT();
  return (
    <p className="hint" style={{ marginBottom: 0 }}>{on
      ? t("面板每 5 分钟像普通访客一样打开一次这些网站的首页，连续两次打不开就通知。返回 4xx 算正常（很多网站要先登录）；用 IP 地址的不检查。")
      : <>{t("没有通知渠道订阅“网站打不开”，所以不检查这些网站能不能打开。")} <Link to="/settings?tab=notify">{t("去设置通知")}</Link></>}</p>
  );
}
