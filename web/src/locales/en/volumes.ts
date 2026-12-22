// 容器页的数据卷
const dict: Record<string, string> = {
  "{name}（已停止）": "{name} (stopped)",
  "匿名卷是容器没指定名字时自动建的，删掉容器后常常留下来。删除前先确认里面没有要留的数据": "Anonymous volumes are created automatically when a container names none, and often stay behind after it is removed. Make sure they hold nothing you need before deleting",
  "选中没人用的匿名卷（{n}）": "Select unused anonymous volumes ({n})",
  "搜索数据卷、项目或容器": "Search volume, project or container",
  "搜索数据卷": "Search volumes",
  "还没有数据卷": "No volumes yet",
  "没有匹配的数据卷": "No matching volumes",
  "正在被容器 {names} 使用：先删除这些容器（运行中、已停止的都算），才能删除这个数据卷": "In use by container {names}: remove those containers first (running or stopped), then this volume",
  "属于应用 {name}：要连数据一起删，在“应用”页卸载并删除数据": "Belongs to the app {name}: to remove it with its data, uninstall it on the Apps page and delete the data",
  "重新安装同名应用时会接着用这份数据": "Installing an app with the same name again picks this data up",
  "应用 {name} 卸载后留下的": "Left over from the uninstalled app {name}",
  "Compose 项目 {name}": "Compose project {name}",
  "匿名卷": "Anonymous volume",
  "删除数据卷": "Delete volume",
  "数据卷@@列表": "Volumes",
};

export default dict;
