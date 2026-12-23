// en 词典：智能体的服务端文字（错误、请求说明、审计）。
const dict: Record<string, string> = {
  "这个智能体已经删掉了": "This bot has been deleted",
  "{a} 还没建好": "{a} isn’t ready yet",
  "智能体不能当主 Agent": "A bot can’t be the main agent",
  "和智能体 {a} 对话：{b}": "Chat with bot {a}: {b}",
  "智能体的编号不对": "Invalid bot ID",
  "介绍最长 {a} 个字": "The description can be at most {a} characters",
  "设定最长 {a} 个字": "The instructions can be at most {a} characters",
  "头像不对": "Invalid avatar",
  "新建智能体 {a}": "Create bot {a}",
  "修改智能体 {a}": "Change bot {a}",
  "删除智能体 {a}": "Delete bot {a}",
  "新建智能体 {a}（{b} 上的 {c}）": "Create bot {a} ({c} on {b})",
  "修改智能体 {a}（{b} 上的 {c}）": "Change bot {a} ({c} on {b})",
  "删除智能体 {a}（{b} 上的 {c}）": "Delete bot {a} ({c} on {b})",
  "换智能体 {a} 的头像": "Changed the avatar of bot {a}",
  "从列表里移走智能体 {a}（{b}，没有动 Hermes）": "Removed bot {a} from the list ({b}, Hermes untouched)",
  "保存智能体失败": "Failed to save the bot",
  "移走智能体失败": "Failed to remove the bot",
  "没有这个智能体": "No such bot",
  "上一次的改动还没做完，等它结束再改": "The previous change is still running. Wait for it to finish",
  "没有做完就中断了": "Interrupted before it finished",
  "Hermes 里没有这个智能体，可能在别处删掉了": "Hermes doesn’t have this bot. It may have been deleted elsewhere",
};

export default dict;
