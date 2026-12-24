// 指标端点：给 Prometheus / Grafana 签发一个只能读 /metrics 的令牌。令牌只在签发时显示一次。
import { useCallback, useEffect, useState } from "react";
import { Copy, KeyRound, TriangleAlert } from "lucide-react";
import { api, type MetricsTokenView } from "../api";
import { askConfirm } from "../dialogs";
import { fail, toast } from "../store";
import { useCached } from "../cache";
import { stamp } from "../ui";
import { VerifyCancelled, withVerify } from "../verify";
import { useT } from "../i18n";

export function MetricsTokenSettings({ owner, settled }: { owner: boolean; settled: (card: string) => void }) {
  const t = useT();
  const [view, setCachedView] = useCached<MetricsTokenView>("settings.metrics");
  // 签发时返回的内容带着令牌原文：它只显示这一次（放在 issued 里），记下来的那份要去掉。
  const setView = useCallback((v: MetricsTokenView) => setCachedView({ ...v, token: undefined }), [setCachedView]);
  const [fresh, setFresh] = useState(false); // 这次打开以后读到过：在那之前不知道现在有没有令牌，不能签发
  const [busy, setBusy] = useState(false);
  const [issued, setIssued] = useState("");

  const load = useCallback(() => { if (owner) api.metricsToken().then((v) => { setView(v); setFresh(true); }).catch(fail).finally(() => settled("metrics")); }, [owner, setView, settled]);
  useEffect(() => { load(); }, [load]);
  if (!owner || !view) return null;

  const issue = async () => {
    if (view.enabled && !(await askConfirm(t("重新签发后，原来的令牌立刻失效，用它抓取的监控系统要换上新的。")))) return;
    setBusy(true);
    try {
      const v = await withVerify(() => api.metricsTokenCreate());
      setIssued(v.token ?? "");
      setView(v);
    } catch (e) {
      if (!(e instanceof VerifyCancelled)) fail(e);
    } finally { setBusy(false); }
  };
  const disable = async () => {
    if (!(await askConfirm(t("停用后，/metrics 不再回应任何请求，直到重新签发令牌。")))) return;
    setBusy(true);
    try { setView(await api.metricsTokenDelete()); setIssued(""); toast(t("已停用")); } catch (e) { fail(e); } finally { setBusy(false); }
  };
  const copy = (text: string) => navigator.clipboard.writeText(text).then(() => toast(t("已复制")));
  const scrape = `scrape_configs:\n  - job_name: hostower\n    scheme: ${view.endpoint.startsWith("https") ? "https" : "http"}\n    metrics_path: /metrics\n    authorization:\n      credentials: ${issued || "<token>"}\n    static_configs:\n      - targets: ["${view.endpoint.replace(/^https?:\/\//, "").replace(/\/metrics$/, "")}"]`;

  return (
    <div className="card">
      <div className="card-head">
        <h2>{t("指标端点")}</h2>
        <span className="muted hide-sm">{t("让 Prometheus、Grafana 抓取主机的指标")}</span>
        <span className="grow" />
        <span className={"badge " + (view.enabled ? "ok" : "neutral")}>{view.enabled ? t("已开启") : t("未开启")}</span>
      </div>
      <div className="card-body">
        <div className="setting-row">
          <div>
            <div className="setting-name">{t("指标令牌")}</div>
            <div className="setting-desc">
              {t("这个令牌只能读 /metrics，别的接口都用不了；同一时间只有一个，重新签发会替换掉旧的。令牌只显示一次，签发前要先验证身份。")}
              {view.enabled && view.createdAt && <><br />{t("现在的令牌由 {user} 在 {time} 签发。", { user: view.createdBy ?? "", time: stamp(view.createdAt) })}</>}
            </div>
          </div>
          <div className="row" style={{ gap: 8, flexWrap: "wrap" }}>
            <button className="btn primary sm" disabled={busy || !fresh} onClick={issue}><KeyRound />{view.enabled ? t("重新签发") : t("签发")}</button>
            {view.enabled && <button className="btn sm danger" disabled={busy || !fresh} onClick={disable}>{t("停用")}</button>}
          </div>
        </div>

        {issued && (
          <div className="note warn" style={{ marginTop: 14 }}>
            <TriangleAlert />
            <div className="col" style={{ gap: 8, minWidth: 0, flex: 1 }}>
              <span>{t("指标令牌已签发。它只显示这一次，关掉这个提示就再也看不到了；丢了就重新签发。")}</span>
              <div className="cb-code" style={{ maxWidth: "100%" }}>
                <span className="mono ellipsis" style={{ fontSize: 13, letterSpacing: 0 }}>{issued}</span>
                <button className="btn ghost icon sm" title={t("复制")} aria-label={t("复制")} onClick={() => copy(issued)}><Copy /></button>
              </div>
              <div><button className="btn sm" onClick={() => setIssued("")}>{t("我已保存好")}</button></div>
            </div>
          </div>
        )}

        <div className="col" style={{ gap: 6, marginTop: 18 }}>
          <div className="row" style={{ justifyContent: "space-between" }}>
            <span className="section-title">{t("Prometheus 配置")}</span>
            <button className="btn ghost icon sm" title={t("复制")} aria-label={t("复制")} onClick={() => copy(scrape)}><Copy /></button>
          </div>
          <pre className="code">{scrape}</pre>
          <div className="hint">{t("输出的是面板已有的采样数据（在线状态、CPU、内存、磁盘、网络、容器占用、流量用量），抓取不会在主机上运行任何命令。每分钟最多抓 30 次。")}</div>
        </div>
      </div>
    </div>
  );
}
