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

下面四个图标取自各项目自己的仓库，按仓库的许可使用：

| 文件 | 来源 | 许可 | 改动 |
| --- | --- | --- | --- |
| openclaw.svg | openclaw/openclaw 的 `apps/linux/src-tauri/icons/icon.svg` | MIT | 渐变换成纯色 #E03E3E（目录的图标不允许 `url(`） |
| hermes-agent.svg | NousResearch/hermes-agent 的 `assets/icon-master.svg` | MIT | 原图 116 KB，按 256 像素重新描成一条简化的路径，去掉白色圆角底 |
| litellm.svg | BerriAI/litellm 的 `litellm/proxy/logo_monogram.png` | MIT | 原图是 256 像素的位图（目录的图标不允许内嵌位图）：把蓝色的部分描成一条路径，填上原图的蓝色 #0117BE |
| lumibox.svg | tsienwan/lumibox 的 `web/public/favicon.svg` | AGPL-3.0 | 四处渐变换成纯色，去掉发光滤镜（目录的图标不允许 `url(`） |

`openclaw-docker.svg`、`hermes-docker.svg` 是 `openclaw.svg`、`hermes-agent.svg` 的原样副本，给容器版的清单用（图标按应用名取）。

下面三个是官方标志，**没有自由分发的许可**，只用来标明是哪个应用（指示性使用）；所有者要求撤下时改回清单里 `icon` 指定的通用图标：

| 文件 | 品牌 | 来源 | 改动 |
| --- | --- | --- | --- |
| codex.svg | OpenAI（Codex CLI） | Simple Icons 13.0.0 的 `openai.svg`（之后的版本应 OpenAI 的要求不再收录） | 填成黑色 |
| open-webui.svg | Open WebUI | open-webui/open-webui 的 `static/static/favicon.png`（项目自己的许可对品牌另有约定） | 原图是位图（仓库里的 `favicon.svg` 也只是包着位图）：把“OI”两个字描成一条路径，去掉白色圆角底，画面裁到字的周围 |
| antigravity-cli.svg | Google Antigravity | 官网 antigravity.google 的 `favicon.svg` | 原图靠蒙版和模糊滤镜叠出彩色，目录的图标不允许 `url(`：改成同样的色块各用几层半透明的纯色叠出渐变，用 CSS 的 `clip-path: path()` 裁到标志的轮廓里（不需要引用），颜色和原图接近但不完全一样；去掉圆形底 |

这些图标和名称是各自所有者的商标，在这里只用来标明是哪个应用，不表示所有者认可或赞助本项目。
没有收官方图标的应用（目前是 OpenList 和 3x-ui），页面上用清单里 `icon` 指定的通用图标。
Simple Icons 里名为 Hermes 的是一家快递公司，AList 是 OpenList 分叉之前的原项目，都不能拿来用。
OpenList 的图标是 CC BY-NC-SA 4.0（不允许商用），和本项目的 AGPL 不相容；3x-ui 只有带发光和条纹的立体字位图，描不成 8 KB 以内还像原图的路径。

新增图标的要求：单个 SVG 文件、不超过 8 KB、文件名和应用名一致；不能有脚本、外部引用（`href`）或 `foreignObject`。
