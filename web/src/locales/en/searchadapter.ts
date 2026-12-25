// 独立搜索适配器。
const dict: Record<string, string> = {
  "先应用授权，再到已安装的适配器中选择“接入 Hermes”。每位助手只能搜索。": "Apply the grants first. Then choose “Connect Hermes” on the installed adapter. Assistants can only search.",
  "助手授权": "Assistant grants",
  "已更换 Prowlarr，请重新选择 API 密钥。": "Prowlarr changed. Select its API key again.",
  "我已在 Aleph 或搜索适配器撤销授权。这里仅移除助手的托管配置，应用密钥请另行删除。": "I revoked access in Aleph or the search adapter. This removes only the assistant’s managed configuration. Delete the app key separately.",
  "授权列表格式有误，请检查适配器配置。": "Invalid grant list. Check the adapter settings.",
  "授权短名": "Grant name",
  "接入 Hermes": "Connect Hermes",
  "搜索适配器": "Search adapter",
  "更换来源或已有地址前，请先移除授权并应用设置。": "Before changing the source or an existing address, remove all grants and apply the settings.",
  "未找到匹配的授权。请在适配器的“修改设置”中为这位助手添加授权并应用。": "No matching grant. Open “Edit settings” on the adapter, add a grant for this assistant and apply it.",
  "添加授权": "Add grant",
  "生成授权": "Generate grant",
  "生成的密钥会立即存入凭据库。取消安装或修改不会删除密钥。": "Generated keys go straight to the vault. Canceling setup or edits leaves them there.",
  "短名不能重复。使用 1–31 位小写字母、数字或连字符，不能以连字符开头。": "Use a unique name of 1–31 lowercase letters, digits or hyphens. Start with a letter or digit.",
  "移除后需应用设置才能撤销。请另行断开助手并删除应用密钥。": "Apply the settings to revoke removed grants. Disconnect the assistant and delete the app key separately.",
  "请选择同机已安装的 Prowlarr。": "Select Prowlarr installed on this host.",
  "跨主机接入需要适配器的 HTTPS 对外地址。": "Other hosts need the adapter’s public HTTPS address.",
  "此操作针对助手当前的资源连接，可能涉及其他 Aleph 或适配器。": "This action applies to the assistant’s current resource connection, which may use another Aleph instance or adapter.",
  "请填写小写 HTTPS 地址，使用域名或 IPv4，可带端口，最长 128 个字符，不含路径。": "Use a lowercase HTTPS URL with a domain or IPv4 address and an optional port. No path, up to 128 characters.",
};

export default dict;
