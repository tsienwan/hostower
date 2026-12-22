// 容器页的数据卷
const dict: Record<string, string> = {
  "{name}（已停止）": "{name} (arrêté)",
  "匿名卷是容器没指定名字时自动建的，删掉容器后常常留下来。删除前先确认里面没有要留的数据": "Les volumes anonymes sont créés quand un conteneur n'en nomme aucun et restent souvent après sa suppression. Vérifiez qu'ils ne contiennent rien d'utile avant de supprimer",
  "选中没人用的匿名卷（{n}）": "Sélectionner les volumes anonymes inutilisés ({n})",
  "搜索数据卷、项目或容器": "Volume, projet ou conteneur",
  "搜索数据卷": "Rechercher un volume",
  "还没有数据卷": "Aucun volume",
  "没有匹配的数据卷": "Aucun volume correspondant",
  "正在被容器 {names} 使用：先删除这些容器（运行中、已停止的都算），才能删除这个数据卷": "Utilisé par le conteneur {names} : supprimez d'abord ces conteneurs (en marche ou arrêtés)",
  "属于应用 {name}：要连数据一起删，在“应用”页卸载并删除数据": "Appartient à l'application {name} : pour tout supprimer, désinstallez-la sur la page « Applications » avec ses données",
  "重新安装同名应用时会接着用这份数据": "Une application réinstallée sous le même nom reprendra ces données",
  "应用 {name} 卸载后留下的": "Reste de l'application désinstallée {name}",
  "Compose 项目 {name}": "Projet Compose {name}",
  "匿名卷": "Volume anonyme",
  "删除数据卷": "Supprimer le volume",
  "数据卷@@列表": "Volumes",
};

export default dict;
