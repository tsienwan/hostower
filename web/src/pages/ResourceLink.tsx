// 复用 /link/agent 的来源校验和所有者会话。配对不赋予会话令牌写入应用密钥或审批的能力。
import { useEffect, useState } from "react";
import { useNavigate } from "react-router-dom";
import { Check, CircleCheck, Link2, LoaderCircle, TriangleAlert } from "lucide-react";
import { api, type Req } from "../api";
import { useT } from "../i18n";
import { afterSubmit } from "../quick";
import { useStore } from "../store";
import { withVerify } from "../verify";
import { remoteAddress, resourcePeers, resourcePrefix, resourceScope, running, shortName } from "./AppResourceKeys";

type Destination = {
  host: string; instance: string; profile: string; mode: "search" | "confirm" | "auto";
  display: string; local: string; endpoint: string;
};

async function resolveTarget(proof: string, from: string, fallback: string): Promise<Destination | null> {
  const q = new URLSearchParams(proof);
  const host = q.get("host") ?? "", instance = q.get("instance") ?? "", profile = q.get("profile") ?? "";
  const mode = q.get("mode");
  if (!crypto.subtle || !q.get("nonce") || !host || host.length > 256 || /[\s,\/]/.test(host) || !shortName.test(instance)
    || (profile && (!/^[a-z0-9][a-z0-9-]{0,39}$/.test(profile) || profile === "default"))
    || (mode !== "search" && mode !== "confirm" && mode !== "auto")) return null;
  const [{ hosts }, crew] = await Promise.all([api.appsInstalled([host]), profile ? api.crew() : null]);
  if (hosts.length !== 1 || hosts[0].host !== host || !resourcePeers(hosts, "hermes-docker").some((h) => h.instance === instance && running(h))) return null;
  const bot = crew?.bots.find((b) => b.host === host && b.container === instance && b.profile === profile && b.ready);
  if (profile && !bot) return null;
  // 同机只在对外地址唯一匹配时走专网。跨机只能连接发起页面本身，不能传入其他地址或路径。
  const sources = resourcePeers(hosts, "aleph").filter((a) =>
    [a.params?.public_url, ...(a.params?.alt_urls ?? "").split(/[\s,]+/)].some((raw) => {
      if (!raw) return false;
      try { return new URL(raw).origin === from; } catch { return false; }
    }));
  if (sources.length > 1 || (sources.length === 1 && !running(sources[0]))) return null;
  const local = sources[0]?.instance ?? "";
  const endpoint = local ? "" : from + "/agent-resources";
  if (endpoint && !remoteAddress(endpoint)) return null;
  return { host, instance, profile, mode, display: bot ? bot.name + " · " + profile : fallback, local, endpoint };
}

export function ResourceLink({ from }: { from: string | null }) {
  const t = useT();
  const nav = useNavigate();
  const owner = useStore((s) => s.boot?.user?.role === "owner");
  const [proof] = useState(() => location.hash.slice(1));
  const [opener] = useState(() => window.opener as Window | null);
  const [dest, setDest] = useState<Destination | null>(null);
  const [step, setStep] = useState<"loading" | "confirm" | "waiting" | "running" | "done" | "failed">("loading");
  const [reason, setReason] = useState("");
  const [request, setRequest] = useState("");
  const fallback = t("默认助手");
  const invalid = t("无法核对助手或 Aleph 地址，请回到 Aleph 重新选择。");
  const interrupted = t("配对未完成。请检查请求状态后再重新配对。");
  const finish = (ok: boolean, message = "") => {
    setStep(ok ? "done" : "failed");
    setReason(message);
    if (from && opener) opener.postMessage({ type: "hostower.resources.result", v: 1, proof, ok }, from);
  };

  useEffect(() => {
    if (!owner || !opener || !from || step !== "loading") return;
    let active = true;
    resolveTarget(proof, from, fallback).then((d) => {
      if (!active) return;
      if (!d) { setStep("failed"); setReason(invalid); return; }
      setDest(d);
      setStep("confirm");
    }, () => { if (active) { setReason(invalid); setStep("failed"); } });
    return () => { active = false; };
  }, [owner, opener, from, proof]);

  useEffect(() => {
    if (!dest || !from || !opener || !owner || step !== "waiting") return;
    let accepted = false;
    const receive = async (event: MessageEvent) => {
      if (accepted || event.origin !== from || event.source !== opener || event.data?.v !== 1 ||
        event.data.type !== "hostower.resources.key" || event.data.proof !== proof) return;
      accepted = true;
      clearTimeout(timer);
      const key = event.data.key;
      if (typeof key !== "string" || !/^aleph_res_[a-zA-Z0-9_-]{43}$/.test(key)) return finish(false, interrupted);
      setStep("running");
      try {
        const { host, instance, profile, mode, local, endpoint } = dest;
        const prefix = await resourcePrefix(resourceScope(host, instance, profile, local, endpoint));
        const secret = prefix + crypto.randomUUID().replaceAll("-", "").slice(0, 16);
        await withVerify(() => api.putAppSecret(secret, key));
        const result = await withVerify(() => api.appAlephResources({ op: "connect", host, instance, profile, mode, local, endpoint, secret }));
        const requests = result.requests;
        if (!Array.isArray(requests) || requests.length !== 1) return finish(false, interrupted);
        setRequest(requests[0].id);
        await afterSubmit(nav, requests, { stay: true });
      } catch (err) { finish(false, err instanceof Error ? err.message : interrupted); }
    };
    const timer = window.setTimeout(() => finish(false, interrupted), 15 * 60_000);
    window.addEventListener("message", receive);
    opener.postMessage({ type: "hostower.resources.ready", v: 1, proof }, from);
    return () => { window.removeEventListener("message", receive); clearTimeout(timer); };
  }, [dest, from, opener, proof, owner, step]);

  useEffect(() => {
    if (!request || step !== "running") return;
    let active = true, timer = 0, failures = 0;
    const tick = async () => {
      let r: Req | undefined;
      try { r = await api.request(request); failures = 0; } catch { failures++; }
      if (!active) return;
      if (failures >= 4 || (r && r.state !== "pending" && r.state !== "running")) return finish(r?.state === "done", interrupted);
      timer = window.setTimeout(tick, 1800);
    };
    void tick();
    return () => { active = false; clearTimeout(timer); };
  }, [request, step]);

  const ready = from && owner && opener;
  return <div className="page link-page resource-link">
    <div className="topbar"><h1>{t("接入 Aleph 资源")}</h1></div>
    <div className="card"><div className="card-body">
      {!ready ? <div className="note warn"><TriangleAlert />{!owner ? t("只有所有者能做这件事。") : invalid}</div>
        : step === "failed" ? <div className="note warn"><TriangleAlert />{reason}</div>
        : step === "done" ? <div className="note ok"><CircleCheck />{t("配对成功。请在新的会话里试搜。")}</div>
        : step === "confirm" && dest ? <>
          <div className="link-who"><Link2 /><div><b>{from}</b><span className="muted">{t("请核对来源和助手。配对将替换这位助手现有的资源连接。")}</span></div></div>
          <dl>
            <div><dt>{t("助手")}</dt><dd>{dest.display}</dd></div>
            <div><dt>{t("主机")}</dt><dd>{dest.host} / {dest.instance}</dd></div>
            <div><dt>{t("Aleph 地址")}</dt><dd>{dest.local || dest.endpoint}</dd></div>
            <div><dt>{t("助手授权")}</dt><dd>{dest.mode === "search" ? t("仅搜索") : dest.mode === "auto" ? t("自动保存") : t("确认后保存")}</dd></div>
          </dl>
          <div className="hint">{dest.profile ? t("只重载这位助手。它正在回复时，请稍后重试。") : t("会重启整个 Hermes 实例，请等所有助手完成回复。不同用户请分开部署。")}</div>
          <div className="row link-actions"><button className="btn" onClick={() => finish(false, t("取消"))}>{t("取消")}</button>
            <button className="btn primary" onClick={() => setStep("waiting")}><Check />{t("确认并配对")}</button></div>
        </> : <>
          <div className="row"><LoaderCircle className="spin" />{step === "running" ? t("等这个请求批准和执行完…") : t("正在核对配对信息…")}</div>
          {step === "waiting" && <p className="hint">{t("请查看 Aleph 是否提示验证身份。完成后回到此窗口审批。")}</p>}
          {request && <a className="btn" target="_blank" rel="noopener noreferrer" href={"/requests/" + encodeURIComponent(request)}>{t("查看请求")}</a>}
        </>}
      {(!ready || step === "done" || step === "failed") && <div className="row link-actions"><button className="btn" onClick={() => window.close()}>{t("关闭窗口")}</button></div>}
    </div></div>
  </div>;
}
