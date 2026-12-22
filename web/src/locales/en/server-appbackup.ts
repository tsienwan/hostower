// 英文词典：应用备份和恢复（internal/apps/backup.go）。
const dict: Record<string, string> = {
  "主机上的检查没有跑完": "The check on the host did not finish",
  "保留的份数要在 1 到 60 之间": "The number of backups to keep must be between 1 and 60",
  "只有容器应用能恢复": "Only container apps can be restored",
  "备份的名字不合法": "Invalid backup name",
  "没有选中要备份的数据": "No data selected to back up",
  "要备份的数据不合法：{a}": "Invalid data item: {a}",
  "这份备份里没有当时的版本信息，只能恢复数据": "This backup doesn't record its version, so only the data can be restored",
  "主机上没有这一项数据：{a}": "The host has no such data: {a}",
  "主机上没有这份备份：{a}": "The host has no such backup: {a}",
  "这份备份旁边的说明文件读不出来，没法自动恢复": "The description file next to this backup can't be read, so it can't be restored automatically",
  "停止应用": "Stop the app",
  "把现在的数据另存一份": "Save the current data",
  "换回当时的版本和设置": "Bring back that version and its settings",
  "换回备份里的数据": "Bring back the data from the backup",
  "启动应用": "Start the app",
  "备份 {a} 上应用 {b} 的数据": "Back up the data of app {b} on {a}",
  "删除 {a} 上应用 {b} 的备份 {c}": "Delete backup {c} of app {b} on {a}",
  "把 {a} 上应用 {b} 的数据恢复到备份 {c}": "Restore the data of app {b} on {a} to backup {c}",
  "命令的超时不能超过 {a}": "The command timeout can't exceed {a}",
  "备份 {a} 的数据": "Back up the data of {a}",
  "更新 {a}": "Update {a}",
  "更新应用实例 {a}，先备份数据": "Update app instance {a}, backing up the data first",
  "更新应用实例 {a}，先备份数据，成功后删除旧镜像": "Update app instance {a}, backing up the data first, then remove old images",
};

export default dict;
