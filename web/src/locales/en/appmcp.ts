// 英文词典：一键接入 Hostower 的 MCP（pages/AppMCP.tsx）。
const dict: Record<string, string> = {
  "连接到 Hostower": "Connect to Hostower",
  "连接到 Hostower：让它通过 MCP 查看主机、提交请求": "Connect to Hostower: let it view hosts and submit requests over MCP",
  "把 {name} 接入 Hostower": "Connect {name} to Hostower",
  "面板给它签发一个 MCP 令牌，把 Hostower 的地址写进它的配置、令牌写进只有登录账号能读的文件，最后试连一次。之后它能查看主机、提交请求：每条命令照常判级，按主机的档位决定要不要等你批准，L3 永远要你当场验证。令牌不会显示出来，也不会出现在命令和审计里。": "The panel issues it an MCP token, writes Hostower's address into its configuration and the token into a file only the login account can read, then tries the connection once. After that it can view hosts and submit requests: every command is classified as usual, the host's approval mode decides whether it waits for your approval, and L3 always needs you to verify on the spot. The token is never shown and never appears in commands or the audit log.",
  "现在的状态": "Current status",
  "已接入，令牌 {name}": "Connected, token {name}",
  "还没接入": "Not connected",
  "重新接入（换一个新令牌）": "Reconnect (issue a new token)",
  "断开": "Disconnect",
  "令牌有效期": "Token validity",
  "到期后它就连不上了，到时候再接入一次。接入要先验证身份。": "When it expires the assistant can no longer connect; connect it again then. You verify your identity before connecting.",
  "断开会马上吊销令牌，再提交一个请求把它配置里的 Hostower 和存着的令牌删掉。": "Disconnecting revokes the token right away, then submits a request that removes Hostower and the stored token from its configuration.",
  "要不要等你批准由主机的档位决定，在 ": "Whether it waits for your approval depends on the host's approval mode, set in ",
  "设置 → 安全 → 主机的档位": "Settings → Security → Host approval modes",
  " 里改。": ".",
  "要执行的命令": "Command to run",
  "接入": "Connect",
  "重新接入": "Reconnect",
};

export default dict;
