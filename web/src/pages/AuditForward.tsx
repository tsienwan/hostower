// 审计外发：把审计的副本发到面板之外的 syslog 或 Webhook。只有所有者能改，改之前要验证身份。
import { useCallback, useEffect, useRef, useState } from "react";
import { TriangleAlert } from "lucide-react";
import { api, type AuditForwardView } from "../api";
import { fail, toast } from "../store";
import { useCached } from "../cache";
import { stamp } from "../ui";
import { Select } from "../controls";
import { VerifyCancelled, withVerify } from "../verify";
import { ts, useT } from "../i18n";

export function AuditForwardSettings({ owner, settled }: { owner: boolean; settled: (card: string) => void }) {
  const t = useT();
  // 先用上次的数据把卡片和表单都填好：只填卡片的话，空着的表单会被当成“改成不外发”。
  const [view, setView] = useCached<AuditForwardView>("settings.auditForward");
  const [kind, setKind] = useState(view?.kind ?? "");
  const [proto, setProto] = useState(view?.proto || "tls");
  const [addr, setAddr] = useState(view?.addr ?? "");
  const [url, setUrl] = useState(view?.url ?? "");
  const [token, setToken] = useState("");
  const [fresh, setFresh] = useState(false); // 这次打开以后读到过：在那之前不能保存
  const [busy, setBusy] = useState(false);

  const apply = (v: AuditForwardView) => { setView(v); setKind(v.kind); setProto(v.proto || "tls"); setAddr(v.addr); setUrl(v.url); setToken(""); };
  const dirty = !!view && (kind !== view.kind || (kind === "syslog" && (proto !== view.proto || addr !== view.addr)) || (kind === "webhook" && (url !== view.url || token !== "")));
  const editing = useRef(dirty);
  editing.current = dirty;
  // 已经在改了就只更新卡片上的状态，不冲掉正在填的。
  const load = useCallback(() => { if (owner) api.auditForward().then((v) => { if (editing.current) setView(v); else apply(v); setFresh(true); }).catch(fail).finally(() => settled("forward")); }, [owner, settled]); // eslint-disable-line react-hooks/exhaustive-deps
  useEffect(() => { load(); }, [load]);
  // 开着的时候每 15 秒看一眼积压和最近的错误。
  useEffect(() => {
    if (!owner || !view?.kind) return;
    const id = setInterval(() => api.auditForward().then(setView).catch(() => {}), 15000);
    return () => clearInterval(id);
  }, [owner, view?.kind]);
  if (!owner || !view) return null;

  const ready = kind === "" || (kind === "syslog" ? addr.trim() !== "" : url.trim() !== "");
  const save = async () => {
    setBusy(true);
    try {
      apply(await withVerify(() => api.auditForwardSet({ kind, proto: kind === "syslog" ? proto : "", addr: kind === "syslog" ? addr.trim() : "", url: kind === "webhook" ? url.trim() : "", token })));
      toast(t("已保存"));
    } catch (e) {
      if (!(e instanceof VerifyCancelled)) fail(e);
    } finally { setBusy(false); }
  };
  const plain = (kind === "syslog" && proto !== "tls") || (kind === "webhook" && url.startsWith("http://"));

  return (
    <div className="card">
      <div className="card-head">
        <h2>{t("审计外发")}</h2>
        <span className="muted hide-sm">{t("在面板之外留一份改不了的审计副本")}</span>
        <span className="grow" />
        <span className={"badge " + (view.kind ? (view.lastError ? "warn" : "ok") : "neutral")}>{view.kind ? (view.lastError ? t("发送失败，重试中") : t("已开启")) : t("未开启")}</span>
      </div>
      <div className="card-body">
        <div className="setting-desc" style={{ marginBottom: 14 }}>
          {t("每写一条审计，就把同一条记录（带序号和哈希）发到你指定的地方。面板被攻破后，数据库里的审计可能被动手脚，发出去的那一份改不了。它只发副本，不影响审计本身；接收端连不上时攒着，恢复后按顺序补发。")}
        </div>
        <div className="col" style={{ gap: 14 }}>
        <div className="field"><label htmlFor="af-kind">{t("发到哪里")}</label>
          <Select id="af-kind" value={kind} onChange={setKind} options={[{ value: "", label: t("不外发") }, { value: "syslog", label: "syslog" }, { value: "webhook", label: "Webhook" }]} />
        </div>
        {kind === "syslog" && <>
          <div className="field"><label htmlFor="af-proto">{t("传输方式")}</label>
            <Select id="af-proto" value={proto} onChange={setProto} options={[{ value: "tls", label: t("TLS（加密，推荐）") }, { value: "tcp", label: "TCP" }, { value: "udp", label: "UDP" }]} />
          </div>
          <div className="field"><label htmlFor="af-addr">{t("接收端地址")}</label>
            <input id="af-addr" className="input mono" value={addr} onChange={(e) => setAddr(e.target.value)} placeholder="logs.example.com:6514" spellCheck={false} />
            <span className="hint">{t("写成 主机:端口。消息是 RFC 5424 格式，正文是这条记录的 JSON；TCP 和 TLS 上一行一条。")}</span>
          </div>
        </>}
        {kind === "webhook" && <>
          <div className="field"><label htmlFor="af-url">{t("Webhook 地址")}</label>
            <input id="af-url" className="input mono" value={url} onChange={(e) => setUrl(e.target.value)} placeholder="https://logs.example.com/hostower" spellCheck={false} />
            <span className="hint">{t("面板用 POST 发 JSON：{\"source\":\"hostower\",\"records\":[…]}，一次最多 50 条。返回 2xx 才算收到。")}</span>
          </div>
          <div className="field"><label htmlFor="af-token">{t("令牌（可选）")}</label>
            <input id="af-token" className="input mono" type="password" autoComplete="off" value={token} onChange={(e) => setToken(e.target.value)} placeholder={view.hasToken ? t("已设置，留空表示不改") : ""} />
            <span className="hint">{t("填了就放在 Authorization: Bearer 请求头里。保存后不再显示。")}</span>
          </div>
        </>}
        </div>
        {plain && <div className="note warn" style={{ marginTop: 14 }}><TriangleAlert /><span>{t("这种方式不加密：审计内容（命令、主机名、谁做了什么）在路上是明文。只在内网或隧道里用。")}</span></div>}
        {view.kind && (
          <div className="hint" style={{ marginTop: 10 }}>
            {view.pending > 0 ? t("还有 {n} 条没发出去。", { n: view.pending }) : t("没有积压。")}
            {view.lastOk && <> {t("最近一次发送成功：{time}。", { time: stamp(view.lastOk) })}</>}
            {view.lastError && <> {t("最近一次失败：{err}", { err: ts(view.lastError) })}</>}
          </div>
        )}
        <div className="row" style={{ gap: 8, marginTop: 14 }}>
          <button className="btn primary sm" disabled={busy || !fresh || !dirty || !ready} onClick={save}>{t("保存")}</button>
          {dirty && <button className="btn sm" disabled={busy} onClick={() => apply(view)}>{t("取消")}</button>}
        </div>
      </div>
    </div>
  );
}
