// 独立搜索适配器。
const dict: Record<string, string> = {
  "先应用授权，再到已安装的适配器中选择“接入 Hermes”。每位助手只能搜索。": "Zuerst Berechtigungen anwenden und dann beim installierten Adapter „Hermes verbinden“ wählen. Die Assistenten können nur suchen.",
  "助手授权": "Assistentenberechtigungen",
  "已更换 Prowlarr，请重新选择 API 密钥。": "Prowlarr wurde geändert. Bitte den API-Schlüssel erneut auswählen.",
  "我已在 Aleph 或搜索适配器撤销授权。这里仅移除助手的托管配置，应用密钥请另行删除。": "Ich habe den Zugriff in Aleph oder im Suchadapter widerrufen. Hier wird nur die verwaltete Konfiguration des Assistenten entfernt. Den App-Schlüssel separat löschen.",
  "授权列表格式有误，请检查适配器配置。": "Ungültige Berechtigungsliste. Bitte die Adaptereinstellungen prüfen.",
  "授权短名": "Kurzname",
  "接入 Hermes": "Hermes verbinden",
  "搜索适配器": "Suchadapter",
  "更换来源或已有地址前，请先移除授权并应用设置。": "Vor dem Ändern der Quelle oder einer bestehenden Adresse alle Berechtigungen entfernen und die Einstellungen anwenden.",
  "未找到匹配的授权。请在适配器的“修改设置”中为这位助手添加授权并应用。": "Keine passende Berechtigung. In den Adaptereinstellungen eine Berechtigung für diesen Assistenten hinzufügen und anwenden.",
  "添加授权": "Berechtigung hinzufügen",
  "生成授权": "Berechtigung erstellen",
  "生成的密钥会立即存入凭据库。取消安装或修改不会删除密钥。": "Erstellte Schlüssel werden sofort im Tresor gespeichert. Sie bleiben beim Abbrechen der Installation oder Bearbeitung erhalten.",
  "短名不能重复。使用 1–31 位小写字母、数字或连字符，不能以连字符开头。": "Eindeutiger Name mit 1–31 Kleinbuchstaben, Ziffern oder Bindestrichen. Mit einem Buchstaben oder einer Ziffer beginnen.",
  "移除后需应用设置才能撤销。请另行断开助手并删除应用密钥。": "Die Einstellungen anwenden, um entfernte Berechtigungen zu widerrufen. Den Assistenten separat trennen und den App-Schlüssel löschen.",
  "请选择同机已安装的 Prowlarr。": "Eine auf diesem Host installierte Prowlarr-Instanz wählen.",
  "跨主机接入需要适配器的 HTTPS 对外地址。": "Andere Hosts benötigen die öffentliche HTTPS-Adresse des Adapters.",
  "此操作针对助手当前的资源连接，可能涉及其他 Aleph 或适配器。": "Diese Aktion betrifft die aktuelle Ressourcenverbindung des Assistenten. Sie kann eine andere Aleph-Instanz oder einen anderen Adapter verwenden.",
  "请填写小写 HTTPS 地址，使用域名或 IPv4，可带端口，最长 128 个字符，不含路径。": "Eine HTTPS-Adresse in Kleinbuchstaben mit Domain oder IPv4-Adresse und optionalem Port eingeben. Maximal 128 Zeichen, ohne Pfad.",
};

export default dict;
