# 开发环境准备

<!-- doc-summary: Go、Node.js/pnpm、Make、Python/uv、Git LFS 安装与依赖获取 -->

本文列出从源码构建 ourfruit 所需的工具与源码获取方式。环境就绪后，请继续阅读 [日常开发工作流](workflow.md) 与 [测试指南](testing.md)，协作与提交规范见 [贡献指南](../../CONTRIBUTING.md)。

## 基础依赖

### Go

安装 [Go](https://go.dev/doc/install) 并配置 Go 环境变量。所需版本号以 [`go.mod`](../../go.mod) 声明为准；建议与 CI 保持一致，避免不同版本间 `gofmt` 格式差异。

> [!NOTE]
> 部分 `make` 目标会按需安装或编译 Go 工具（例如 `make watch-backend`）。请确保 `"$GOPATH"/bin` 已加入可执行路径 `PATH`，否则需要自行管理这些工具。

### Node.js 与 pnpm

安装 [Node.js](https://nodejs.org/en/download/) 以构建 JavaScript 与 CSS 资源。最低支持版本见 [`package.json`](../../package.json) 中的 `engines.node`（建议使用最新 LTS）。

前端依赖通过 [pnpm](https://pnpm.io/) 管理。直接运行 `make` 目标时会自动调用 pnpm；仅当你需要手动执行 `pnpm` 命令时才需单独安装。

### Make

ourfruit 使用 [GNU Make](https://www.gnu.org/software/make/) 驱动构建、检查与测试任务。Windows 用户可通过 [MSYS2](https://www.msys2.org/) 或 [Chocolatey](https://chocolatey.org/packages/make) 安装。

### Python 与 uv（可选）

模板检查与 YAML 检查依赖 Python 工具链，由 [uv](https://docs.astral.sh/uv/) 自动创建与管理环境（`uv sync`）。仅当需要在本地执行 `make lint-templates` 或 `make lint-yaml` 时才需安装 uv。

### Git LFS

运行集成测试需要提前安装 [Git LFS](https://git-lfs.com/)。

## 获取源码

克隆主仓库：

```bash
git clone https://github.com/AI4Tuffy/ourfruit ourfruit
```

如需参与贡献，请先在 GitHub 上 [Fork 仓库](https://github.com/AI4Tuffy/ourfruit)，再将你的 Fork 添加为远程分支以便推送分支和发起 Pull Request。具体操作可参考 GitHub 文档 [Working with forks](https://docs.github.com/en/pull-requests/collaborating-with-pull-requests/working-with-forks)。

## 安装项目依赖

多数构建和测试命令会自动拉取所需依赖。若想预先一次性装齐全部依赖，可执行 `make deps`，或按模块分别安装：

- `make deps-frontend`：安装前端依赖
- `make deps-backend`：安装后端 Go 依赖
- `make deps-tools`：安装代码检查与生成工具
- `make deps-py`：同步 Python 校验环境
