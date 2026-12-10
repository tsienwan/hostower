// de 词典：OpenClaw 和 Hermes Agent（应用页、协作页上的说明）。
const dict: Record<string, string> = {
  "{name} 没有只读模式：它拿到的是读写文件和联网查询的工具（不给终端），能改登录账号够得着的任何文件。这类任务固定按 L2 审批。":
    "{name} hat keinen Nur-Lese-Modus: Es bekommt Werkzeuge zum Lesen und Schreiben von Dateien und für Online-Abfragen (kein Terminal) und kann jede Datei ändern, die das Anmeldekonto erreicht. Solche Aufgaben erfordern immer eine L2-Genehmigung.",
  "作为默认模型，合并进它自己的配置里，别的设置不动。":
    "Wird als Standardmodell verwendet und in die eigene Konfiguration des Tools eingefügt; andere Einstellungen bleiben unberührt.",
  "下载上游发布的程序（固定在这个版本上，核对 SHA-512 后才放进去），不用 sudo：":
    "Lädt das vom Upstream-Projekt veröffentlichte Programm herunter (auf diese Version festgelegt und erst nach geprüfter SHA-512 abgelegt), ohne sudo: ",
  "用上游自己的安装脚本（固定在这个版本上，核对内容后才运行）装进登录账号的目录：":
    "Wird mit dem Installationsskript des Upstream-Projekts (auf diese Version festgelegt und vor der Ausführung geprüft) in das Verzeichnis des Anmeldekontos installiert: ",
  "必填，例如 {name}": "Pflichtfeld, zum Beispiel {name}",
  "列表里是常用的几个，随 Hostower 的版本更新；没有你要的就直接输入模型名，以供应商的文档为准。": "Die Liste enthält einige gängige Modelle und wird mit den Hostower-Versionen aktualisiert. Fehlt Ihres, geben Sie den Modellnamen einfach so ein, wie er in der Dokumentation des Anbieters steht.",
  "直接输入模型名，以供应商的文档为准。": "Geben Sie den Modellnamen so ein, wie er in der Dokumentation des Anbieters steht.",
  "列表来自公开的模型目录（{at} 更新），前面几个是常用的；没有你要的就直接输入模型名，以供应商的文档为准。": "Die Liste stammt aus einem öffentlichen Modellkatalog (aktualisiert {at}); die ersten Einträge sind die gängigen. Fehlt Ihres, geben Sie den Modellnamen einfach so ein, wie er in der Dokumentation des Anbieters steht.",
};

export default dict;
