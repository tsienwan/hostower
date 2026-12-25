// Prowlarr 实例关联和网络检查。
const dict: Record<string, string> = {
  "最多关联 16 个 Aleph 实例": "Es lassen sich bis zu 16 Aleph-Instanzen verbinden.",
  "请选择不同的 Aleph 实例，名称只能用小写字母、数字和连字符": "Verschiedene Aleph-Instanzen auswählen. Namen dürfen nur Kleinbuchstaben, Ziffern und Bindestriche enthalten.",
  "Prowlarr 和 Aleph 不能使用相同的实例名": "Die Instanznamen von Prowlarr und Aleph müssen unterschiedlich sein.",
  "备份与当前 Prowlarr 实例不匹配": "Die Sicherung passt nicht zu dieser Prowlarr-Instanz.",
  "备份的 Aleph 关联与现在不同，请只恢复数据，再到修改设置里重新选择": "Die Aleph-Verbindungen haben sich geändert. Nur Daten wiederherstellen und die Instanzen unter „Einstellungen ändern“ neu auswählen.",
  "请选择本机已安装且未迁出的 Aleph 实例": "Eine auf diesem Host installierte und noch nicht verschobene Aleph-Instanz auswählen.",
  "请先在 Prowlarr 的修改设置中解除与此 Aleph 的关联": "Zuerst diese Aleph-Instanz in den Prowlarr-Einstellungen trennen.",
  "迁移 Prowlarr 前请先解除 Aleph 关联，到目标主机后重新选择": "Vor dem Umzug von Prowlarr Aleph trennen und auf dem Zielhost neu auswählen.",
  "可多选。各实例保留自己的网络，共用此 Prowlarr 的站点、密钥和搜索历史。": "Mehrfachauswahl möglich. Jede Instanz behält ihr Netzwerk. Indexer, API-Schlüssel und Suchverlauf von Prowlarr werden geteilt.",
  "在每个已关联的 Aleph 中打开“设置 → 资源搜索”，地址填 `http://{a}:9696`，密钥在 Prowlarr 的 Settings → General 里复制。": "In jeder verbundenen Aleph-Instanz unter Einstellungen → Ressourcensuche `http://{a}:9696` eintragen und den Schlüssel aus Settings → General in Prowlarr kopieren.",
  "在“修改设置”里选择同机的 Aleph 实例，提交后再打开指南查看连接地址。": "In den Einstellungen Aleph-Instanzen auf diesem Host auswählen. Nach dem Speichern die Anleitung für die Adresse erneut öffnen.",
  "Prowlarr 的 HTTPS 反代地址": "HTTPS-Adresse des Reverse-Proxys für Prowlarr",
  "仅记录目标。请在远端 Aleph 中配置下方的 HTTPS 地址或本机的隧道地址和端口。": "Hier wird nur die Auswahl gespeichert. In den entfernten Aleph-Instanzen die folgende HTTPS-Adresse oder Tunneladresse und Port dieses Hosts eintragen.",
  "使用隧道时可留空。使用反代时只监听本机，填已配置的 HTTPS 地址，不含路径。": "Bei einem Tunnel leer lassen. Mit Reverse-Proxy nur an localhost binden und die konfigurierte HTTPS-Adresse ohne Pfad eintragen.",
  "在远端 Aleph 的资源搜索里填写 `{a}` 和 Prowlarr 密钥，保存后测试连接。": "In der Ressourcensuche der entfernten Aleph-Instanz `{a}` und den Prowlarr-Schlüssel eintragen. Speichern und Verbindung testen.",
  "远端 Aleph 需要指定主机和实例": "Host und Instanz für das entfernte Aleph auswählen.",
  "请填写 Prowlarr 的 HTTPS 地址，不带路径、账号或参数": "HTTPS-Adresse von Prowlarr ohne Pfad, Anmeldedaten oder Parameter eingeben.",
  "跨主机请监听共同的隧道地址，或只监听本机并填写 HTTPS 反代地址": "Für andere Hosts an den gemeinsamen Tunnel binden oder localhost mit HTTPS-Reverse-Proxy verwenden.",
  "本机实例请在关联 Aleph 实例中选择": "Lokale Instanzen unter „Aleph-Instanzen“ auswählen.",
  "无法确认共同隧道，请检查监听地址或使用 HTTPS 反代": "Kein gemeinsamer Tunnel bestätigt. Bindungsadresse prüfen oder HTTPS-Reverse-Proxy verwenden.",
  "此 Aleph 已关联其他 Prowlarr，请先解除原关联": "Aleph zuerst von der anderen Prowlarr-Instanz trennen."
};
export default dict;
