# 开发环境准备

<!-- doc-summary: Go、Node.js/pnpm、Make、Python/uv 安装与依赖获取 -->

本文列出从源码构建 ourfruit 所需的工具与源码获取方式。环境就绪后，请继续阅读 [日常开发工作流](workflow.md) 与 [测试指南](testing.md)，协作与提交规范见 [贡献指南](../../CONTRIBUTING.zh-cn.md)。

## 基础依赖

### Go

安装 [Go](https://go.dev/doc/install) 并配置 Go 环境变量。所需版本号以 [`go.mod`](../../go.mod) 声明为准；建议与 CI 保持一致，避免不同版本间 `gofmt` 格式差异。

> [!NOTE]
> 部分 `make` 目标会按需安装或编译 Go 工具（例如 `make watch-backend`）。请确保 `"$GOPATH"/bin` 已加入可执行路径 `PATH`，否则需要自行管理这些工具。

### Node.js 与 pnpm

安装 [Node.js](https://nodejs.org/en/download/) 以构建 JavaScript 与 CSS 资源。最低支持版本见 [`package.json`](../../package.json) 中的 `engines.node`（建议使用最新 LTS）。

安装 [pnpm](https://pnpm.io/)，版本见 [`package.json`](../../package.json) 的 `packageManager`。Make 会调用 pnpm 安装前端依赖。

### Make

ourfruit 使用 [GNU Make](https://www.gnu.org/software/make/) 驱动构建、检查与测试任务。Windows 用户可通过 [MSYS2](https://www.msys2.org/) 或 [Chocolatey](https://chocolatey.org/packages/make) 安装。

`make build`、`make release-cli` 和 `make test-e2e` 需要 `zip` 以及 `sha256sum` 或 `shasum` 来打包和校验客户端下载文件。

### Python 与 uv（可选）

模板检查与 YAML 检查依赖 Python 工具链，由 [uv](https://docs.astral.sh/uv/) 自动创建与管理环境（`uv sync`）。仅当需要在本地执行 `make lint-templates` 或 `make lint-yaml` 时才需安装 uv。

## 获取源码

ourfruit 源码仓库不公开。使用已获授权的 GitHub 账号登录，在仓库的 Code 菜单复制克隆地址，执行 `git clone <克隆地址> ourfruit`，再进入 `ourfruit` 目录。

有写权限时，在仓库内创建分支并发起 Pull Request。准备部署文件请参阅[从源码构建部署文件](deployment.md)。

## 安装项目依赖

多数构建和测试命令会自动拉取所需依赖。若想预先一次性装齐全部依赖，可执行 `make deps`，或按模块分别安装：

- `make deps-frontend`：安装前端依赖
- `make deps-backend`：安装后端 Go 依赖
- `make deps-tools`：安装代码检查与生成工具
- `make deps-py`：同步 Python 校验环境
