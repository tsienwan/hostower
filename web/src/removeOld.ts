// “更新成功后删除旧镜像”记在浏览器里，容器页的更新弹窗、应用市场的更新共用这一个选项，默认不勾。
const KEY = "hostower.containers.removeOldImage";

export function rememberedRemoveOld(): boolean {
  try { return localStorage.getItem(KEY) === "1"; } catch { return false; }
}

export function rememberRemoveOld(v: boolean) {
  try { localStorage.setItem(KEY, v ? "1" : "0"); } catch { /* 存不下就只管这一次 */ }
}
