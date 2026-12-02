// de 词典：自己发起的操作就地批准（quick.tsx）和设置页里的开关。
const dict: Record<string, string> = {
  "已开始执行。进度和结果在“活动”里也能看到":
    "Gestartet. Fortschritt und Ergebnisse finden Sie auch unter „Aktivität“",
  "请求留在“审批”里，过期之前都可以去批准":
    "Die Anfrage bleibt unter „Genehmigungen“; dort können Sie sie bis zum Ablauf genehmigen",
  "确认高危操作":
    "Hochrisiko-Vorgang bestätigen",
  "确认执行":
    "Bestätigen",
  "稍后再批":
    "Später genehmigen",
  "验证身份并执行":
    "Bestätigen und ausführen",
  "这是高危操作：输入主机名确认，再用 Passkey 或动态码验证身份，就会开始执行。实际命令和判定理由可以在详情里核对。":
    "Das ist ein Hochrisiko-Vorgang: Geben Sie zur Bestätigung den Hostnamen ein und bestätigen Sie dann Ihre Identität mit Passkey oder Authenticator-Code; danach startet die Ausführung. Die tatsächlichen Befehle und die Gründe der Einstufung lassen sich in den Details prüfen.",
  "确认后开始执行。实际命令和判定理由可以在详情里核对。":
    "Die Ausführung startet, sobald Sie bestätigen. Die tatsächlichen Befehle und die Gründe der Einstufung lassen sich in den Details prüfen.",
  "查看实际命令和判定理由":
    "Tatsächliche Befehle und Gründe der Einstufung ansehen",
  "L1 操作提交后会直接执行":
    "L1-Vorgänge werden sofort nach dem Absenden ausgeführt",
  "L1 操作提交后会先请你确认":
    "L1-Vorgänge fragen nach dem Absenden zuerst nach Ihrer Bestätigung",
  "自己发起的操作":
    "Eigene Vorgänge",
  "只影响这台设备":
    "Gilt nur für dieses Gerät",
  "在页面上提交操作以后不用再去请求页批准：L1（变更）可以提交后直接执行；L2（高危）就地弹出确认框，输入主机名、用 Passkey 或动态码验证身份后执行；L3 仍要到请求页逐项核对。审计里照常记下是谁批准的。AI 提交的请求不受影响，它们看下面主机的档位。":
    "Nachdem Sie einen Vorgang auf einer Seite abgesendet haben, müssen Sie ihn nicht mehr auf der Anfragenseite genehmigen: L1 (Änderungen) kann sofort nach dem Absenden laufen; bei L2 (hohes Risiko) öffnet sich direkt eine Bestätigung, in der Sie den Hostnamen eingeben und Ihre Identität mit Passkey oder Authenticator-Code bestätigen; L3 wird weiterhin Punkt für Punkt auf der Anfragenseite geprüft. Das Audit-Protokoll hält wie gewohnt fest, wer genehmigt hat. Von der KI eingereichte Anfragen sind nicht betroffen; sie folgen den Freigabemodi der Hosts unten.",
  "L1 操作提交后直接执行":
    "L1-Vorgänge sofort nach dem Absenden ausführen",
  "关掉时，L1 操作也会先弹出确认框。":
    "Ausgeschaltet zeigen auch L1-Vorgänge zuerst eine Bestätigung.",
};

export default dict;
