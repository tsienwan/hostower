// Prowlarr 实例关联和网络检查。
const dict: Record<string, string> = {
  "最多关联 16 个 Aleph 实例": "最多關聯 16 個 Aleph 執行個體",
  "请选择不同的 Aleph 实例，名称只能用小写字母、数字和连字符": "請選擇不同的 Aleph 執行個體，名稱只能使用小寫字母、數字和連字號",
  "Prowlarr 和 Aleph 不能使用相同的实例名": "Prowlarr 和 Aleph 不能使用相同的執行個體名稱",
  "备份与当前 Prowlarr 实例不匹配": "備份與目前的 Prowlarr 執行個體不符",
  "备份的 Aleph 关联与现在不同，请只恢复数据，再到修改设置里重新选择": "備份的 Aleph 關聯與現在不同，請只還原資料，再到修改設定中重新選擇",
  "请选择本机已安装且未迁出的 Aleph 实例": "請選擇本機已安裝且未遷出的 Aleph 執行個體",
  "请先在 Prowlarr 的修改设置中解除与此 Aleph 的关联": "請先在 Prowlarr 的修改設定中解除與此 Aleph 的關聯",
  "迁移 Prowlarr 前请先解除 Aleph 关联，到目标主机后重新选择": "遷移 Prowlarr 前請先解除 Aleph 關聯，到目標主機後重新選擇",
  "可多选。各实例保留自己的网络，共用此 Prowlarr 的站点、密钥和搜索历史。": "可複選。各執行個體保留自己的網路，共用此 Prowlarr 的站點、金鑰和搜尋記錄。",
  "在每个已关联的 Aleph 中打开“设置 → 资源搜索”，地址填 `http://{a}:9696`，密钥在 Prowlarr 的 Settings → General 里复制。": "在每個已關聯的 Aleph 中開啟「設定 → 資源搜尋」，位址填 `http://{a}:9696`，金鑰在 Prowlarr 的 Settings → General 裡複製。",
  "在“修改设置”里选择同机的 Aleph 实例，提交后再打开指南查看连接地址。": "在「修改設定」裡選擇同機的 Aleph 執行個體，提交後再開啟指南查看連線位址。",
  "Prowlarr 的 HTTPS 反代地址": "Prowlarr 的 HTTPS 反向代理位址",
  "仅记录目标。请在远端 Aleph 中配置下方的 HTTPS 地址或本机的隧道地址和端口。": "僅記錄目標。請在遠端 Aleph 中設定下方的 HTTPS 位址或本機的隧道位址和連接埠。",
  "使用隧道时可留空。使用反代时只监听本机，填已配置的 HTTPS 地址，不含路径。": "使用隧道時可留空。使用反向代理時只監聽本機，填已設定的 HTTPS 位址，不含路徑。",
  "在远端 Aleph 的资源搜索里填写 `{a}` 和 Prowlarr 密钥，保存后测试连接。": "在遠端 Aleph 的資源搜尋裡填寫 `{a}` 和 Prowlarr 金鑰，儲存後測試連線。",
  "远端 Aleph 需要指定主机和实例": "遠端 Aleph 需要指定主機和執行個體",
  "请填写 Prowlarr 的 HTTPS 地址，不带路径、账号或参数": "請填寫 Prowlarr 的 HTTPS 位址，不帶路徑、帳號或參數",
  "跨主机请监听共同的隧道地址，或只监听本机并填写 HTTPS 反代地址": "跨主機請監聽共同的隧道位址，或只監聽本機並填寫 HTTPS 反向代理位址",
  "本机实例请在关联 Aleph 实例中选择": "本機執行個體請在關聯 Aleph 執行個體中選擇",
  "无法确认共同隧道，请检查监听地址或使用 HTTPS 反代": "無法確認共同隧道，請檢查監聽位址或使用 HTTPS 反向代理",
  "此 Aleph 已关联其他 Prowlarr，请先解除原关联": "此 Aleph 已關聯其他 Prowlarr，請先解除原關聯"
};
export default dict;
