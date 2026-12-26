// Aleph 与 Hermes 的双向绑定。
const dict: Record<string, string> = {
  "双向绑定期间不能更换此密钥。": "Bei aktiver beidseitiger Verbindung kann dieser Schlüssel nicht geändert werden.",
  "手填时，HTTPS 地址和接口密钥必须与 Aleph 里已保存的 Hermes 连接一致。": "Für die manuelle Verbindung müssen HTTPS-Adresse und API-Schlüssel mit der bereits in Aleph gespeicherten Hermes-Verbindung übereinstimmen.",
  "地址由双向绑定管理。要改用手填地址，请先解除绑定。": "Die beidseitige Verbindung verwaltet diese Adresse. Vor der manuellen Eingabe die Verbindung lösen.",
  "请先在 Aleph 撤销相关助手授权。解除绑定后会恢复原有地址设置。": "Zuerst die zugehörigen Assistentenberechtigungen in Aleph widerrufen. Beim Trennen werden die vorherigen Adresseinstellungen wiederhergestellt.",
  "绑定 Aleph": "Aleph verbinden",
  "绑定 Hermes": "Hermes verbinden",
  "双向绑定": "Beidseitige Verbindung",
  "已绑定": "Verbunden",
  "选择 Aleph 实例": "Aleph-Instanz auswählen",
  "选择实例": "Auswählen",
  "同机容器可留空。安装后在“已安装”里点“绑定 Aleph”，通过 Docker 专网连接。": "Auf demselben Host kann das Feld leer bleiben. Nach der Installation unter „Installiert“ auf „Aleph verbinden“ klicken, um ein privates Docker-Netz zu nutzen.",
  "同机 Docker 专网": "Privates Docker-Netz auf diesem Host",
  "跨主机隧道": "Tunnel zwischen Hosts",
  "需填写 Hermes 的 HTTPS 地址": "Hermes-HTTPS-Adresse erforderlich",
  "选择对方实例，预览双向绑定。资源权限仍需在 Aleph 中按助手授权。": "Instanz auswählen, um die beidseitige Verbindung zu prüfen. In Aleph den Ressourcenzugriff für jeden Assistenten einzeln freigeben.",
  "Hermes 接口地址": "Hermes-API-Adresse",
  "Hermes 接口密钥": "Hermes-API-Schlüssel",
  "填写 HTTPS 根地址，不含路径、参数或末尾的斜杠。": "HTTPS-Basisadresse ohne Pfad, Parameter oder abschließenden Schrägstrich eingeben.",
  "请先在“凭据”中保存此 Hermes 的接口密钥。": "Zuerst den API-Schlüssel dieser Hermes-Instanz unter „Zugangsdaten“ speichern.",
  "我确认此地址属于选中的 Hermes 实例。": "Ich bestätige, dass diese Adresse zur gewählten Hermes-Instanz gehört.",
  "将重建 Aleph 和 Hermes 两个容器，请等助手完成回复。": "Die Container für Aleph und Hermes werden neu erstellt. Warten Sie, bis laufende Antworten abgeschlossen sind.",
  "未取得绑定预览，请返回重试。": "Vorschau nicht verfügbar. Bitte zurückgehen und erneut versuchen.",
  "未收到审批请求，请检查活动记录。": "Keine Genehmigungsanfrage erhalten. Bitte den Aktivitätsverlauf prüfen.",
};

export default dict;
