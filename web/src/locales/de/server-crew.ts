// de 词典：助手团队和主 Agent 的服务端文字（错误、审计说明）。
const dict: Record<string, string> = {
  "读取助手卡片失败": "Assistentenkarten konnten nicht gelesen werden",
  "名字不能为空，最长 {a} 个字": "Name ist erforderlich, höchstens {a} Zeichen",
  "职责最长 {a} 个字": "Aufgabe darf höchstens {a} Zeichen haben",
  "长期指示最长 {a} 个字": "Dauerhafte Anweisungen dürfen höchstens {a} Zeichen haben",
  "角色只能是通用、开发、审查、答疑之一": "Rolle muss Allgemein, Entwicklung, Prüfung oder Fragen sein",
  "工作目录必须是绝对路径": "Arbeitsverzeichnis muss ein absoluter Pfad sein",
  "助手卡片最多 {a} 张": "Höchstens {a} Assistentenkarten",
  "保存助手卡片失败": "Assistentenkarte konnte nicht gespeichert werden",
  "没有这张助手卡片": "Diese Assistentenkarte gibt es nicht",
  "删除助手卡片失败": "Assistentenkarte konnte nicht gelöscht werden",
  "保存主 Agent 失败": "Haupt-Agent konnte nicht gespeichert werden",
  "找不到登录账号的家目录": "Home-Verzeichnis des Anmeldekontos nicht gefunden",
  "助手卡片 {a}（{b} 上的 {c}，{d!}）": "Assistentenkarte {a} ({c} auf {b}, {d!})",
  "删除助手卡片 {a}（{b}）": "Assistentenkarte {a} gelöscht ({b})",
  "主 Agent：{a} → 没有（令牌已吊销）": "Haupt-Agent: {a} → keiner (Token widerrufen)",
  "主 Agent：{a} → {b!}": "Haupt-Agent: {a} → {b!}",
  "主 Agent：没有 → {a}": "Haupt-Agent: keiner → {a}",
  "主 Agent：没有 → {a}（{b!}）": "Haupt-Agent: keiner → {a} ({b!})",
  "主 Agent：{a}（{b!}） → {c}（{d!}）": "Haupt-Agent: {a} ({b!}) → {c} ({d!})",
  "主 Agent：{a} → {b}（{c!}）": "Haupt-Agent: {a} → {b} ({c!})",
  "主 Agent：{a}（{b!}） → {c}": "Haupt-Agent: {a} ({b!}) → {c}",
  "{a} · 智能体 {b}": "{a} · Bot {b}",
  "正在新建 {a}，等它建好再换主 Agent": "{a} wird gerade erstellt. Warten Sie, bis er fertig ist, bevor Sie den Haupt-Agenten wechseln",
};

export default dict;
