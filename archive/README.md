`legacy-node-0.1.0.tar.gz` 是迁移前 33 个源码、配置和测试文件的完整基线，SHA-256：`c72b46daccb194b8c630e50a9b31beecc08467d9157ba8413f6a29d32671c92e`。原版本 `npm test` 为 37/37 通过。

如需对照，请解压到新的临时目录，不覆盖当前 Go 项目。依赖与构建产物不在源码归档中；原工作区中的这些文件暂存于 `.artifacts/legacy-node-retired`，不参与现有构建。
