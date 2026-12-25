# 贡献指南

**简体中文** | [English](CONTRIBUTING.en.md)

谢谢你愿意参与。动手之前请读 [AGENTS.md](AGENTS.md)：里面是内核的硬规则，对人和对 AI 助手都适用。

## 许可

提交到本仓库的贡献按 [AGPL-3.0](LICENSE) 授权，和项目其他部分一样；提交拉取请求即表示你有权这样授权你提交的内容。
项目名称和图标的使用规则见 [TRADEMARKS.md](TRADEMARKS.md)。

## 开发环境

- Go 1.26+，Node 24+。
- `git config core.hooksPath .githooks` 启用提交前检查。

## SQLite 构建和更新

Linux 发布版和容器使用 [SQLite 官方 C 源码](https://sqlite.org/download.html)。构建脚本校验锁定的压缩包长度、SHA3-256 和源码版本，再静态链接到面板。`github.com/mattn/go-sqlite3` 只承担 Go 接口，构建使用 `libsqlite3` 标签和自编译的静态库，禁用加载扩展。开发时直接 `go build` 或 `CGO_ENABLED=0 go build` 保留纯 Go 驱动。运行 `hostower version` 可查实际引擎。

- 在仓库根目录运行 `go run ./tools/sqlite -check` 查询官网。CI 也会提示新版本或连接错误。查询不会改变锁定文件。
- 阅读上游发行说明后，运行 `go run ./tools/sqlite -update`。工具取得新版本并校验，更新 `tools/sqlite/version.txt`。人工对照官网再检查版本、年份和 SHA3-256。同版本的摘要变化和降级会被拒绝。引擎随签名面板或镜像一同更新。
- 在 Linux 上构建好前端并运行 `go run ./tools/buildagent dev`。Debian 或 Ubuntu 需要 GCC、binutils 和另一架构的交叉工具链（例如 `bash tools/release/cross.sh arm64`）。执行 `bash tools/release/build.sh --race`，覆盖竞态检查、带 WAL 的数据库在两个驱动之间往返及双架构静态构建。只构建本机目标可用 `bash tools/release/build.sh "$(go env GOHOSTARCH)"`。离线构建可用 `SQLITE_ARCHIVE` 指定已下载的官方 zip 文件，校验相同。

## 提交之前

```bash
gofmt -l .                 # 应该没有输出
go vet ./...
go test ./...
go run ./tools/hygiene
go run ./tools/i18n        # 多语言有没有漏
cd web && npm run build
```

## 用 AI 编码助手

项目规范只写在 [AGENTS.md](AGENTS.md) 一处。OpenAI Codex 和 DeepSeek Harness 直接读它，Claude Code 通过 [CLAUDE.md](CLAUDE.md) 引入它。
不要为某个工具另写一份规则；个人的本地补充放在 `AGENTS.local.md`、`CLAUDE.local.md` 或 `AGENTS.override.md`，它们不进仓库。

## 版本与发布

- 版本号遵循语义化版本，从 `v0.1.0` 开始。
- 发布前在 [CHANGELOG.md](CHANGELOG.md) 和 [CHANGELOG.en.md](CHANGELOG.en.md) 顶部各加一节，并把 `web/package.json`、`deploy/` 里的镜像标签和文档里提到的当前版本一起改掉。
- 打一个 `vX.Y.Z` 标签，[发布流程](.github/workflows/release.yml)会构建、签名并推送镜像。发布页上的说明就是 `CHANGELOG.en.md` 里这一版的那一节，只有英文。
  第一次发布前用 `go run ./tools/relsign gen` 生成一对发布密钥：公钥放进仓库变量 `HOSTOWER_UPDATE_KEY`，私钥放进机密 `HOSTOWER_RELEASE_KEY`。

## 几条约定

- **改判级规则先改测试表**（`internal/kernel/risk/testdata/table.txt`），再改代码。
- **安全内核不接受扩展点**：判级取最高、L3、审批状态机、审计写入不加开关和钩子。
- **仓库里不放真实环境的任何信息**：示例只用保留网段和 `example.com`。
- 一个改动只做一件事；说明里写清楚“为什么”，而不只是“改了什么”。
- README 和常见问题有七种语言（`README.md` 是英文，简体中文是 `README.zh-CN.md`），其他说明文件有中英两份（`*.en.md` 是英文版）；改一份就要同步改其他语言。截图在 `docs/images/screenshots/`，界面变了要重截。
- 安全问题不要开公开 issue，见 [SECURITY.md](SECURITY.md)。
