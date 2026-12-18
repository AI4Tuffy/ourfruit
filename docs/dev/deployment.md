# 从源码构建部署文件

<!-- doc-summary: 为部署准备 ourfruit、systemd 服务文件和独立 ourfruit CLI，设置编译路径、目标平台与 Source Map -->

按[开发环境准备](setup.md)取得私有仓库的访问权限并安装依赖。生产构建请选用[发布分支或标签](release.md)，在仓库根目录执行 `make build`。

## Linux 服务器安装包

在 Linux 上使用干净的发布分支或标签运行 `make release-server`。该命令在临时副本中执行一致性检查、静态检查、文档校验、生产构建和 Go 源码与二进制安全检查。打包前请按[发版清单](release.md#发布前检查清单)完成测试。

从 `dist/release/` 交付 `ourfruit-linux-<架构>-<源码树摘要>.tar.gz` 和对应的 `.sha256` 文件，并通过独立渠道核对摘要。默认使用构建机架构，可用 `GOARCH=arm64 make release-server` 指定架构。保留原包供[安装与恢复](../guide/linux.md)使用。

## 交付文件

- 将 `bin/ourfruit` 交给部署人员。`make build` 和 `make release-server` 会将模板、翻译、前端资源、中英文指南和六个 CLI 下载包一并嵌入程序。
- 使用 systemd 时一并提供 [ourfruit.service](../../contrib/service/systemd/ourfruit.service)。安装步骤与升级注意事项见[部署与迁移](../guide/deployment.md)。

## 发布 ourfruit CLI

运行 `make release-cli` 为 Linux、macOS 和 Windows 构建 x64、ARM64 两种架构的 ZIP 文件。`dist/cli/SHA256SUMS` 列出本次构建的文件和摘要。`make build` 包含上述步骤。若已单独打包，运行 `make backend` 将这些文件嵌入服务端。仅编译当前系统的客户端可用 `go build -o bin/cli/ourfruit ./cmd/ourfruit`。

在 `/-/cli` 验证[客户端下载和命令](../guide/paper-cli.md)，检查 `/api/v1/cli/releases/latest` 的版本号与摘要。未生成下载包的开发构建仅显示使用说明。服务端与客户端都叫 `ourfruit`，请分目录存放。

## 修改编译期默认路径

ourfruit 默认以可执行文件所在目录作为工作目录（`AppWorkPath`），`CustomPath` 默认为工作目录下的 `custom/`，配置文件（`CustomConf`）默认为 `$(CustomPath)/conf/app.ini`。

若打包分发需要固定系统路径（例如 `/etc/ourfruit/app.ini` 与 `/var/lib/ourfruit`），可在执行 `make build` 时通过 `LDFLAGS` 注入：

```bash
LDFLAGS='-X "github.com/AI4Tuffy/ourfruit/modules/setting.CustomConf=/etc/ourfruit/app.ini" -X "github.com/AI4Tuffy/ourfruit/modules/setting.AppWorkPath=/var/lib/ourfruit"' make build
```

常用可注入变量：

- `CustomConf`：`-X "github.com/AI4Tuffy/ourfruit/modules/setting.CustomConf=/etc/ourfruit/app.ini"`
- `AppWorkPath`：`-X "github.com/AI4Tuffy/ourfruit/modules/setting.AppWorkPath=/var/lib/ourfruit"`
- `CustomPath`：`-X "github.com/AI4Tuffy/ourfruit/modules/setting.CustomPath=/var/lib/ourfruit/custom"`
- 默认 PID 文件路径：`-X "github.com/AI4Tuffy/ourfruit/cmd.PIDFile=/run/ourfruit.pid"`

构建完成后可运行 `ourfruit help` 核对当前二进制生效的默认路径。

## 交叉编译

ourfruit 直接使用 Go 工具链环境变量进行交叉编译，例如编译 Linux ARM64 版本：

```bash
GOOS=linux GOARCH=arm64 make build
```

## 前端 Source Map 控制

构建时可通过环境变量 `ENABLE_SOURCEMAP` 控制前端 Source Map 的生成级别：

- `ENABLE_SOURCEMAP=true`：生成完整 Source Map（开发构建默认）
- `ENABLE_SOURCEMAP=reduced`：仅为主入口 `index.js` 生成 Source Map，便于排查线上前端错误
- `ENABLE_SOURCEMAP=false`：不生成 Source Map（生产构建默认，减小前端产物与二进制体积）
