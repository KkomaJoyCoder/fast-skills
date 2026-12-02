<div align="center">

<img src="resources/icon.png" width="96" height="96" alt="Fast Skills Icon" />

# Fast Skills

**一份技能，连接所有 Code Agent · 多机自动托管与同步**

*Native desktop & CLI skill manager for AI coding agents — built with Go & MyGo (zero Electron / WebView).*

[![License: MIT](https://img.shields.io/badge/License-MIT-ABEE68.svg?style=flat-square)](LICENSE)
[![Release](https://img.shields.io/github/v/release/KkomaJoyCoder/fast-skills?style=flat-square&color=60a5fa)](https://github.com/KkomaJoyCoder/fast-skills/releases)
[![Go](https://img.shields.io/badge/Go-1.27+-00ADD8?style=flat-square&logo=go&logoColor=white)](go.mod)
[![Platform](https://img.shields.io/badge/Platform-macOS%20%7C%20Windows%20%7C%20Linux-8b5cf6?style=flat-square)](https://github.com/KkomaJoyCoder/fast-skills/releases)

[快速安装](#-快速安装) · [核心特性](#-核心特性) · [架构原理](#-托管与同步原理) · [支持的 Agent](#-支持的-code-agent) · [CLI 命令](#-cli-使用) · [本地开发](#-本地开发)

</div>

---

## 为什么做 Fast Skills？

当你同时使用 **Claude Code**、**Codex**、**Antigravity**、**Qoder**、**Kiro**、**Cursor** 等多个 AI Coding Agent，并且在公司电脑、Mac Mini、个人笔记本之间切换开发时，很快会遇到这些痛点：

- 同一个 `SKILL.md` 在 5、6 个 Agent 目录里散落着不同时期的副本，改一处忘五处；
- 换一台电脑工作，又要手动到处拷贝技能、重新配置软链接；
- 某次被 Agent 自己往目录里新放了一个技能，结果其他 Agent 读不到、也没同步到云端仓库。

**Fast Skills** 用一个轻量、纯原生的桌面应用 + CLI 彻底解决这些问题：**一份本地真源 + 个人私有 Git 仓库多机最新胜出同步 + 自动软链接挂载到所有已启用 Agent**。

---

## ✨ 核心特性

| 能力 | 说明 |
| :--- | :--- |
| **统一托管真源** | 所有托管技能集中存放于 `~/.fast-skills/skills/`，无论来自本机目录、GitHub / Gitea / GitLab、还是 `npx skills` / Code Agent 自动写入，统一纳管。 |
| **多机最新胜出同步（LWW）** | 绑定你自己的 GitHub / GitLab / Gitea 私有仓库，按分钟间隔后台自动双向同步；按**真实文件修改时间**判定，最新上传、最旧自动备份后下载最新。 |
| **Agent 自动挂载与精准探测** | 严格基于真实已安装的 CLI 与 `.app` 探测本机 Agent（拒绝残留空目录误报）；支持按 Agent 勾选「自动挂载」，新增/拉取技能自动软链接到位。 |
| **自动发现新技能** | 自动扫描 Code Agent 直接写入 `~/.fast-skills/skills/` 的未纳管技能，在技能库顶部一键完成纳管、全 Agent 挂载与仓库推送。 |
| **跨机安全删除** | 删除托管技能采用**必须勾选的二次确认弹窗**，本地与远端设备删除前均自动留存可恢复备份，通过远端墓碑防止旧机器复活已删技能。 |
| **原生极速桌面 + Console 日志** | 基于 Go + MyGo 原生渲染，内存占用仅 ~20 MB；左侧菜单支持平滑收起/展开，重信息页 Tab 分块，内置仿 macOS Console 彩色分级日志视图。 |
| **安全增量自动更新** | 接入 GitHub Releases 原生自动更新，支持 Ed25519 签名校验与 bsdiff 增量包，一键下载重启升级。 |

---

## 🔄 托管与同步原理

```text
               个人私有 Git 仓库 (GitHub / GitLab / Gitea)
                                  ▲  ▼
             启动即同步 · 每 N 分钟定时同步 · 最新修改优先 (LWW)
                （覆盖/删除前自动备份 · 跨机墓碑防复活）
                                  ▲  ▼
                  本机唯一托管真源 ~/.fast-skills/skills/
                                  │
                     自动软链接挂载（按 Agent 开关控制）
        ┌──────────────┬──────────┴──────────┬──────────────┐
        ▼              ▼                     ▼              ▼
 ~/.claude/skills  ~/.agents/skills  ~/.gemini/config/skills  ~/.kiro/skills ...
```

- 在任意一个 Agent 或编辑器里修改托管技能，改的都是 `~/.fast-skills/skills/` 里的同一份实体文件，**所有 Agent 即时生效**，并在下一个同步周期自动推送到你的私有仓库。
- 未配置远端仓库时，同样支持完整的纯本地统一托管与多 Agent 自动挂载。

---

## 🤖 支持的 Code Agent

内置精准探测以下主流工具（同时支持手动添加任意自定义 Agent 目录）：

| Agent | 默认技能目录 | 探测方式 |
| :--- | :--- | :--- |
| **Claude Code** | `~/.claude/skills` | `claude` CLI / `Claude.app` |
| **Codex / .agents** | `~/.agents/skills`、`~/.codex/skills` | `codex` CLI / `Codex.app` |
| **Antigravity 客户端 & CLI** | `~/.gemini/config/skills`、`~/.gemini/antigravity-cli/skills` | `Antigravity.app` / `agy` CLI |
| **Qoder** | `~/.qoder/skills` | `Qoder.app` / `qoder` CLI |
| **Kiro** | `~/.kiro/skills` | `kiro-cli` / `kiro` / `Kiro.app` |
| **Cursor** | `~/.cursor/skills` | `cursor` CLI / `Cursor.app` |
| **Trae / Windsurf** | `~/.trae/skills`、`~/.windsurf/skills` | 对应 CLI / `.app` |
| **Gemini CLI / OpenCode / Copilot / Factory / Goose / Amp** | 各自标准 `skills/` 目录 | 对应 CLI 二进制 |

> **安全边界**：未由 Fast Skills 托管的原有技能不会被擅自改动；接管同名旧目录或同步覆盖旧版本前，都会自动保存可一键还原的备份。

---

## 📦 快速安装

### macOS（Apple Silicon）

直接从 [**GitHub Releases**](https://github.com/KkomaJoyCoder/fast-skills/releases/latest) 下载最新的 `.dmg` 安装包，或通过一行命令安装到 `/Applications`：

```sh
curl -fsSL https://github.com/KkomaJoyCoder/fast-skills/releases/latest/download/install.sh | sh
```

安装完成后打开 `Fast Skills.app`：
1. 在 **「托管同步」** 绑定你的个人私有 Git 仓库（支持 SSH、Access Token 钥匙串、本机 Git HTTPS 凭据）；
2. 在 **「Agents」** 勾选需要自动挂载的本机 Agent；
3. 点击 **「查找已有」** 合并本机分散副本，或 **「添加技能」** 粘贴本地目录 / GitHub URL / `npx skills` 命令即可开始托管。

---

## ⌨️ CLI 使用

桌面端与 CLI 共用同一套 Go 核心与操作系统文件锁（`~/.fast-skills/.lock`），可随时混合使用：

```sh
# 查看当前托管状态与未纳管技能（支持 --json）
fast-skills list --json

# 扫描本机真实已安装的 Code Agent
fast-skills agent scan

# 一键执行多机双向同步 + Agent 自动挂载巡检
fast-skills sync

# 快速托管 Code Agent 放入 ~/.fast-skills/skills 的新技能
fast-skills host

# 前台/守护定时同步（默认按配置间隔运行）
fast-skills watch --interval 5

# 手动管理来源、安装与备份恢复
fast-skills source add <本地目录或Git地址>
fast-skills install <技能ID> --agent claude,kiro --adopt
fast-skills backup list
fast-skills backup restore <备份ID>
```

---

## 🛠 本地开发

环境要求：Git、**Go 1.27.3+**（项目内置 `scripts/bootstrap-go.py`，无需修改系统 Go）。

```sh
python3 scripts/bootstrap-go.py  # 可选：拉取隔离 Go SDK 至 .tools/go
make dev                         # 启动原生桌面窗口
make check                       # 运行 go fmt / go vet / go test -race ./...
make build                       # 编译本机 CLI 与桌面安装包
make cross-build                 # 交叉构建 macOS / Windows / Linux 产物
make release                     # 签名打包并上传草稿 Release 至 GitHub
```

### 目录结构

```text
.
├── main.go                 # 桌面应用入口
├── cmd/fast-skills/        # CLI 入口
├── internal/
│   ├── core/               # 托管状态机、LWW 多机同步、Agent 探测与软链管理、日志
│   ├── desktop/            # MyGo 原生 UI、Console 日志视图、自动更新器
│   ├── cli/                # 命令行子命令实现
│   └── branding/           # 图标与内嵌资源
├── mygo.json               # MyGo 打包与自动更新配置
├── CHANGELOG.md            # 版本变更日志
└── AGENTS.md               # 面向 AI Code Agent 的项目工程约束
```

---

## 📄 开源协议

本项目基于 [MIT License](LICENSE) 开源。
