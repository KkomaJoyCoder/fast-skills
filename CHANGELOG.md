# Changelog

## 0.3.2

- 仓库正式以 MIT 协议开源，应用自动更新源统一切换至主仓库 `KkomaJoyCoder/fast-skills` 的 GitHub Releases。
- 全新改版项目 README 与开源文档，移除向导中的私人示例域名。

## 0.3.1

- 收紧本机 Agent 扫描判定：只认真实已安装的 CLI 可执行程序或 macOS `.app` 应用包，不再因历史残留的空壳目录（如孤立 `~/.cursor/skills`、`~/.trae/skills`）产生误报。
- 补全 macOS 桌面端 CLI 搜索路径（支持 `~/.local/node/bin`、`~/.qoder/entry`、`~/.nvm/versions/node/*/bin`、`~/.volta/bin`、`~/.bun/bin` 等），准确识别非标准目录安装的 Claude、Qoder、Antigravity CLI 等工具。

## 0.3.0

- 统一技能托管模型：不再区分来源，托管技能按设定的分钟间隔自动双向同步，采用「最新修改优先」规则并自动留存旧版备份。
- 自动挂载与 Agent 开关：支持按 Agent 勾选开启/关闭自动挂载，新增与拉取的技能自动软链接到所有已启用 Agent 目录。
- 跨机安全删除：删除托管技能新增必须勾选的二次确认弹窗，并通过远端墓碑防止在其他设备复活。
- 增强本机扫描：自动探测 Kiro、Cursor、Trae、Windsurf、Copilot、Factory、Gemini CLI、OpenCode 等主流 Agent 及 `~/.<tool>/skills` 通用目录；自动发现 Code Agent 直接放入 `~/.fast-skills/skills` 的新技能并提供一键快速托管。
- 界面全面升级：左侧菜单栏支持平滑收起/展开，重信息页面改为 Tab 分块，运行日志改版为仿 macOS Console 彩色分级视图。
- 接入 GitHub Releases 原生自动更新（Ed25519 签名校验 + 增量更新 + 一键重启升级）。
