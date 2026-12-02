# Fast Skills

面向多 Code Agent 开发者的原生桌面与 CLI 技能托管工具，统一托管 `~/.fast-skills/skills`、按分钟间隔双向同步个人 Git 仓库（最新修改优先），并自动软链接挂载到已启用的本机 Agent 目录。

## 技术栈与入口

- Go `1.27.3` + MyGo `v0.10.0`（原生 UI，无 WebView）
- 入口：`main.go`（桌面端）、`cmd/fast-skills/main.go`（CLI）；核心模块：`internal/core/`、`internal/desktop/`、`internal/cli/`

## 命令

- 检查与测试：`make check`（运行 `./scripts/go fmt ./...`、`./scripts/go vet ./...`、`./scripts/go test -race ./...`）
- 本地运行：`make dev`
- 本地构建：`make build`
- 签名发版上传草稿：`make release`（读取本地 `mygo-update.key` 或 `MYGO_UPDATER_PRIVATE_KEY` 并执行 `mygo build -upload`）
- 正式发布 Release：`gh release edit v<version> --repo KkomaJoyCoder/fast-skills-releases --draft=false`

改完代码后至少运行 `make check`，全部通过才算完成。

## 硬性边界

- 更新签名私钥 `mygo-update.key` 严禁提交到任何仓库，且不得随意更换 `mygo.json` 中的 `updates.publicKey`。原因：已安装客户端只接受对应私钥签名的更新包，私钥泄露会带来恶意更新风险，更换或丢失会导致已部署设备无法自动升级。（未校验）
- 私有源码仓库（GitHub `https://github.com/KkomaJoyCoder/fast-skills`）与公开安装包仓库（GitHub `https://github.com/KkomaJoyCoder/fast-skills-releases`）必须分离，严禁向发布库推送源码。原因：源码需保持私有，发布库公开仅用于让未配置 GitHub Token 的设备（如 Mac Mini）通过 `mygo.Updater` 直接拉取签名产物与增量更新。（人工）

## 工程约定

- 每次发布新版本必须先递增 `mygo.json` 的 `version`，在 `CHANGELOG.md` 顶部补充对应 `## <version>` 章节，并同步更新 `internal/desktop/updater.go` 中的 `fallbackAppVersion` 与 `internal/cli/cli.go` 的版本提示，再执行 `make release` 上传草稿并用 `gh release edit v<version> --repo KkomaJoyCoder/fast-skills-releases --draft=false` 正式发布。原因：`mygo build -upload` 强依赖 `mygo.json` 版本号与 `CHANGELOG.md` 生成签名 `update-*.json` 和 delta 增量包，且未取消 draft 的 Release 不会被客户端 `latest` 检查发现。（未校验）
- 发版前必须先通过 `make check`。原因：确保自动推送给所有设备的签名安装包不含竞态或编译/UI 回归。（人工）
