# 应用图标

这里的图标来自 [Simple Icons](https://github.com/simple-icons/simple-icons) 16.38.0、16.39.0、16.41.0（CC0-1.0），
填上了各自品牌的主色，编进可执行文件，页面上用 `data:` 地址显示，不从任何外部地址加载。

| 文件 | 品牌 | 颜色 |
| --- | --- | --- |
| claude-code.svg | Claude Code | #D97757 |
| deepseek-harness.svg | DeepSeek | #5786FE |
| redis.svg | Redis | #FF4438 |
| postgres.svg | PostgreSQL | #4169E1 |
| mariadb.svg | MariaDB | #003545 |
| portainer.svg | Portainer | #13BEF9 |
| uptime-kuma.svg | Uptime Kuma | #5CDD8B |
| ollama.svg | Ollama | #000000 |
| n8n.svg | n8n | #FF91AC |
| new-api.svg | New API | #A39AE6 |
| 1password-cli.svg | 1Password | #145FE4 |
| bitwarden-secrets.svg、bitwarden-cli.svg | Bitwarden | #175DDC |
| authelia.svg | Authelia | #113155 |
| qbittorrent.svg | qBittorrent | #2F67BA |

下面七个图标取自各项目自己的仓库，按仓库的许可使用：

| 文件 | 来源 | 许可 | 改动 |
| --- | --- | --- | --- |
| openclaw.svg | openclaw/openclaw 的 `apps/linux/src-tauri/icons/icon.svg` | MIT | 渐变换成纯色 #E03E3E（目录的图标不允许 `url(`） |
| hermes-agent.svg | NousResearch/hermes-agent 的 `assets/icon-master.svg` | MIT | 原图 116 KB，按 256 像素重新描成一条简化的路径，去掉白色圆角底 |
| litellm.svg | BerriAI/litellm 的 `litellm/proxy/logo_monogram.png` | MIT | 将原图描成矢量路径，保留外形和品牌蓝 #0117BE，蓝白对调为白底蓝标，边上裁掉一像素 |
| lumibox.svg | tsienwan/lumibox 的 `web/public/favicon.svg` | AGPL-3.0 | 四处渐变换成纯色，去掉发光滤镜（目录的图标不允许 `url(`） |
| aleph.svg | tsienwan/aleph 的 `web/public/icon.svg` | AGPL-3.0 | 渐变的圆环换成一圈颜色依次变化的纯色弧线，去掉发光滤镜（目录的图标不允许 `url(`），底图改成直角（圆角由页面裁） |
| prowlarr.svg | Prowlarr/Prowlarr 的 `Logo/Prowlarr.svg` | GPL-3.0 | 原图 27 KB：去掉编辑器留下的信息，坐标取整到 512 的画布，同色相邻的图形并成一组，图形没有动 |
| hindsight.svg | hindsightai/hindsight 的 `hindsight-integrations/grok-bot/assets/logo.svg` | MIT | 只留图形、去掉下面的“Hindsight”字样，渐变换成其中的主色 #0079CE（目录的图标不允许 `url(`），坐标保留一位小数，画面裁到图形周围 |

`openclaw-docker.svg`、`hermes-docker.svg` 是 `openclaw.svg`、`hermes-agent.svg` 的原样副本，给容器版的清单用（图标按应用名取）。

下面三个是官方标志，**没有自由分发的许可**，只用来标明是哪个应用（指示性使用）；所有者要求撤下时改回清单里 `icon` 指定的通用图标：

| 文件 | 品牌 | 来源 | 改动 |
| --- | --- | --- | --- |
| codex.svg | OpenAI（Codex CLI） | Simple Icons 13.0.0 的 `openai.svg`（之后的版本应 OpenAI 的要求不再收录） | 填成黑色 |
| open-webui.svg | Open WebUI | open-webui/open-webui 的 `static/static/favicon.png`（项目自己的许可对品牌另有约定） | 原图是位图（仓库里的 `favicon.svg` 也只是包着位图）：把“OI”两个字描成一条路径，去掉白色圆角底，画面裁到字的周围 |
| antigravity-cli.svg | Google Antigravity | 官网 antigravity.google 的 `favicon.svg` | 原图靠蒙版和模糊滤镜叠出彩色，目录的图标不允许 `url(`：改成同样的色块各用几层半透明的纯色叠出渐变，用 CSS 的 `clip-path: path()` 裁到标志的轮廓里（不需要引用），颜色和原图接近但不完全一样；去掉圆形底 |

这些图标和名称是各自所有者的商标，在这里只用来标明是哪个应用，不表示所有者认可或赞助本项目。
**`openlist.svg` 不在本项目的 AGPL 之下**：它取自 OpenListTeam/Logo 的 `logo.svg`（作者 @ubnm，高清重制 @meethuhu），
按 CC BY-NC-SA 4.0 使用，改动后的这个文件也沿用同一份许可。
改动：把样式表里的颜色变量换成直接写的填充色（#38bdf8、#99f6e4），图形没有动。
这份许可不允许商用：要把本项目用于商业用途的人，需要删掉这个文件（页面会退回清单里 `icon` 指定的通用图标）或向作者取得授权。

`3x-ui.svg` 是本项目自己设计的，不是官方图标的副本：3x-ui 的官方图标（MHSanaei/3x-ui 的 `docs/public/icon.png`）是带发光和条纹的立体字位图，
目录的图标不允许内嵌位图。这里只沿用“绿色的 3X”这个主题，字形是另画的：棱角分明、转角切了小斜角的“3”和两条斜杠拼成的“X”，墨色（#0F172A）的字，“X”从左上到右下的那一笔是薄荷色（#2DD4BF）。

`socks5-proxy.svg` 也是本项目自己设计的：天蓝色（#0EA5E9）的六边形表示中转的节点，里面一上一下两支白色箭头表示来回转发。

`aleph-search.svg` 是为独立搜索适配器设计的原创蜂鸟标志。蓝绿双翼和靛蓝色身体画在白底上，橙色鸟喙呼应 Prowlarr 的品牌色。

目录里的应用现在都有图标；清单里的 `icon` 是图标文件不在时用的通用图标。
Simple Icons 里名为 Hermes 的是一家快递公司，AList 是 OpenList 分叉之前的原项目，都不能拿来用。

图标默认缩小放在白底的方块里。Aleph、独立搜索适配器和 LiteLLM 自带方形底图，在清单里写 `logoFill: true`。底图铺满画布，页面负责裁圆角。

新增图标的要求：单个 SVG 文件、不超过 8 KB、文件名和应用名一致；不能有脚本、外部引用（`href`）或 `foreignObject`。
