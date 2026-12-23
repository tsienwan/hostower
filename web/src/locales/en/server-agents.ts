// 服务端文案的英文词典：Agent 任务的校验错误、请求说明和判级理由。键是服务端发出的中文原文；带 {a} 的是模板。
const dict: Record<string, string> = {
  "不认识的 AI 编程助手": "Unknown AI coding assistant",
  "任务不能为空，最长 {a} 个字": "The task can't be empty and is limited to {a} characters",
  "Agent 任务（{a}）：{b}": "Agent task ({a}): {b}",
  "Agent 任务（{a}）：{b}（{c} 台主机）": "Agent task ({a}): {b} ({c} hosts)",
  "汇总 {a} 的结果（{b}）": "Summarize results of {a} ({b})",
  "运行 AI 编程助手：它会按自己的权限设置读写文件、访问网络": "Runs an AI coding assistant: it reads and writes files and accesses the network according to its own permission settings",
  "让 AI 编程助手跳过权限确认或沙箱，等于让它在主机上随意执行命令": "Making an AI coding assistant skip permission prompts or the sandbox amounts to letting it run any command on the host",
  "AI 编程助手的参数看不全，无法确认有没有跳过权限确认": "The AI coding assistant's arguments can't be fully seen, so it can't be confirmed whether permission prompts are skipped",
  "写审计失败，没有暂存": "Could not write the audit log; the file was not staged",
  "写审计失败，没有取消：{a}": "Could not write the audit log; not cancelled: {a}",
  "交给主 Agent（{a}）：{b}": "To the main agent ({a}): {b}",
  "容器实例名不对": "Invalid container instance name",
  "{a} 没有容器版": "{a} has no container edition",
  "会话不存在": "This chat no longer exists",
  "至少选一个助手，最多 {a} 个": "Pick at least one assistant and at most {a}",
  "交给主 Agent 时只能选它一个": "When handing work to the main agent, it must be the only one picked",
  "同一个助手选了两次": "The same assistant is picked twice",
  "这个会话太长了，请新开一个": "This chat has grown too long; please start a new one",
  "上一条还没回复完，等它结束再发": "The last message is still being answered; wait for it to finish",
  "没有可以汇总的回复": "There are no replies to sum up",
  "{a} 是只读的助手，不能放开改文件": "{a} is a read-only assistant and can't be allowed to edit files",
  "汇总各个助手的回复（{a}）": "Sum up the assistants' replies ({a})",
  "任务已经提交，但会话没存下来，到“活动”里看结果": "The task was submitted, but the chat couldn't be saved; see the result under Activity",
  "删除和助手的会话：{a}": "Deleted the chat with an assistant: {a}",
};

export default dict;
