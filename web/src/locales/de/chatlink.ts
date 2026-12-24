// 德文词典：会话接入（pages/ChatLink.tsx）。
const dict: Record<string, string> = {
  "会话接入": "Chat-Zugang",
  "让自己的另一个应用（比如 Aleph）接进“助手”的会话": "Eine andere eigene App, etwa Aleph, an die Chats unter „Assistenten“ anbinden",
  "一个应用用一个令牌，把它和面板的地址一起填进那个应用。从那边发的消息算这个名称发起的，照常判级、审批；要让只读以外的不用每次批准，到“助手的档位”里给它设。令牌只显示一次，签发前要先验证身份。": "Verwenden Sie ein Token pro App und tragen Sie es dort zusammen mit der Adresse des Panels ein. Nachrichten von dort gelten als unter diesem Namen gesendet und werden wie üblich eingestuft und genehmigt; damit nicht jede Aufgabe über „Nur lesen“ hinaus genehmigt werden muss, stellen Sie den Modus unter „Freigabemodi der Assistenten“ ein. Das Token wird nur einmal angezeigt, und vor dem Ausstellen bestätigen Sie Ihre Identität.",
  "吊销后，用令牌 {name} 的应用立刻看不到这里的会话，也发不了消息。": "Nach dem Widerruf kann die App mit dem Token {name} diese Chats nicht mehr sehen und keine Nachrichten mehr senden.",
  "面板的地址": "Adresse des Panels",
  "接入的应用能做": "Eine angebundene App kann",
  "列出助手和它们能用的模型": "Assistenten und ihre verfügbaren Modelle auflisten",
  "看你的会话、发消息，取回复里提到的文件": "Ihre Chats lesen, Nachrichten senden und in Antworten genannte Dateien abrufen",
  "停止它自己发出的消息": "Selbst gesendete Nachrichten stoppen",
  "在 Hermes 里新建和修改智能体，照常判级、审批": "Bots in Hermes anlegen und ändern, mit der üblichen Einstufung und Genehmigung",
  "接入的应用不能做": "Eine angebundene App kann nicht",
  "批准或拒绝任何请求": "Anfragen genehmigen oder ablehnen",
  "开终端、暂停或恢复执行，改设置、凭据和档位": "Terminals öffnen, die Ausführung anhalten oder fortsetzen, Einstellungen, Zugangsdaten oder Modi ändern",
  "看到会话以外的请求": "Anfragen außerhalb der Chats sehen",
};

export default dict;
