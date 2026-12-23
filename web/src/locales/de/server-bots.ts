// de 词典：智能体的服务端文字（错误、请求说明、审计）。
const dict: Record<string, string> = {
  "这个智能体已经删掉了": "Dieser Bot wurde gelöscht",
  "{a} 还没建好": "{a} ist noch nicht bereit",
  "智能体不能当主 Agent": "Ein Bot kann nicht der Haupt-Agent sein",
  "和智能体 {a} 对话：{b}": "Chat mit Bot {a}: {b}",
  "智能体的编号不对": "Ungültige Bot-ID",
  "介绍最长 {a} 个字": "Die Beschreibung darf höchstens {a} Zeichen haben",
  "设定最长 {a} 个字": "Die Vorgaben dürfen höchstens {a} Zeichen haben",
  "头像不对": "Ungültiger Avatar",
  "新建智能体 {a}": "Bot {a} erstellen",
  "修改智能体 {a}": "Bot {a} ändern",
  "删除智能体 {a}": "Bot {a} löschen",
  "新建智能体 {a}（{b} 上的 {c}）": "Bot {a} erstellen ({c} auf {b})",
  "修改智能体 {a}（{b} 上的 {c}）": "Bot {a} ändern ({c} auf {b})",
  "删除智能体 {a}（{b} 上的 {c}）": "Bot {a} löschen ({c} auf {b})",
  "换智能体 {a} 的头像": "Avatar von Bot {a} geändert",
  "从列表里移走智能体 {a}（{b}，没有动 Hermes）": "Bot {a} aus der Liste entfernt ({b}, Hermes unverändert)",
  "保存智能体失败": "Bot konnte nicht gespeichert werden",
  "移走智能体失败": "Bot konnte nicht entfernt werden",
  "没有这个智能体": "Diesen Bot gibt es nicht",
  "上一次的改动还没做完，等它结束再改": "Die vorige Änderung läuft noch. Bitte warten, bis sie fertig ist",
  "没有做完就中断了": "Vor dem Abschluss abgebrochen",
  "Hermes 里没有这个智能体，可能在别处删掉了": "Hermes hat diesen Bot nicht. Vielleicht wurde er anderswo gelöscht",
};

export default dict;
