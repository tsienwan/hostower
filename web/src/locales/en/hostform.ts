// HostForm.tsx：新增、编辑主机。
const dict: Record<string, string> = {
  "主机登录方式":
    "Host sign-in",
  "凭据类型":
    "Credential type",
  "提交接入请求":
    "Submit onboarding request",
  "用 root 接入新服务器":
    "Onboard a new server with root",
  "私钥":
    "Private key",
  "私钥口令（没有就留空）":
    "Key passphrase (leave empty if none)",
  "选一条已有的凭据":
    "Pick an existing credential",
  "面板用这里填的 root 密码或私钥登录一次：建专用账号 hostower（免密 sudo）、写入面板为它新生成的密钥，之后就用这个账号连接。填的内容只用这一次，不保存；提交后要你在网页上当场验证并批准，10 分钟内没批准就作废。":
    "The panel signs in once with the root password or key entered here: it creates a dedicated account hostower (passwordless sudo), installs a key the panel generates for it, and connects with that account from then on. What you enter is used only this once and never stored; after submitting you must verify and approve it on the web page, and it expires if not approved within 10 minutes.",
  "本机直连": "Local (no SSH)",
  "经 SSH 连回这台机器：地址只能是 127.0.0.1 或 localhost（可以带端口）。选一条能免密 sudo 的账号的凭据，就能管防火墙和站点；随时可以改回本机直连。":
    "Connects back to this machine over SSH: the address must be 127.0.0.1 or localhost (a port is allowed). Pick a credential for an account with passwordless sudo to manage the firewall and sites; you can switch back to Local at any time.",
  "主机已更新": "Host updated",
  "主机已添加": "Host added",
  "编辑主机 {name}": "Edit host {name}",
  "添加主机": "Add host",
  "取消": "Cancel",
  "保存": "Save",
  "添加": "Add",
  "名称": "Name",
  "地址": "Address",
  "192.0.2.10 或 192.0.2.10:2222": "192.0.2.10 or 192.0.2.10:2222",
  "连接方式": "Connection",
  "模拟主机": "Simulated host",
  "塔台 → 主机": "tower → host",
  "仅开发模式": "dev mode only",
  "敏感度": "Sensitivity",
  "低": "Low",
  "普通": "Normal",
  "高": "High",
  "写操作自动升一级": "writes go up one risk level",
  "SSH 凭据": "SSH credential",
  "还没有凭据。先到“设置 → SSH 凭据”添加一条，再回来选。": "No credentials yet. Add one under Settings → SSH credentials, then come back and pick it.",
  "没有配置主密钥，凭据功能不可用（见“设置”页的说明）。": "No master key is configured, so credentials are unavailable (see the notes on the Settings page).",
  "标签": "Tags",
  "输入后按回车新建，例如 web": "Type and press Enter to add, e.g. web",
  "分组按标签自动匹配：带": "Groups match by tag automatically: hosts tagged",
  "标签的主机会进入选择器是": "join the groups whose selector is",
  "的分组。": ".",
};

export default dict;
