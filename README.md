# Fast Skills

一份技能，连接所有 Agent。Go + MyGo 原生桌面应用和 CLI，共用同一个管理核心，无 Node.js、浏览器或 WebView 运行依赖。

从本地目录或 Git 仓库中选择**单个技能**，默认存放到 `~/.agents/skills/<技能名>`，再按需软链接到 Claude Code、Qoder 或自定义 Agent。不会自动收录整个仓库，也不会接管 Agent 目录中的其他技能。

## 使用桌面应用

本次生成的 macOS 安装包：`build/darwin-universal/fast-skills-0.2.0.dmg`；也可直接打开应用：

```sh
open "build/darwin-universal/Fast Skills.app"
```

1. 在“技能库 → 添加技能”输入本地目录或 Git 地址，点击“查找技能”，选择一项后添加。
2. 本地技能会复制到共享目录，保留原始文件；已经位于共享目录中的技能直接使用。“原地跟踪”可继续使用原位置。
3. Git 技能在数据目录中保存版本快照，共享位置链接到所跟踪的技能，后续更新保持链接目标稳定。
4. 选择 Agent，预览安装路径后确认安装。同名副本需要勾选“备份已有副本并接管”，备份保存在目标目录所在的文件系统，可在“操作记录”恢复。
5. 在“来源跟踪”检查或更新版本。自动更新按技能单独启用，固定版本、已修改的文件和上游删除的技能均会保留当前版本。

默认 Agent 路径为 `.claude/skills`、`.agents/skills`、`.qoder/skills`、`.codex/skills` 和 `.codex-plus/skills`，均相对于用户目录。可在 Agents 中编辑或新增路径。技能放进共享目录后，Codex 可直接使用；其他 Agent 按所选目标建立链接。

“关闭窗口后继续在系统托盘运行”默认开启。关闭主窗口会保留后台定时检查，托盘菜单或再次打开应用可返回窗口。**退出 Fast Skills 会停止后台任务**。托盘不可用时关闭窗口直接退出。不会自动注册开机启动。

## CLI

```sh
make cli
./build/fast-skills --help
./build/fast-skills source inspect ~/my-skills
./build/fast-skills source add ~/my-skills --skill code-review
./build/fast-skills source add owner/repo --git --skill skills/code-review --branch main --auto-update
./build/fast-skills list --json
./build/fast-skills preview '<技能ID>' --agent claude,qoder
./build/fast-skills install '<技能ID>' --agent claude,qoder
./build/fast-skills check
./build/fast-skills update
./build/fast-skills watch --interval 60
```

`--skill` 使用查找结果中的相对路径；单技能目录可省略。`--in-place` 使用原位置。`source set <ID> --pin / --unpin / --auto-update / --no-auto-update` 修改跟踪策略。

其他命令：`source list/remove`、`agent list/add/set/remove`、`discover`、`uninstall <安装记录ID...>`、`backup list/restore`。`--json` 输出结构化结果；错误输出到 stderr，失败返回非零退出码。`--home <目录>` 或 `FAST_SKILLS_HOME` 指定管理数据目录。桌面和 CLI 通过同一个文件锁协调写入，忙碌时可稍后重试。

原 Web 入口 `serve` 已移除，管理界面使用原生应用。原有技能管理命令和 v1 JSON 配置保留兼容。

## 数据与保护规则

- 管理数据默认在 `~/.fast-skills/config.json`，配置版本仍为 1；旧来源没有 `skillPath` 时保留原索引方式。
- `.lock` 是持久的操作系统锁文件，进程退出或崩溃后内核会释放锁；文件仍存在是正常的，运行期间不要删除它。使用迁移后的程序前应停止旧 Node 进程。
- 共享技能默认在 `~/.agents/skills`，可选择原地跟踪。卸载只移除受管链接和记录；移除跟踪保留技能文件及快照。
- 已存在的共享同名技能不会被覆盖；其他受管技能不能通过接管覆盖。
- 安装批次先检查全部冲突，操作或配置提交失败时回退已执行的文件操作。
- 目录别名不能重复占有同一安装路径。外部修改的安装路径、失效或越界的资源链接会阻止对应操作。
- Git 更新只在远端领先且当前目录未修改时切换快照。历史分叉、上游移动/删除技能、无效元数据或更改技能名称时保留当前版本。
- 使用本机 Git 及其现有 SSH/凭据配置；不保存密码或 token。HTTPS 仓库地址不能包含嵌入式凭据。

## 开发与验证

需要 Git 和 **Go 1.27.3+**。当前锁定 MyGo v0.10.0。macOS/Linux 没有 Go 时，可使用项目内安装，不修改系统 Go：

```sh
python3 scripts/bootstrap-go.py  # 官方 SDK，校验 SHA-256，安装到 .tools/go
make dev                       # 直接运行原生窗口
make test                      # Go 核心、CLI、原生视图测试
make check                     # 格式、vet、race 测试
make build                     # CLI 和当前平台的桌面安装包
make cross-build               # macOS Universal、Windows x64、Linux x64 包
make e2e                       # 编译后驱动真实原生控件，使用隔离目录
make smoke                     # 验证已构建 macOS Universal 发布包的签名、DMG 和真实窗口
```

已有合适 Go 环境时，`go run .`、`go test ./...` 和 `go tool mygo build` 可直接使用。Windows 可运行这些 Go 命令；项目内 SDK 安装脚本面向 macOS/Linux。

`scripts/go` 优先使用项目内 Go，并将构建和依赖缓存放在 `.tools/`。`mygo.json` 为纯原生项目配置，不构建 Web 前端。开发用 automation 插件只在 `-tags e2e` 时编入，发布包不包含控制 socket。

测试使用真实临时文件和本地 Git 仓库，不需要公网仓库，也不触碰真实的 Agent 技能。`FAST_SKILLS_USER_HOME` 可单独指定技能用户目录，供隔离测试使用；它不会改动操作系统的 HOME。真实窗口测试会等待一次最短的一分钟后台检查，结果及截图保存在 `.artifacts/`。

目录：`internal/core` 管理与文件保护，`internal/cli` 命令接口，`internal/desktop` 原生 UI 与生命周期，`cmd/fast-skills` CLI 入口，根目录 `main.go` 桌面入口。

## 平台与交付范围

| 平台 | 生成物 | 本次验证 |
| --- | --- | --- |
| macOS Apple Silicon / Intel | Universal `.app`、`.dmg` | 两种架构编译；Apple Silicon 真实窗口与主流程验证 |
| Windows x64 | `Fast Skills.exe` | 交叉编译、打包；未在 Windows 实机运行 |
| Linux x64 | 可执行文件、`.deb`、`.rpm`、归档及 PKGBUILD | 交叉编译、打包；未在 Linux 桌面运行 |

Linux 原生 UI 需要 GTK 3，系统托盘需要 Ayatana AppIndicator；安装包已声明依赖。Windows 优先创建软链接，无对应权限时尝试目录 junction。Windows/Linux 的路径、链接及托盘行为仍需对应系统的运行验收。Git 在各平台均需安装。

`make cross-build` 同时把各架构 CLI 放在 `build/cli/<平台-架构>/`；当前平台 CLI 为 `build/fast-skills`。

macOS 包当前采用本机 ad hoc 签名，未做 Developer ID 公证；Windows 安装器未生成。代码可在不同平台编译，签名、公证和各系统运行验收需分别完成。

原 Node 0.1.0 实现及其 37 项通过的测试已保存在 `archive/legacy-node-0.1.0.tar.gz`，供迁移对照或恢复，不参与现有构建。完整验收记录见 [docs/native-migration.md](docs/native-migration.md)。
