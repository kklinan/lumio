# Lumio 仓库开发规范

## 修改源代码后必须立即编译打包

- 在本仓库中，**每次修改源代码（包括 Go 代码、`locales/*.json`、`mygo.json` 或资源文件）后，必须执行编译打包**，不能只跑单测或只做静态检查就结束。
- 默认构建命令：
  ```bash
  go tool mygo build -platform darwin/universal,windows/amd64,linux/amd64,linux/arm64
  ```
- 如果改动涉及 `locales/*.json`，需先运行 `go tool mygo i18n check && go tool mygo generate`，再运行测试与上述编译打包命令。
