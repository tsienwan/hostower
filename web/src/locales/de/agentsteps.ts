// 德文词典：助手这一次是怎么做的（pages/AgentSteps.tsx）。
const dict: Record<string, string> = {
  "思考过程": "Gedankengang",
  "用了 {n} 次工具": "Werkzeugaufrufe: {n}",
  "过程": "Ablauf",
  "没有取到过程。": "Der Ablauf konnte nicht geladen werden.",
  "这种助手只说用过哪些工具，不给更细的过程。": "Dieser Assistent nennt nur die verwendeten Werkzeuge, ohne weitere Einzelheiten.",
  "过程太长，中间省略了一部分。": "Der Ablauf ist zu lang; ein Teil in der Mitte wurde ausgelassen.",
  "运行命令": "Befehl ausgeführt",
  "读取文件": "Datei gelesen",
  "查看目录": "Ordner angesehen",
  "修改文件": "Datei geändert",
  "搜索内容": "Gesucht",
  "上网查": "Im Web nachgesehen",
  "交给子助手": "An Unterassistent gegeben",
  "列计划": "Geplant",
  "看原始输出": "Rohausgabe anzeigen",
  "收起原始输出": "Rohausgabe ausblenden",
  "思考": "Gedanke",
  "结果": "Ergebnis",
};

export default dict;
