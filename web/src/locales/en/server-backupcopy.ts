// 英文词典：把应用备份复制到另一台主机（internal/apps/backupcopy.go、gateway/appbackupcopy.go）。
const dict: Record<string, string> = {
  "目标主机：生成一次性密钥": "Target host: generate a one-time key",
  "源主机：让这把密钥只能读取这份备份": "Source host: let the key read only this backup",
  "目标主机：试连源主机": "Target host: test the connection to the source host",
  "目标主机：直接拉取备份，核对大小和 SHA-256": "Target host: pull the backup directly, verify size and SHA-256",
  "源主机：收回密钥": "Source host: revoke the key",
  "目标主机：收尾": "Target host: clean up",
  "把备份放进应用的备份里，核对大小和 SHA-256": "Put the backup among the app's backups, verify size and SHA-256",
  "把 {a} 上应用 {b} 的备份 {c} 复制到 {d}": "Copy backup {c} of app {b} on {a} to {d}",
  "把应用 {a} 的备份 {b} 从 {c} 取回到 {d}": "Bring backup {b} of app {a} back from {c} to {d}",
  "删除 {a} 上从 {b} 复制来的备份 {c}": "Delete backup {c} on {a}, copied from {b}",
  "目标主机和这份备份所在的主机不能是同一台": "The target host can't be the one this backup is on",
  "源主机上的检查没有跑完": "The check on the source host did not finish",
  "目标主机上的检查没有跑完": "The check on the target host did not finish",
  "主机上没有这份备份，或者它不完整": "The host doesn't have this backup, or it is incomplete",
  "这份备份是另一个应用的：{a}": "This backup belongs to another app: {a}",
  "现在不能复制：检查没有通过，请重新检查": "Can't copy now: the check did not pass, please check again",
  "源主机上的账号名不合法": "Invalid account name on the source host",
  "没有读到源主机的 SSH 主机公钥（ed25519），没法确认连上的是不是它": "The source host's SSH host public key (ed25519) could not be read, so its identity can't be verified",
  "主机的名字不合法": "Invalid host name",
};

export default dict;
