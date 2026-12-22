// 英文词典：面板自动备份自己（internal/gateway/panelbackup.go、internal/panelbackup、internal/backup）。
const dict: Record<string, string> = {
  "时间要写成 HH:MM": "The time must be HH:MM",
  "不认识这个时区": "Unknown time zone",
  "备份做好了，但删除多出来的旧备份失败：{a}": "The backup was made, but deleting surplus old backups failed: {a}",
  "面板备份失败：{a}": "Panel backup failed: {a}",
  "面板在备份途中停掉了，没有做完": "The panel stopped during the backup; it was not finished",
  "读不到备份的口令：{a}": "Could not read the backup passphrase: {a}",
  "磁盘空间不够：备份要留出 {a} MB，只剩 {b} MB": "Not enough disk space: the backup needs {a} MB free, only {b} MB left",
  "备份面板的数据": "Back up the panel's data",
  "写审计失败，没有备份：{a}": "Writing the audit log failed, no backup was made: {a}",
  "读不出已有的备份": "Could not read the existing backups",
  "关闭面板自动备份，删除存着的口令": "Turn off automatic panel backup and delete the stored passphrase",
  "已经关闭，但存着的口令没有删掉": "Turned off, but the stored passphrase was not deleted",
  "没有配置主密钥，存不了口令": "No master key is configured, so the passphrase can't be stored",
  "要先设一个口令": "Set a passphrase first",
  "口令至少要 12 个字符": "The passphrase must be at least 12 characters",
  "口令太长": "The passphrase is too long",
  "面板自动备份：每天 {a}（{b}），留 {c} 份": "Automatic panel backup: daily at {a} ({b}), keep {c}",
  "口令没有保存成功": "The passphrase was not saved",
  "没有打开自动备份，或者正在备份": "Automatic backup is off, or a backup is already running",
  "取数据库快照失败：{a}": "Taking a database snapshot failed: {a}",
  "写完重新读一遍时没有通过核对：{a}": "Reading the backup back for verification failed: {a}",
  "写完重新读一遍时没有通过核对": "Reading the backup back for verification failed",
  "在命令行备份面板的数据": "Back up the panel's data from the command line",
  "在命令行从备份恢复面板的数据": "Restore the panel's data from a backup on the command line",
};

export default dict;
