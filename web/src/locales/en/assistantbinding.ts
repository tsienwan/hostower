// Aleph 与 Hermes 的双向绑定。
const dict: Record<string, string> = {
  "双向绑定期间不能更换此密钥。": "This secret cannot be changed while the two-way link is active.",
  "手填时，HTTPS 地址和接口密钥必须与 Aleph 里已保存的 Hermes 连接一致。": "For manual linking, use the exact HTTPS URL and API key already saved for this Hermes connection in Aleph.",
  "地址由双向绑定管理。要改用手填地址，请先解除绑定。": "The two-way link manages this address. Unlink the instances before setting it manually.",
  "请先在 Aleph 撤销相关助手授权。解除绑定后会恢复原有地址设置。": "Revoke the associated assistant grants in Aleph first. Unlinking restores the previous address settings.",
  "绑定 Aleph": "Link Aleph",
  "绑定 Hermes": "Link Hermes",
  "双向绑定": "Two-way link",
  "已绑定": "Linked",
  "选择 Aleph 实例": "Choose an Aleph instance",
  "选择实例": "Pick instance",
  "同机容器可留空。安装后在“已安装”里点“绑定 Aleph”，通过 Docker 专网连接。": "For containers on the same host, leave this blank. After installation, choose “Link Aleph” under Installed to use a private Docker network.",
  "同机 Docker 专网": "Private Docker network on this host",
  "跨主机隧道": "Tunnel between hosts",
  "需填写 Hermes 的 HTTPS 地址": "Hermes HTTPS URL required",
  "选择对方实例，预览双向绑定。资源权限仍需在 Aleph 中按助手授权。": "Choose an instance to preview the two-way link. Grant resource access separately for each assistant in Aleph.",
  "Hermes 接口地址": "Hermes API URL",
  "Hermes 接口密钥": "Hermes API key",
  "填写 HTTPS 根地址，不含路径、参数或末尾的斜杠。": "Enter the HTTPS base URL without a path, query or trailing slash.",
  "请先在“凭据”中保存此 Hermes 的接口密钥。": "Save this Hermes instance’s API key under Credentials first.",
  "我确认此地址属于选中的 Hermes 实例。": "I confirm this URL belongs to the selected Hermes instance.",
  "将重建 Aleph 和 Hermes 两个容器，请等助手完成回复。": "This recreates both the Aleph and Hermes containers. Wait for any replies in progress to finish.",
  "未取得绑定预览，请返回重试。": "Could not load the preview. Go back and try again.",
  "未收到审批请求，请检查活动记录。": "No approval request was returned. Check Activity.",
};

export default dict;
