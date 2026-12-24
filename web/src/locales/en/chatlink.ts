// 英文词典：会话接入（pages/ChatLink.tsx）。
const dict: Record<string, string> = {
  "会话接入": "Chat access",
  "让自己的另一个应用（比如 Aleph）接进“助手”的会话": "Let another app of yours, such as Aleph, join the chats under Agents",
  "一个应用用一个令牌，把它和面板的地址一起填进那个应用。从那边发的消息算这个名称发起的，照常判级、审批；要让只读以外的不用每次批准，到“助手的档位”里给它设。令牌只显示一次，签发前要先验证身份。": "Use one token per app and enter it in that app together with the panel address. Messages sent from there count as sent by this name and are rated and approved as usual; to skip approval for more than read-only work, set its mode under Assistant approval modes. The token is shown only once, and you verify your identity before it is issued.",
  "吊销后，用令牌 {name} 的应用立刻看不到这里的会话，也发不了消息。": "Once revoked, the app using token {name} can no longer see these chats or send messages.",
  "面板的地址": "Panel address",
  "接入的应用能做": "A connected app can",
  "列出助手和它们能用的模型": "List the assistants and the models they can use",
  "看你的会话、发消息，取回复里提到的文件": "Read your chats, send messages, and fetch files mentioned in replies",
  "停止它自己发出的消息": "Stop the messages it sent itself",
  "在 Hermes 里新建和修改智能体，照常判级、审批": "Create and change bots in Hermes, rated and approved as usual",
  "接入的应用不能做": "A connected app cannot",
  "批准或拒绝任何请求": "Approve or reject any request",
  "开终端、暂停或恢复执行，改设置、凭据和档位": "Open terminals, pause or resume execution, or change settings, credentials or modes",
  "看到会话以外的请求": "See requests outside the chats",
};

export default dict;
