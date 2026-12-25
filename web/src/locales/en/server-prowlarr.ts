// Prowlarr 实例关联和网络检查。
const dict: Record<string, string> = {
  "最多关联 16 个 Aleph 实例": "Link up to 16 Aleph instances.",
  "请选择不同的 Aleph 实例，名称只能用小写字母、数字和连字符": "Choose distinct Aleph instances. Use only lowercase letters, digits and hyphens in names.",
  "Prowlarr 和 Aleph 不能使用相同的实例名": "Prowlarr and Aleph need different instance names.",
  "备份与当前 Prowlarr 实例不匹配": "The backup does not match this Prowlarr instance.",
  "备份的 Aleph 关联与现在不同，请只恢复数据，再到修改设置里重新选择": "Aleph links have changed. Restore data only, then select the instances again in Edit settings.",
  "请选择本机已安装且未迁出的 Aleph 实例": "Select an Aleph instance installed on this host that has not been migrated away.",
  "请先在 Prowlarr 的修改设置中解除与此 Aleph 的关联": "Unlink this Aleph instance in Prowlarr’s settings first.",
  "迁移 Prowlarr 前请先解除 Aleph 关联，到目标主机后重新选择": "Unlink Aleph before moving Prowlarr, then select the instances on the destination host.",
  "可多选。各实例保留自己的网络，共用此 Prowlarr 的站点、密钥和搜索历史。": "Select one or more. Each instance keeps its own network. All share Prowlarr’s indexers, API key and search history.",
  "在每个已关联的 Aleph 中打开“设置 → 资源搜索”，地址填 `http://{a}:9696`，密钥在 Prowlarr 的 Settings → General 里复制。": "In each linked Aleph, open Settings → Download search, enter `http://{a}:9696` and copy the key from Settings → General in Prowlarr.",
  "在“修改设置”里选择同机的 Aleph 实例，提交后再打开指南查看连接地址。": "Select Aleph instances on this host in Edit settings. Reopen this guide after saving to see the address.",
  "Prowlarr 的 HTTPS 反代地址": "Prowlarr HTTPS reverse proxy URL",
  "仅记录目标。请在远端 Aleph 中配置下方的 HTTPS 地址或本机的隧道地址和端口。": "This only records the selection. In each remote Aleph, use the HTTPS URL below or this host’s tunnel address and port.",
  "使用隧道时可留空。使用反代时只监听本机，填已配置的 HTTPS 地址，不含路径。": "Leave blank for a tunnel. With a reverse proxy, bind to localhost and enter its configured HTTPS URL without a path.",
  "在远端 Aleph 的资源搜索里填写 `{a}` 和 Prowlarr 密钥，保存后测试连接。": "In Download search on the remote Aleph, enter `{a}` and the Prowlarr key. Save and test the connection.",
  "远端 Aleph 需要指定主机和实例": "Select the host and instance for remote Aleph.",
  "请填写 Prowlarr 的 HTTPS 地址，不带路径、账号或参数": "Enter an HTTPS URL for Prowlarr without a path, credentials or query parameters.",
  "跨主机请监听共同的隧道地址，或只监听本机并填写 HTTPS 反代地址": "For remote hosts, bind to the shared tunnel or use localhost with an HTTPS reverse proxy.",
  "本机实例请在关联 Aleph 实例中选择": "Select local instances under Aleph instances.",
  "无法确认共同隧道，请检查监听地址或使用 HTTPS 反代": "No shared tunnel verified. Check the bind address or use an HTTPS reverse proxy.",
  "此 Aleph 已关联其他 Prowlarr，请先解除原关联": "Unlink this Aleph from the other Prowlarr first."
};
export default dict;
