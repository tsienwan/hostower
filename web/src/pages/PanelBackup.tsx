import { useCallback, useEffect, useState } from "react";
import { Archive, DatabaseBackup, Pencil, Trash2, TriangleAlert } from "lucide-react";
import { api, type PanelBackupView } from "../api";
import { askConfirm } from "../dialogs";
import { Stepper } from "../controls";
import { TimeField } from "../datefield";
import { useCached } from "../cache";
import { fail, toast, useStore } from "../store";
import { Modal, ago, bytes, stamp } from "../ui";
import { VerifyCancelled, withVerify } from "../verify";
import { systemTimeZone, ts, useT } from "../i18n";

// 设置 → 面板 → 自动备份：面板每天把自己备份一次，写在数据目录里。
// 这里只看得到文件名和大小：备份里有主密钥，没有下载的入口，要到服务器上拿。口令只写不读。

const MIN_PASS = 12;
const MAX_KEEP = 60;

export function PanelBackupSettings({ settled }: { settled: (card: string) => void }) {
  const t = useT();
  const owner = useStore((s) => s.boot?.user?.role === "owner");
  const [v, setV] = useCached<PanelBackupView>("settings.panelBackup");
  const [editing, setEditing] = useState(false);
  const [busy, setBusy] = useState(false);
  const load = useCallback(() => api.panelBackup().then(setV).catch(() => {}).finally(() => settled("backup")), [setV, settled]);
  useEffect(() => { if (owner) load(); }, [owner, load]);
  useEffect(() => {
    if (!v?.running) return;
    const id = setTimeout(load, 2000);
    return () => clearTimeout(id);
  }, [v, load]);
  if (!owner || !v) return null;

  const run = async () => { try { setV(await api.runPanelBackup()); } catch (e) { fail(e); } };
  const remove = async (f: PanelBackupView["files"][number]) => {
    const text = t("删除 {at} 的备份？删掉就找不回来了。", { at: stamp(f.at) }) + (v.files.length === 1 ? " " + t("这是最后一份，删掉以后面板就没有备份了。") : "");
    if (!(await askConfirm(text, { danger: true, confirmLabel: t("删除") }))) return;
    setBusy(true);
    try { setV(await withVerify(() => api.deletePanelBackup(f.name))); toast(t("备份已删除")); }
    catch (e) { if (!(e instanceof VerifyCancelled)) { fail(e); load(); } }
    finally { setBusy(false); }
  };
  return (
    <div className="card">
      <div className="card-head"><h2>{t("自动备份")}</h2><span className="muted hide-sm">{t("数据库、主密钥、审计和终端录像，用口令加密")}</span></div>
      <div className="card-body">
        <div className="setting-row">
          {v.enabled ? (
            <div>
              <div className="setting-name">{t("每天 {time}，留最近 {n} 份", { time: v.at!, n: v.keep! })}</div>
              <div className="setting-desc">{v.running ? t("正在备份…") : v.next ? t("下一次：{at}", { at: stamp(v.next) }) : ""}</div>
            </div>
          ) : (
            <div>
              <div className="setting-name">{t("没有打开")}</div>
              <div className="setting-desc">{t("打开后，面板每天把自己备份一次，写完重新读一遍核对。这台机器坏了或者改错了东西时，用它恢复全部主机、凭据和设置。")}</div>
            </div>
          )}
          <div className="row" style={{ gap: 8 }}>
            {v.enabled && <button className="btn sm" disabled={v.running} onClick={run}><DatabaseBackup />{t("马上备份一次")}</button>}
            <button className={"btn sm" + (v.enabled ? "" : " primary")} disabled={!v.usable} onClick={() => setEditing(true)}>{v.enabled && <Pencil />}{v.enabled ? t("修改") : t("打开自动备份")}</button>
          </div>
        </div>
        {!v.usable && <div className="note warn"><TriangleAlert /><span>{t("没有配置主密钥，存不了口令，所以打不开自动备份。")}</span></div>}
        {v.enabled && v.last?.error && <div className="note crit"><TriangleAlert /><span><b>{t("上一次备份没有成功（{at}）", { at: stamp(v.last.at) })}</b>{" "}{ts(v.last.error)}</span></div>}
        {v.enabled && v.noKey && <div className="note warn"><TriangleAlert /><span>{t("主密钥是用环境变量 HOSTOWER_MASTER_KEY 直接给的，不在备份里。恢复时要自己提供同一把，否则凭据解不开，所以要另外保管好它。")}</span></div>}
        {v.files.length > 0 && (
          <div className="arch-list">
            {v.files.map((f) => (
              <div key={f.name} className="arch-row del">
                <Archive />
                <span className="arch-when num" title={f.name}><span>{stamp(f.at)}</span>{!f.auto && <span className="muted">{t("命令行做的")}</span>}</span>
                <span className="muted num">{bytes(f.bytes)}</span>
                <span className="muted hide-sm">{ago(f.at)}</span>
                <button className="btn ghost icon sm" title={t("删除")} aria-label={t("删除")} disabled={busy} onClick={() => remove(f)}><Trash2 /></button>
              </div>
            ))}
          </div>
        )}
        {(v.enabled || v.files.length > 0) && (
          <div className="hint" style={{ marginTop: 12, overflowWrap: "anywhere" }}>
            {t("文件在服务器的 {dir}。它和面板在同一台机器上，要防机器坏掉，定期拷一份到别处。", { dir: v.dir })}{" "}
            {t("备份里有主密钥，所以网页上不能下载。恢复用命令行：")}<span className="mono">hostower restore</span>
          </div>
        )}
      </div>
      {editing && <PanelBackupDialog v={v} onSaved={setV} onClose={() => setEditing(false)} />}
    </div>
  );
}

function PanelBackupDialog({ v, onSaved, onClose }: { v: PanelBackupView; onSaved: (v: PanelBackupView) => void; onClose: () => void }) {
  const t = useT();
  const [at, setAt] = useState(v.at ?? "04:00");
  const [keep, setKeep] = useState(v.keep ?? 7);
  const [pass, setPass] = useState("");
  const [again, setAgain] = useState("");
  const [busy, setBusy] = useState(false);
  const tz = systemTimeZone();
  const short = pass !== "" && [...pass].length < MIN_PASS;
  const extra = Math.max(0, v.files.filter((f) => f.auto).length - keep);
  const differ = again !== "" && again !== pass;
  const ready = !!at && (pass === "" ? v.enabled : !short && again === pass);
  const put = async (b: Parameters<typeof api.setPanelBackup>[0], done: string) => {
    setBusy(true);
    try { onSaved(await withVerify(() => api.setPanelBackup(b))); toast(done); onClose(); }
    catch (e) { if (!(e instanceof VerifyCancelled)) fail(e); setBusy(false); }
  };
  const off = async () => {
    if (await askConfirm(t("不再自动备份面板？存着的口令会一起删掉，已有的备份文件留着，恢复它们仍然要用当时的口令。"), { danger: true, confirmLabel: t("关闭自动备份") }))
      await put({ enabled: false }, t("已关闭自动备份"));
  };
  return (
    <Modal title={t("自动备份")} onClose={onClose}
      footer={<>
        {v.enabled && <button className="btn danger" style={{ marginRight: "auto" }} disabled={busy} onClick={off}>{t("停用")}</button>}
        <button className="btn" onClick={onClose}>{t("取消")}</button>
        <button className="btn primary" disabled={busy || !ready} onClick={() => put({ enabled: true, at, tz, keep, passphrase: pass || undefined }, t("自动备份已保存"))}>{t("保存")}</button>
      </>}>
      <div className="form-grid">
        <div className="field"><label htmlFor="pb-at">{t("每天几点")}</label><TimeField id="pb-at" value={at} onChange={setAt} /><span className="hint">{tz}</span></div>
        <div className="field"><label htmlFor="pb-keep">{t("留最近几份")}</label>
          <Stepper id="pb-keep" value={keep} onChange={setKeep} min={1} max={MAX_KEEP} />
          <span className={"hint" + (extra > 0 ? " warn-text" : "")}>{extra > 0 ? t("保存后马上删掉更早的 {n} 份自动备份", { n: extra }) : t("1 到 {n} 份，命令行做的不算", { n: MAX_KEEP })}</span></div>
      </div>
      <div className="field"><label htmlFor="pb-pass">{v.enabled ? t("换口令（留空就不换）") : t("口令")}</label>
        <input id="pb-pass" className="input mono" type="password" autoComplete="new-password" value={pass} onChange={(e) => setPass(e.target.value)} />
        <span className={"hint" + (short ? " warn-text" : "")}>{t("至少 {n} 个字符。", { n: MIN_PASS })}{v.enabled && pass ? t("以前的备份仍然要用当时的口令。") : ""}</span>
      </div>
      {(pass || !v.enabled) && (
        <div className="field"><label htmlFor="pb-again">{t("再输入一遍")}</label>
          <input id="pb-again" className="input mono" type="password" autoComplete="new-password" value={again} onChange={(e) => setAgain(e.target.value)} />
          {differ && <span className="hint warn-text">{t("两次输入的不一样")}</span>}
        </div>
      )}
      <div className="note warn"><TriangleAlert /><span><b>{t("把口令记在面板以外的地方。")}</b>{" "}{t("恢复时要输入它，面板不会再显示。口令丢了，备份就恢复不了。")}</span></div>
    </Modal>
  );
}
