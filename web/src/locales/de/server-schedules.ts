// Deutsches Wörterbuch: Verlauf geplanter Aufgaben (internal/kernel/schedruns.go).
const dict: Record<string, string> = {
  "马上跑一次定时任务：{a}": "Geplante Aufgabe jetzt ausführen: {a}",
  "被拒绝 {a}": "Abgelehnt: {a}",
  "没有人批准，已过期": "Nicht genehmigt, abgelaufen",
  "被取消": "Abgebrochen",
  "面板重启，中断了": "Durch Neustart des Panels unterbrochen",
  "退出码 {a}": "Exit-Code {a}",
  "这个任务正在执行，等它做完再跑": "Diese Aufgabe läuft gerade. Warten Sie, bis sie fertig ist",
};

export default dict;
