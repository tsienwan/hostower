// 容器页的数据卷
const dict: Record<string, string> = {
  "{name}（已停止）": "{name} (gestoppt)",
  "匿名卷是容器没指定名字时自动建的，删掉容器后常常留下来。删除前先确认里面没有要留的数据": "Anonyme Volumes entstehen, wenn ein Container keinen Namen angibt, und bleiben nach dessen Löschung oft zurück. Prüfen Sie vor dem Löschen, dass nichts Wichtiges darin liegt",
  "选中没人用的匿名卷（{n}）": "Ungenutzte anonyme Volumes auswählen ({n})",
  "搜索数据卷、项目或容器": "Volume oder Container",
  "搜索数据卷": "Volumes suchen",
  "还没有数据卷": "Noch keine Volumes",
  "没有匹配的数据卷": "Keine passenden Volumes",
  "正在被容器 {names} 使用：先删除这些容器（运行中、已停止的都算），才能删除这个数据卷": "Wird von Container {names} benutzt: Löschen Sie zuerst diese Container (laufend oder gestoppt)",
  "属于应用 {name}：要连数据一起删，在“应用”页卸载并删除数据": "Gehört zur App {name}: Zum Löschen samt Daten deinstallieren Sie sie auf der Seite „Apps“ mit Datenlöschung",
  "重新安装同名应用时会接着用这份数据": "Eine unter gleichem Namen neu installierte App nutzt diese Daten weiter",
  "应用 {name} 卸载后留下的": "Übrig von der deinstallierten App {name}",
  "Compose 项目 {name}": "Compose-Projekt {name}",
  "匿名卷": "Anonymes Volume",
  "删除数据卷": "Volume löschen",
  "数据卷@@列表": "Volumes",
};

export default dict;
