// Deutsches Wörterbuch: HostForm.tsx – Hosts hinzufügen und bearbeiten.
const dict: Record<string, string> = {
  "主机登录方式":
    "Anmeldung am Host",
  "凭据类型":
    "Art der Zugangsdaten",
  "提交接入请求":
    "Einbindungsanfrage stellen",
  "用 root 接入新服务器":
    "Neuen Server mit root einbinden",
  "私钥":
    "Privater Schlüssel",
  "私钥口令（没有就留空）":
    "Passphrase des Schlüssels (leer lassen, falls keine)",
  "选一条已有的凭据":
    "Vorhandene Zugangsdaten wählen",
  "面板用这里填的 root 密码或私钥登录一次：建专用账号 hostower（免密 sudo）、写入面板为它新生成的密钥，之后就用这个账号连接。填的内容只用这一次，不保存；提交后要你在网页上当场验证并批准，10 分钟内没批准就作废。":
    "Das Panel meldet sich einmal mit dem hier eingegebenen root-Passwort oder Schlüssel an: Es legt das eigene Konto hostower (sudo ohne Passwort) an, hinterlegt einen vom Panel neu erzeugten Schlüssel und verbindet sich danach mit diesem Konto. Die Eingabe wird nur dieses eine Mal verwendet und nie gespeichert; nach dem Absenden müssen Sie sich auf der Webseite bestätigen und freigeben, ohne Freigabe innerhalb von 10 Minuten verfällt die Anfrage.",
  "本机直连": "Lokal (ohne SSH)",
  "经 SSH 连回这台机器：地址只能是 127.0.0.1 或 localhost（可以带端口）。选一条能免密 sudo 的账号的凭据，就能管防火墙和站点；随时可以改回本机直连。":
    "Verbindet sich per SSH zurück zu diesem Rechner: Die Adresse muss 127.0.0.1 oder localhost sein (Port erlaubt). Mit den Zugangsdaten eines Kontos mit passwortlosem sudo lassen sich Firewall und Sites verwalten; die Umstellung zurück auf Lokal ist jederzeit möglich.",
  "主机已更新": "Host aktualisiert",
  "主机已添加": "Host hinzugefügt",
  "编辑主机 {name}": "Host {name} bearbeiten",
  "添加主机": "Host hinzufügen",
  "取消": "Abbrechen",
  "保存": "Speichern",
  "添加": "Hinzufügen",
  "名称": "Name",
  "地址": "Adresse",
  "192.0.2.10 或 192.0.2.10:2222": "192.0.2.10 oder 192.0.2.10:2222",
  "连接方式": "Verbindung",
  "模拟主机": "Simulierter Host",
  "塔台 → 主机": "Tower → Host",
  "仅开发模式": "nur im Entwicklungsmodus",
  "敏感度": "Sensibilität",
  "低": "Niedrig",
  "普通": "Normal",
  "高": "Hoch",
  "写操作自动升一级": "Schreibvorgänge steigen eine Risikostufe auf",
  "SSH 凭据": "SSH-Zugangsdaten",
  "还没有凭据。先到“设置 → SSH 凭据”添加一条，再回来选。": "Noch keine Zugangsdaten. Legen Sie unter Einstellungen → SSH-Zugangsdaten welche an und wählen Sie sie dann hier aus.",
  "没有配置主密钥，凭据功能不可用（见“设置”页的说明）。": "Es ist kein Hauptschlüssel konfiguriert, daher sind Zugangsdaten nicht verfügbar (siehe Hinweise auf der Seite Einstellungen).",
  "标签": "Tags",
  "输入后按回车新建，例如 web": "Eingeben und Enter drücken, z. B. web",
  "分组按标签自动匹配：带": "Gruppen werden automatisch über Tags zugeordnet: Hosts mit dem Tag",
  "标签的主机会进入选择器是": "kommen in die Gruppen mit dem Selektor",
  "的分组。": ".",
};

export default dict;
