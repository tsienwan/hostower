// en 词典：OpenClaw 和 Hermes Agent 的服务端文字（应用清单、配置报错、判级理由）。
const dict: Record<string, string> = {
  "开源的个人 AI Agent：命令行里干活，也能接消息通道常驻运行。":
    "An open-source personal AI agent: works from the command line and can also run permanently behind messaging channels.",
  "安装到 ~/.hostower/npm，无需 sudo。需要 Node.js 24.x（最低 24.16.0）或 26.1.0 及以上。系统版本不符合要求时，会在用户目录安装经校验的 Node.js，不改系统版本。配置和数据保存在 ~/.openclaw。":
    "Installs in ~/.hostower/npm without sudo. Requires Node.js 24.x (at least 24.16.0) or 26.1.0 or later. If needed, Hostower installs a checksum-verified copy of Node.js in your home directory and leaves the system version unchanged. Settings and data are stored in ~/.openclaw.",
  "在“已安装”里点“配置”选模型供应商、填模型名和 API Key：设置合并进 ~/.openclaw/openclaw.json，别的设置不动。":
    "Under “Installed”, click “Configure” to choose a model provider and enter the model name and API key: the settings are merged into ~/.openclaw/openclaw.json and other settings are left alone.",
  "配好后在主机的终端里进入项目目录，运行 `openclaw agent exec \"要做的事\"`；也可以在“助手”里给它派任务。":
    "Then open a terminal on the host, go to the project directory and run `openclaw agent exec \"what to do\"`; you can also dispatch tasks to it from “Agents”.",
  "要让它常驻、接消息通道，在终端里运行 `openclaw onboard` 按提示设置。":
    "To keep it running and connect messaging channels, run `openclaw onboard` in a terminal and follow the prompts.",
  "在“已安装”里点“配置”选模型供应商、填模型名和 API Key，然后在主机的终端里运行 openclaw agent exec \"要做的事\"。":
    "Under “Installed”, click “Configure” to choose a model provider and enter the model name and API key, then run openclaw agent exec \"what to do\" in a terminal on the host.",
  "Nous Research 的开源 AI Agent：会积累技能和记忆，也能接消息通道常驻运行。":
    "Nous Research's open-source AI agent: it builds up skills and memory, and can also run permanently behind messaging channels.",
  "上游只支持用它自己的安装脚本安装：这里下载固定在这个版本上的那一份，核对内容后运行。装在 ~/.hermes（自带 Python 和 Node.js，约占 2.7 GB），命令放进 ~/.local/bin，并把这个目录写进 ~/.bashrc 和 ~/.profile 的 PATH；不装浏览器和桌面控制组件。需要 git、curl、tar；个别系统缺 libatomic 时安装脚本会用 sudo 装它。":
    "Upstream only supports installing with its own installer script: Hostower downloads the copy pinned to this version, checks its contents and runs it. It is installed in ~/.hermes (with its own Python and Node.js, about 2.7 GB), the command goes into ~/.local/bin, and that directory is added to PATH in ~/.bashrc and ~/.profile; the browser and desktop-control components are not installed. Requires git, curl and tar; on the few systems that lack libatomic, the installer uses sudo to install it.",
  "终端里会列出模型供应商：用方向键选一个，按提示登录或填 API Key。用设备码登录的供应商会打印一个链接和代码，在你自己的浏览器里打开链接、输入代码。":
    "The terminal lists the model providers: pick one with the arrow keys, then sign in or enter an API key as prompted. Providers that use device-code sign-in print a link and a code: open the link in your own browser and enter the code.",
  "在“已安装”里点“配置”选模型供应商、填模型名和 API Key：设置写进 ~/.hermes/config.yaml，Key 写进 ~/.hermes/.env，别的设置不动。":
    "Under “Installed”, click “Configure” to choose a model provider and enter the model name and API key: the settings are written to ~/.hermes/config.yaml and the key to ~/.hermes/.env; other settings are left alone.",
  "配好后在主机的终端里运行 `hermes`；也可以在“助手”里给它派任务。":
    "Then run `hermes` in a terminal on the host; you can also dispatch tasks to it from “Agents”.",
  "它没有只读模式：能读写登录账号够得着的文件。第一次运行会在后台留一个它自己的网关进程。":
    "It has no read-only mode: it can read and write any file the login account can reach. The first run leaves its own gateway process running in the background.",
  "在“已安装”里点“配置”选模型供应商、填模型名和 API Key，然后在主机的终端里运行 hermes。卸载保留 ~/.hermes 里的配置和数据。":
    "Under “Installed”, click “Configure” to choose a model provider and enter the model name and API key, then run hermes in a terminal on the host. Uninstalling keeps the configuration and data in ~/.hermes.",
  "自定义（OpenAI 兼容接口）":
    "Custom (OpenAI-compatible API)",
  "要填模型名（作为默认模型）":
    "A model name is required (used as the default model)",
  "这个工具只能装目录里的版本（下载地址和校验值固定在那个版本上）":
    "This tool can only be installed at the catalog version (the download address and checksum are pinned to it)",
  "这个工具只能装目录里的版本（安装脚本固定在那个版本上）":
    "This tool can only be installed at the catalog version (the installer script is pinned to it)",
  "OpenClaw 没有禁用命令执行就运行，等于让它在主机上随意执行命令":
    "Running OpenClaw without disabling command execution amounts to letting it run any command on the host",
  "Hermes Agent 带着文件或终端工具运行：它没有只读模式，能改这个账号够得着的任何文件":
    "Hermes Agent is running with file or terminal tools: it has no read-only mode and can change any file this account can reach",
  "终端里会列出登录方式：用方向键选一个（OpenAI · Codex login 是用 ChatGPT 账号），按提示在你自己的浏览器里打开链接、输入代码。登录后还要选默认模型，见上手指南。": "The terminal lists sign-in methods: pick one with the arrow keys (OpenAI · Codex login uses your ChatGPT account), then open the link in your own browser and enter the code as prompted. After signing in you still need to choose a default model; see the getting-started guide.",
  "Claude Code 带着临时设置运行，无法确认它没有放开权限":
    "Claude Code is running with session settings, so there is no way to confirm its permissions have not been opened up",
  "Antigravity CLI 带着临时设置运行，无法确认它不会自己改文件、执行命令":
    "Antigravity CLI is running with session settings, so there is no way to confirm it will not change files or run commands on its own",
  "Antigravity CLI 没有指定 plan 或 accept-edits 模式：它默认自己改文件、执行命令，不再确认":
    "Antigravity CLI is not given the plan or accept-edits mode: by default it changes files and runs commands on its own without asking",
};

export default dict;
