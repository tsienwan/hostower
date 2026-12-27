import { useState } from "react";
import { useNavigate } from "react-router-dom";
import { ArrowUpCircle } from "lucide-react";
import { api, type AppInstalled } from "../api";
import { fail } from "../store";
import { Modal } from "../ui";
import { afterSubmit } from "../quick";
import { useT } from "../i18n";
import { Stepper } from "../controls";
import { rememberBackupFirst, rememberBackupKeep, rememberBackupLimit, rememberRemoveOld, rememberedBackupFirst, rememberedBackupKeep, rememberedBackupLimit, rememberedRemoveOld } from "../removeOld";

// 应用列表、容器页和确认框用同一种版本号。只换清单时明确展示修订号，避免出现同版本互相升级。
export function appVersions(r: AppInstalled, t: ReturnType<typeof useT>) {
  const manifest = r.imageVersion && t("清单 {v}", { v: r.version });
  const manifestOnly = !!r.imageVersion && !!r.update && r.imageVersion === r.imageUpdate;
  const target = manifestOnly ? t("清单 {v}", { v: r.update! }) : r.imageUpdate || r.update || r.newer;
  return { current: r.imageVersion || r.version, target, manifest, manifestOnly };
}

/** 更新一个或几个应用实例之前的确认框（应用页和容器页共用）：看清楚更新哪些、换到哪个版本，选要不要先备份数据、要不要删旧镜像。 */
export function AppUpdateDialog({ rows, onClose, onSubmitted }: { rows: (AppInstalled & { host: string; title: string })[]; onClose: () => void; onSubmitted?: () => void }) {
  const t = useT();
  const nav = useNavigate();
  const [backup, setBackup] = useState(rememberedBackupFirst);
  const [limit, setLimit] = useState(rememberedBackupLimit);
  const [keep, setKeep] = useState(rememberedBackupKeep);
  const [removeOld, setRemoveOld] = useState(rememberedRemoveOld);
  const [busy, setBusy] = useState(false);
  const hasCompose = rows.some((r) => r.type === "compose");
  const hasData = rows.some((r) => r.backup);
  // 设过定时备份的按它自己的份数清理；全都设过时就不用问了。
  const canLimit = rows.some((r) => r.backup && !r.backupSchedule);
  const limited = hasData && backup && canLimit && limit;
  const submit = async () => {
    setBusy(true);
    if (hasData) rememberBackupFirst(backup);
    if (hasData && backup && canLimit) { rememberBackupLimit(limit); rememberBackupKeep(keep); }
    if (hasCompose) rememberRemoveOld(removeOld);
    try {
      const r = await api.appAction({ action: "update", targets: rows.map((x) => ({ host: x.host, instance: x.instance })), backup: hasData && backup, backupKeep: limited ? keep : undefined, removeOld: hasCompose && removeOld });
      onClose();
      onSubmitted?.();
      await afterSubmit(nav, Array.isArray(r.requests) ? r.requests : []);
    } catch (e) { fail(e); setBusy(false); }
  };
  return (
    <Modal title={rows.length === 1 ? t("更新 {name}", { name: rows[0].title }) : t("更新 {n} 个实例", { n: rows.length })} onClose={onClose}
      footer={<>
        <button className="btn" onClick={onClose}>{t("取消")}</button>
        <button className="btn primary" onClick={submit} disabled={busy}><ArrowUpCircle />{t("更新@@操作")}</button>
      </>}>
      <div className="mig-list upd-list">
        {rows.map((r) => {
          const { current, target, manifest, manifestOnly } = appVersions(r, t);
          return (
            <div key={r.host + "/" + r.instance}>
              <span className="grow path"><b>{r.title}</b> <span className="muted mono">{r.title === r.instance ? r.host : `${r.instance} · ${r.host}`}</span></span>
              <span className="mono num upd-ver" title={manifest}>
                {current}
                {manifestOnly ? <span className="muted app-manifest">{manifest} → {r.update}</span>
                  : target ? ` → ${target}` : r.rebuilt && <span className="muted"> · {t("镜像有新构建")}</span>}
              </span>
            </div>
          );
        })}
      </div>
      {hasData && (
        <div className="bak-opts">
          <label className="check"><input type="checkbox" checked={backup} onChange={(e) => setBackup(e.target.checked)} /><span>{t("先备份数据")}</span></label>
          <span className="hint">{t("把数据打包存在应用所在的主机上再更新，打包时应用会暂停一会儿；备份没成功就不更新。更新后出了问题，可以在“备份和恢复”里连版本带数据一起换回。")}</span>
        </div>
      )}
      {hasData && canLimit && (
        <div className="bak-opts">
          <div className="bak-keep">
            <label className="check"><input type="checkbox" checked={backup && limit} disabled={!backup} onChange={(e) => setLimit(e.target.checked)} /><span>{t("每个应用最多留几份备份")}</span></label>
            {limited && <Stepper small label={t("每个应用最多留几份备份")} value={keep} onChange={setKeep} min={1} max={60} />}
          </div>
          <span className="hint">{t("更新成功后删掉更早的，删掉就找不回来了；有要删的时，这次更新按高危操作审批。设过定时备份的应用按它自己保留的份数。")}</span>
        </div>
      )}
      {hasCompose && (
        <div className="bak-opts">
          <label className="check"><input type="checkbox" checked={removeOld} onChange={(e) => setRemoveOld(e.target.checked)} /><span>{t("更新成功后删除旧镜像")}</span></label>
          <span className="hint">{t("新容器启动后才删除。旧镜像还被别的容器使用时 Docker 会拒绝删除，不影响这次更新；删除后要回退到旧版本得重新拉取。")}</span>
        </div>
      )}
    </Modal>
  );
}
