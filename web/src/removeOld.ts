// 更新时的两个选项记在浏览器里，下次沿用：容器页的更新弹窗、应用市场的更新共用。
const REMOVE_OLD = "hostower.containers.removeOldImage";
const BACKUP_FIRST = "hostower.apps.backupFirst";

function read(key: string, def: boolean): boolean {
  try { const v = localStorage.getItem(key); return v === null ? def : v === "1"; } catch { return def; }
}
function write(key: string, v: boolean) {
  try { localStorage.setItem(key, v ? "1" : "0"); } catch { /* 存不下就只管这一次 */ }
}

/** 更新成功后删除旧镜像：默认不勾。 */
export const rememberedRemoveOld = () => read(REMOVE_OLD, false);
export const rememberRemoveOld = (v: boolean) => write(REMOVE_OLD, v);

/** 更新应用前先备份数据：默认勾上。 */
export const rememberedBackupFirst = () => read(BACKUP_FIRST, true);
export const rememberBackupFirst = (v: boolean) => write(BACKUP_FIRST, v);
