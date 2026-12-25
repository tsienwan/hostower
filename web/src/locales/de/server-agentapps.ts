// de 词典：OpenClaw 和 Hermes Agent 的服务端文字（应用清单、配置报错、判级理由）。
const dict: Record<string, string> = {
  "开源的个人 AI Agent：命令行里干活，也能接消息通道常驻运行。":
    "Ein quelloffener persönlicher KI-Agent: arbeitet auf der Kommandozeile und kann auch dauerhaft hinter Nachrichtenkanälen laufen.",
  "安装到 ~/.hostower/npm，无需 sudo。需要 Node.js 24.x（最低 24.16.0）或 26.1.0 及以上。系统版本不符合要求时，会在用户目录安装经校验的 Node.js，不改系统版本。配置和数据保存在 ~/.openclaw。":
    "Installation in ~/.hostower/npm ohne sudo. Erfordert Node.js 24.x (ab 24.16.0) oder 26.1.0 und höher. Bei Bedarf prüft Hostower die Prüfsumme von Node.js und installiert es im persönlichen Verzeichnis. Die Systemversion bleibt unverändert. Einstellungen und Daten liegen in ~/.openclaw.",
  "在“已安装”里点“配置”选模型供应商、填模型名和 API Key：设置合并进 ~/.openclaw/openclaw.json，别的设置不动。":
    "Klicken Sie unter „Installiert“ auf „Einrichten“, wählen Sie einen Modellanbieter und geben Sie Modellnamen und API-Schlüssel ein: Die Einstellungen werden in ~/.openclaw/openclaw.json eingefügt, andere Einstellungen bleiben unberührt.",
  "配好后在主机的终端里进入项目目录，运行 `openclaw agent exec \"要做的事\"`；也可以在“助手”里给它派任务。":
    "Wechseln Sie danach in einem Terminal auf dem Host in das Projektverzeichnis und führen Sie `openclaw agent exec \"was zu tun ist\"` aus; Sie können ihm auch unter „Assistenten“ Aufgaben zuweisen.",
  "要让它常驻、接消息通道，在终端里运行 `openclaw onboard` 按提示设置。":
    "Um es dauerhaft laufen zu lassen und mit Nachrichtenkanälen zu verbinden, führen Sie in einem Terminal `openclaw onboard` aus und folgen Sie den Anweisungen.",
  "在“已安装”里点“配置”选模型供应商、填模型名和 API Key，然后在主机的终端里运行 openclaw agent exec \"要做的事\"。":
    "Klicken Sie unter „Installiert“ auf „Einrichten“, wählen Sie einen Modellanbieter und geben Sie Modellnamen und API-Schlüssel ein; führen Sie dann in einem Terminal auf dem Host openclaw agent exec \"was zu tun ist\" aus.",
  "Nous Research 的开源 AI Agent：会积累技能和记忆，也能接消息通道常驻运行。":
    "Der quelloffene KI-Agent von Nous Research: Er sammelt Fähigkeiten und Erinnerungen und kann auch dauerhaft hinter Nachrichtenkanälen laufen.",
  "上游只支持用它自己的安装脚本安装：这里下载固定在这个版本上的那一份，核对内容后运行。装在 ~/.hermes（自带 Python 和 Node.js，约占 2.7 GB），命令放进 ~/.local/bin，并把这个目录写进 ~/.bashrc 和 ~/.profile 的 PATH；不装浏览器和桌面控制组件。需要 git、curl、tar；个别系统缺 libatomic 时安装脚本会用 sudo 装它。":
    "Das Upstream-Projekt unterstützt nur die Installation mit seinem eigenen Skript: Hostower lädt die auf diese Version festgelegte Fassung herunter, prüft ihren Inhalt und führt sie aus. Installiert wird nach ~/.hermes (mit eigenem Python und Node.js, etwa 2,7 GB), der Befehl landet in ~/.local/bin, und dieses Verzeichnis wird in ~/.bashrc und ~/.profile in den PATH eingetragen; der Browser und die Komponenten zur Desktop-Steuerung werden nicht installiert. Benötigt git, curl und tar; auf den wenigen Systemen ohne libatomic installiert das Skript es mit sudo.",
  "终端里会列出模型供应商：用方向键选一个，按提示登录或填 API Key。用设备码登录的供应商会打印一个链接和代码，在你自己的浏览器里打开链接、输入代码。":
    "Das Terminal listet die Modellanbieter auf: Wählen Sie einen mit den Pfeiltasten und melden Sie sich an oder geben Sie einen API-Schlüssel ein, wie angezeigt. Anbieter mit Anmeldung per Gerätecode geben einen Link und einen Code aus: Öffnen Sie den Link in Ihrem eigenen Browser und geben Sie den Code ein.",
  "在“已安装”里点“配置”选模型供应商、填模型名和 API Key：设置写进 ~/.hermes/config.yaml，Key 写进 ~/.hermes/.env，别的设置不动。":
    "Klicken Sie unter „Installiert“ auf „Einrichten“, wählen Sie einen Modellanbieter und geben Sie Modellnamen und API-Schlüssel ein: Die Einstellungen werden in ~/.hermes/config.yaml geschrieben, der Schlüssel in ~/.hermes/.env; andere Einstellungen bleiben unberührt.",
  "配好后在主机的终端里运行 `hermes`；也可以在“助手”里给它派任务。":
    "Führen Sie danach in einem Terminal auf dem Host `hermes` aus; Sie können ihm auch unter „Assistenten“ Aufgaben zuweisen.",
  "它没有只读模式：能读写登录账号够得着的文件。第一次运行会在后台留一个它自己的网关进程。":
    "Es hat keinen Nur-Lese-Modus: Es kann jede Datei lesen und schreiben, die das Anmeldekonto erreicht. Der erste Start lässt einen eigenen Gateway-Prozess im Hintergrund weiterlaufen.",
  "在“已安装”里点“配置”选模型供应商、填模型名和 API Key，然后在主机的终端里运行 hermes。卸载保留 ~/.hermes 里的配置和数据。":
    "Klicken Sie unter „Installiert“ auf „Einrichten“, wählen Sie einen Modellanbieter und geben Sie Modellnamen und API-Schlüssel ein; führen Sie dann in einem Terminal auf dem Host hermes aus. Beim Deinstallieren bleiben Konfiguration und Daten in ~/.hermes erhalten.",
  "自定义（OpenAI 兼容接口）":
    "Benutzerdefiniert (OpenAI-kompatible API)",
  "要填模型名（作为默认模型）":
    "Ein Modellname ist erforderlich (wird als Standardmodell verwendet)",
  "这个工具只能装目录里的版本（下载地址和校验值固定在那个版本上）":
    "Dieses Tool kann nur in der Katalogversion installiert werden (Downloadadresse und Prüfsumme sind darauf festgelegt)",
  "这个工具只能装目录里的版本（安装脚本固定在那个版本上）":
    "Dieses Tool kann nur in der Katalogversion installiert werden (das Installationsskript ist darauf festgelegt)",
  "OpenClaw 没有禁用命令执行就运行，等于让它在主机上随意执行命令":
    "OpenClaw ohne deaktivierte Befehlsausführung zu starten heißt, es beliebige Befehle auf dem Host ausführen zu lassen",
  "Hermes Agent 带着文件或终端工具运行：它没有只读模式，能改这个账号够得着的任何文件":
    "Hermes Agent läuft mit Datei- oder Terminal-Werkzeugen: Es hat keinen Nur-Lese-Modus und kann jede Datei ändern, die dieses Konto erreicht",
  "终端里会列出登录方式：用方向键选一个（OpenAI · Codex login 是用 ChatGPT 账号），按提示在你自己的浏览器里打开链接、输入代码。登录后还要选默认模型，见上手指南。": "Das Terminal listet die Anmeldemethoden auf: Wählen Sie eine mit den Pfeiltasten (OpenAI · Codex login verwendet Ihr ChatGPT-Konto), öffnen Sie dann den Link in Ihrem eigenen Browser und geben Sie den Code wie angezeigt ein. Nach der Anmeldung müssen Sie noch ein Standardmodell wählen; siehe Einstiegsanleitung.",
  "Claude Code 带着临时设置运行，无法确认它没有放开权限":
    "Claude Code läuft mit Sitzungseinstellungen; es lässt sich nicht bestätigen, dass seine Berechtigungen nicht erweitert wurden",
  "Antigravity CLI 带着临时设置运行，无法确认它不会自己改文件、执行命令":
    "Antigravity CLI läuft mit Sitzungseinstellungen; es lässt sich nicht bestätigen, dass es nicht von sich aus Dateien ändert oder Befehle ausführt",
  "Antigravity CLI 没有指定 plan 或 accept-edits 模式：它默认自己改文件、执行命令，不再确认":
    "Antigravity CLI wurde weder der Modus plan noch accept-edits vorgegeben: Standardmäßig ändert es von sich aus Dateien und führt Befehle aus, ohne nachzufragen",
};

export default dict;
