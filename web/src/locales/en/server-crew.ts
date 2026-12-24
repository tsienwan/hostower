// en 词典：助手团队和主 Agent 的服务端文字（错误、审计说明）。
const dict: Record<string, string> = {
  "读取助手卡片失败": "Failed to read assistant cards",
  "名字不能为空，最长 {a} 个字": "Name is required, at most {a} characters",
  "职责最长 {a} 个字": "Duty can be at most {a} characters",
  "长期指示最长 {a} 个字": "Standing instructions can be at most {a} characters",
  "角色只能是通用、开发、审查、答疑之一": "Role must be one of general, developer, reviewer or Q&A",
  "工作目录必须是绝对路径": "Working directory must be an absolute path",
  "助手卡片最多 {a} 张": "At most {a} assistant cards",
  "保存助手卡片失败": "Failed to save the assistant card",
  "没有这张助手卡片": "No such assistant card",
  "删除助手卡片失败": "Failed to delete the assistant card",
  "保存主 Agent 失败": "Failed to save the main agent",
  "找不到登录账号的家目录": "Couldn’t find the login account’s home directory",
  "助手卡片 {a}（{b} 上的 {c}，{d!}）": "Assistant card {a} ({c} on {b}, {d!})",
  "删除助手卡片 {a}（{b}）": "Deleted assistant card {a} ({b})",
  "主 Agent：{a} → 没有（令牌已吊销）": "Main agent: {a} → none (token revoked)",
  "主 Agent：{a} → {b!}": "Main agent: {a} → {b!}",
  "主 Agent：没有 → {a}": "Main agent: none → {a}",
  "主 Agent：没有 → {a}（{b!}）": "Main agent: none → {a} ({b!})",
  "主 Agent：{a}（{b!}） → {c}（{d!}）": "Main agent: {a} ({b!}) → {c} ({d!})",
  "主 Agent：{a} → {b}（{c!}）": "Main agent: {a} → {b} ({c!})",
  "主 Agent：{a}（{b!}） → {c}": "Main agent: {a} ({b!}) → {c}",
  "{a} · 智能体 {b}": "{a} · bot {b}",
  "正在新建 {a}，等它建好再换主 Agent": "{a} is being created. Wait until it’s ready before switching the main agent",
};

export default dict;
