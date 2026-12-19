// 德文词典：一键接入 Hostower 的 MCP（pages/AppMCP.tsx）。
const dict: Record<string, string> = {
  "连接到 Hostower": "Mit Hostower verbinden",
  "连接到 Hostower：让它通过 MCP 查看主机、提交请求": "Mit Hostower verbinden: über MCP Hosts ansehen und Anfragen stellen lassen",
  "把 {name} 接入 Hostower": "{name} mit Hostower verbinden",
  "面板给它签发一个 MCP 令牌，把 Hostower 的地址写进它的配置、令牌写进只有登录账号能读的文件，最后试连一次。之后它能查看主机、提交请求：每条命令照常判级，按主机的档位决定要不要等你批准，L3 永远要你当场验证。令牌不会显示出来，也不会出现在命令和审计里。": "Das Panel stellt ein MCP-Token aus, schreibt die Adresse von Hostower in die Konfiguration und das Token in eine Datei, die nur das Login-Konto lesen kann, und testet die Verbindung einmal. Danach kann der Assistent Hosts ansehen und Anfragen stellen: Jeder Befehl wird wie üblich eingestuft, der Freigabemodus des Hosts entscheidet, ob er auf Ihre Freigabe wartet, und L3 verlangt immer eine Bestätigung vor Ort. Das Token wird nie angezeigt und erscheint weder in Befehlen noch im Audit-Log.",
  "现在的状态": "Aktueller Stand",
  "已接入，令牌 {name}": "Verbunden, Token {name}",
  "还没接入": "Nicht verbunden",
  "重新接入（换一个新令牌）": "Neu verbinden (neues Token)",
  "断开": "Trennen",
  "令牌有效期": "Gültigkeit des Tokens",
  "到期后它就连不上了，到时候再接入一次。接入要先验证身份。": "Nach Ablauf kann er sich nicht mehr verbinden; verbinden Sie ihn dann neu. Vor dem Verbinden bestätigen Sie Ihre Identität.",
  "断开会马上吊销令牌，再提交一个请求把它配置里的 Hostower 和存着的令牌删掉。": "Trennen widerruft das Token sofort und stellt dann eine Anfrage, die Hostower und das gespeicherte Token aus seiner Konfiguration entfernt.",
  "要不要等你批准由主机的档位决定，在 ": "Ob er auf Ihre Freigabe wartet, entscheidet der Freigabemodus des Hosts, einzustellen unter ",
  "设置 → 安全 → 主机的档位": "Einstellungen → Sicherheit → Freigabemodi der Hosts",
  " 里改。": ".",
  "要执行的命令": "Auszuführender Befehl",
  "接入": "Verbinden",
  "重新接入": "Neu verbinden",
};

export default dict;
