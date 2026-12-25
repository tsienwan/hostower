// Prowlarr 实例关联和网络检查。
const dict: Record<string, string> = {
  "关联 Aleph 实例": "Aleph instances",
  "只有所有者可以执行这个操作": "Only the owner can do this.",
  "实例不可用，取消选择后可移除": "Unavailable · deselect to remove",
  "已加入网络": "Network connected",
  "已选实例": "Selected",
  "未运行": "Not running",
  "每位助手单独授权。网络连接不代表已获权限，请在接入后检查连接。": "Authorize each assistant separately. A network link alone grants no access. Check the connection after setup.",
  "请先选择主机，多台主机请分别设置": "Select a host. For multiple hosts, configure each separately.",
  "请检查实例状态和网络关联": "Check the instance and network",
  "资源关联": "Resource connections",
  "其他主机上的 Aleph": "Aleph on other hosts",
  "在各 Aleph 中填写对应地址和 Prowlarr 密钥，测试连接后再为助手授权。": "Enter the corresponding address and Prowlarr key in each Aleph. Test the connection before authorizing an assistant.",
  "搜索主机、别名或容器": "Search hosts, aliases or containers",
  "无法读取的主机": "Unavailable hosts",
  "移除远端记录不会撤销密钥。请在对端断开，必要时更换 Prowlarr 密钥。": "Removing a remote entry leaves the key valid. Disconnect at the other end and rotate the Prowlarr key if needed.",
  "请先为 Aleph 配置 HTTPS 对外地址": "Set an HTTPS public URL for Aleph first",
  "请先在修改设置中选择 Aleph 实例": "Select Aleph instances in Edit settings first.",
  "远端地址": "Remote address",
  "选择远端容器": "Choose remote containers",
  "已关联其他 Prowlarr": "Linked to another Prowlarr"
};
export default dict;
