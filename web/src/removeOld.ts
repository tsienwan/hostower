// 更新时的几个选项记在浏览器里，下次沿用：容器页的更新弹窗、应用市场的更新共用。
const REMOVE_OLD = "hostower.containers.removeOldImage";
const BACKUP_FIRST = "hostower.apps.backupFirst";
const BACKUP_LIMIT = "hostower.apps.backupLimit";
const BACKUP_KEEP = "hostower.apps.backupKeep";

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

/** 更新成功后只留最近几份备份：默认不勾，都留着；份数默认 3。 */
export const rememberedBackupLimit = () => read(BACKUP_LIMIT, false);
export const rememberBackupLimit = (v: boolean) => write(BACKUP_LIMIT, v);
export function rememberedBackupKeep(): number {
  try { const n = Number(localStorage.getItem(BACKUP_KEEP)); return Number.isInteger(n) && n >= 1 && n <= 60 ? n : 3; } catch { return 3; }
}
export function rememberBackupKeep(n: number) {
  try { localStorage.setItem(BACKUP_KEEP, String(n)); } catch { /* 存不下就只管这一次 */ }
}
