# 日常开发工作流

<!-- doc-summary: 构建、热监听、代码与文档检查、SVG/Swagger 生成、配置项、数据库迁移与 IDE 配置 -->

本文说明如何从源码构建 ourfruit 以及日常开发中的常用流程。前置工具安装见 [开发环境准备](setup.md)，测试说明见 [测试指南](testing.md)，提交流程见 [贡献指南](../../CONTRIBUTING.md)。

各方向专项规范：

- [后端开发规范](backend.md)
- [前端开发规范](frontend.md)
- [代码重构规范](refactoring.md)

## 本地构建

在本地开发环境中执行：

```bash
make build
```

本地开发无需额外 build tags（默认已内置 SQLite 支持）。`build` 目标会依次执行 `frontend` 与 `backend`。`bindata` 标签用于把前端资源内嵌进单一二进制文件，仅在打包生产版本时使用（详见 [源码部署与迁移指南](../guide/deployment.md)），日常开发请勿开启。

运行 `make help` 可列出所有可用的 Makefile 目标。

## 热监听与自动重编

源码改动后自动重新构建：

```bash
# 同时监听前后端
make watch

# 仅监听前端（启动 Vite 开发服务器）
make watch-frontend

# 仅监听后端（Go）
make watch-backend
```

监听全部后端文件在 macOS 或 Linux 上可能触及默认文件句柄上限，可在当前终端执行 `ulimit -n 12288`（或写入 Shell 启动配置以持久化）。

## 格式化与静态检查

提交检查前先格式化代码：

```bash
make fmt
```

随后运行静态检查：

```bash
# 全量检查
make lint

# 或按前后端分别检查
make lint-backend
make lint-frontend
```

部分检查支持自动修复，可执行 `make lint-fix`（或 `make lint-backend-fix` / `make lint-frontend-fix`）。运行综合一致性检查请使用 `make checks`。

修改或新增 `docs/` 与根目录 Markdown 文档后，请运行文档工程校验与索引更新（约定见 [文档工程规范](../CONVENTIONS.md)）：

```bash
# 重新生成 docs/README.md 导航索引
make docs-index

# 检查全部 Markdown 格式、内部相对路径与标题锚点、以及索引同步状态
make docs-check

# 仅执行 Markdown 格式检查
make lint-md
```

## 构建与新增 SVG 图标

自定义图标源码位于 `web_src/svg/`。新增或修改图标后执行：

```bash
make svg
```

该命令会将图标源码编译输出至 `public/assets/img/svg/`。

## 更新 API 与 Swagger 文档

新增或修改 REST API 路由时，**必须**同步更新基于 [go-swagger](https://goswagger.io/) 注释生成的 [Swagger](https://swagger.io/docs/specification/2-0/what-is-swagger/) 规范。路由、请求/响应结构体与 Swagger 注册方式详见 [后端开发规范](backend.md#api-v1)。

修改接口后请重新生成并校验规范，再将更新后的 JSON 一并提交：

```bash
make generate-swagger
make swagger-validate
```

检查已提交的 Swagger 规范是否与代码保持同步：

```bash
make swagger-check
```

## 新增配置项

新增系统配置项时，除修改 `modules/setting/` 下的读取逻辑外，还必须同步更新 [`custom/conf/app.example.ini`](../../custom/conf/app.example.ini)，并在其中补充清晰的注释说明默认值与用途。

## 数据库迁移

能通过兼容方式解决时应尽量避免破坏性迁移。若必须在 `models/` 中对持久化数据库结构体做不兼容变更，请在 `modelmigration/` 中新增对应迁移脚本，并按 [测试指南](testing.md#迁移测试) 验证迁移测试。

## 测试

单元测试、集成测试、E2E 测试与迁移测试命令详见 [测试指南](testing.md)。

## IDE 配置

### Visual Studio Code

项目在 [`contrib/development/vscode`](../../contrib/development/vscode) 提供了 `launch.json` 与 `tasks.json` 示例配置，使用说明见 [`contrib/development/README.md`](../../contrib/development/README.md)。

### GoLand

在 `/main.go` 的 `func main()` 旁点击 `Run Application` 即可启动可调试的 ourfruit 实例。

注意必须在 `Run/Debug Configuration` 中将 `Output Directory` 设为 ourfruit 项目根目录（即包含 `main.go` 与 `go.mod` 的目录）；否则 GoLand 会使用临时目录作为工作目录，导致开发模式无法加载模板等动态资源。

## 提交更改

推送分支并在 GitHub 发起 Pull Request，具体格式、截图与评审要求见 [贡献指南](../../CONTRIBUTING.md)。
