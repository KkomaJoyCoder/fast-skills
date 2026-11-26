# 原生桌面迁移验收

目标：以 Go + MyGo 原生 UI 交付 Fast Skills，桌面和 CLI 共用 Go 核心。每次只管理所选技能，默认存放到 `~/.agents/skills/<name>`，按需安装到 Agent。用户补充关心跨平台：保留 macOS、Windows、Linux 构建能力，分别编译验证；真实运行验收使用当前 macOS，其他平台不宣称已运行测试。

基线：当前目录无 Git；编辑前的 33 个文件已完整归档到 `/var/folders/bn/fgqbr6yx2976rq2_vnq0nymm0000gn/T/fast-skills-native-baseline-6nor216x/source.tar.gz`，并有 SHA-256 清单。原 Node 实现 `npm test`：37/37 通过。

授权：用户明确要求 one-shot 完成 Go + MyGo 原生迁移。可安装项目内开发依赖、编写代码、构建、运行和验证本地应用。不发布、不配置开机启动、不改动真实技能内容、不安装到系统 Applications。

| ID | 必需行为 | 验收证据 | 状态 |
| --- | --- | --- | --- |
| R1 | Go + MyGo 原生窗口，可构建 .app，无 Node/WebView 运行依赖 | `make cross-build`；原生 `kind: content`；已签名发布包的 WindowServer 窗口与 DMG 校验 | 已验证 |
| R2 | 单个本地/Git 技能查找、选择、共享存放，其他技能不纳管 | Core 实际文件/Git 测试；原生 UI 查找多技能目录后只加入 alpha，peer 未发布 | 已验证 |
| R3 | 多 Agent 软链接预览/安装/卸载，同名冲突、备份接管与恢复 | Core 文件断言与提交失败回退；原生预览、接管、恢复 Qoder 原副本和卸载 | 已验证 |
| R4 | 按技能 Git 跟踪、检查/更新、锁定、自动更新；保留本地修改和被删除技能 | Core 独立策略、删除、越界、脏快照、分叉、失败测试；原生检查/固定/更新及窗口隐藏后的自动更新 | 已验证 |
| R5 | CLI 覆盖现有管理命令，JSON 配置兼容 v1；原 Web serve 入口替换为原生启动 | CLI 集成与 v1 数据载入；四架构 CLI 构建；退出应用后 CLI 写入成功 | 已验证 |
| R6 | 原生界面覆盖技能、添加、安装、来源、Agents、记录和设置；异步不阻塞 UI | `make e2e` 真实原生控件；视图测试、最小窗口、弹窗 Escape；实际截图已查看 | 已验证 |
| R7 | 后台任务停止、错误恢复、并发锁和配置原子写入 | `make check` race；并发 Manager、子进程崩溃锁释放、Git 取消；真实隐藏/自动更新/退出 | 已验证 |
| R8 | 开发和交付说明准确，完整变更审查 | `make check`、原生 E2E、三平台 GUI/CLI 构建、发布包校验；需求与代码自审记录见下文 | 已验证 |

实现顺序：原生运行假设 → Go 核心与兼容测试 → CLI → 原生界面与后台生命周期 → 打包与实际验收 → 归档旧实现。

复用依据：`src/manager.mjs` 等现有实现及 `test/*.test.mjs` 是行为来源；保留配置键、默认路径、命令和保护规则，按职责迁移到 Go。旧 React 组件只作为布局与交互参考；桌面入口使用 MyGo `ui` 原生渲染。

阶段 1：项目内 Go 1.27.4 的官方 SHA-256 已校验，MyGo v0.10.0 已锁定。原生验证程序构建成功；实际窗口的 automation `windows` 返回 `kind: content`，已读取中文控件、点击关闭，并捕获和查看 `.artifacts/native-probe.png`。原生运行假设已验证。开始 Go 核心与兼容测试；完整应用打包仍待验收。

阶段 2：Go 核心 `go test ./internal/core -count=1` 已通过（含真实本地 Git、技能隔离、共享/原地存放、文件权限、冲突、恢复、事务回退、目录别名、旧 v1 格式和后台策略）。增量基线 `.artifacts/core-verified.tar.gz`。开始 CLI 和原生接入。新增保护：上游元数据无效或更改技能名称时保留当前版本。

阶段 3：CLI 完成；实际原生 UI 已接入全部管理路径。`.artifacts/native-ui-verified.tar.gz` 保存该阶段增量基线。真实操作验证了添加单个技能、预览和接管、恢复、卸载、自定义 Agent、查找已有技能、Git 检查/固定/更新、设置错误恢复及后台生命周期。

阶段 4（2026-11-24）：发布与交付检查完成。

- `make check`：格式、`go vet ./...`、`go test -race ./...` 全部通过。新增回归覆盖 Agent 编辑不保存派生计数、取消 Git 命令、并发写入和强制结束进程后的锁释放。
- `make e2e`：编译的原生应用使用隔离 home 和本地 Git 仓库，九组真实交互流程通过；隐藏主窗口后等候实际一分钟调度并确认链接读到新版本；退出后通过 CLI **写操作**确认锁已释放。结果 `.artifacts/native-e2e-results.json`。
- `make cross-build`：生成 macOS Universal `.app/.dmg`、Windows x64 `.exe`、Linux x64 DEB/RPM/归档/PKGBUILD；`make cross-cli` 生成 macOS arm64/amd64、Windows amd64、Linux amd64 CLI。`file` 确认 Mach-O 双架构、PE32+ GUI 和 ELF 格式。
- `python3 scripts/package-smoke.py`：ad hoc 签名验证、DMG 校验通过；实际运行发布包，WindowServer 记录了 1240×800 的可见窗口；未创建测试 automation socket，也没有写入隔离配置。结果 `.artifacts/release-smoke.json`。
- `.artifacts/ui-empty.png`、`ui-add.png`、`ui-install.png`、`ui-skills.png`、`ui-sources.png` 为真实原生窗口截图，已查看技能库、安装预览与来源页，侧栏、弹窗和文字布局符合保留的信息结构。
- `python3 -m py_compile` 对三个 Python 开发/验收脚本通过；项目内 Go SDK 重复执行安装脚本会复用已校验的版本。

自审范围：当前 Go 源码、CLI、原生生命周期、开发/验收脚本、构建配置、旧源码归档及使用说明；没有 Git 历史，采用原始内容归档与文件清单区分改动，未做提交或发布。需求方面 R1–R8 均在上述范围内已验证。质量方面修复了派生计数被回写、Sidebar 控件标识使用方式，并将删除 PID 锁的恢复方式替换为操作系统锁，避免崩溃恢复中的竞争；保持原子配置写入与失败回退。无已知阻止本机交付的问题。

原 Node 源码归档 `archive/legacy-node-0.1.0.tar.gz` 已与原基线逐字节哈希核对，SHA-256 为 `c72b46daccb194b8c630e50a9b31beecc08467d9157ba8413f6a29d32671c92e`；原目录移动至 `.artifacts/legacy-node-retired`，旧本地服务已停止。当前开发与运行不依赖 Node。

验证边界：实际 UI、链接、后台与退出验证仅覆盖当前 macOS Apple Silicon。macOS Intel、Windows 和 Linux 已编译/打包，未做对应机器上的运行验收；Windows junction、文件锁和托盘仍需实机检查。macOS 使用本机 ad hoc 签名，未进行 Developer ID 公证；Windows 未生成安装器。没有发布、安装到 Applications、配置开机启动或修改真实技能目录。
