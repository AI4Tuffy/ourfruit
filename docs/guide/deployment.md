# 源码部署与迁移指南

在开始构建之前，请先按 [开发环境准备](../dev/setup.md) 完成基础工具安装。

## 选择代码分支

克隆仓库后默认位于 `main` 分支（主开发分支）：

- 如需稳定版本，可切换到对应的发布分支（例如 `release/vX.Y`）或发布标签（例如 `vX.Y.Z`）。
- 如需拉取并验证某个 Pull Request（以 PR `#123456` 为例）：

```bash
git fetch origin pull/123456/head:pr-123456
```

## 生产构建与编译标签

构建脚本位于 [Makefile](../../Makefile)，常用 Go build tags 如下：

- `bindata`：将所有前端与内置静态资源打包进单个二进制文件（生产分发必须开启）。
- `pam`：启用 Linux PAM 认证支持，用于本地系统用户或 PAM 扩展认证。

构建单文件生产二进制：

```bash
TAGS="bindata" make build
```

## 修改编译期默认路径

ourfruit 默认以可执行文件所在目录作为工作目录（`AppWorkPath`），`CustomPath` 默认为工作目录下的 `custom/`，配置文件（`CustomConf`）默认为 `$(CustomPath)/conf/app.ini`。

若打包分发需要固定系统路径（例如 `/etc/ourfruit/app.ini` 与 `/var/lib/ourfruit`），可在执行 `make build` 时通过 `LDFLAGS` 注入：

```bash
LDFLAGS='-X "github.com/AI4Tuffy/ourfruit/modules/setting.CustomConf=/etc/ourfruit/app.ini" -X "github.com/AI4Tuffy/ourfruit/modules/setting.AppWorkPath=/var/lib/ourfruit"' TAGS="bindata" make build
```

常用可注入变量：

- `CustomConf`：`-X "github.com/AI4Tuffy/ourfruit/modules/setting.CustomConf=/etc/ourfruit/app.ini"`
- `AppWorkPath`：`-X "github.com/AI4Tuffy/ourfruit/modules/setting.AppWorkPath=/var/lib/ourfruit"`
- `CustomPath`：`-X "github.com/AI4Tuffy/ourfruit/modules/setting.CustomPath=/var/lib/ourfruit/custom"`
- 默认 PID 文件路径：`-X "github.com/AI4Tuffy/ourfruit/cmd.PIDFile=/run/ourfruit.pid"`

构建完成后可运行 `ourfruit help` 核对当前二进制生效的默认路径。

## 从已有实例迁移

启动 ourfruit 迁移原有 Gitea 实例前，请先停止旧服务并完整备份配置、数据库、仓库目录和对象存储。Linux 发行版二进制与 systemd 服务默认工作目录为 `/var/lib/ourfruit`，配置文件为 `/etc/ourfruit/app.ini`。原地升级可通过 `--config` 和 `--work-path` 指向现有目录，并保留原有密钥与存储路径；若移动了目录位置，请同步更新 `app.ini` 中的 `WORK_PATH` 及所有绝对路径。

迁移时需注意以下差异项：

- **SQLite 与仓库默认路径**：新实例在 `APP_DATA_PATH` 下默认使用 `ourfruit.db` 和 `ourfruit-repositories`；若新路径不存在但旧路径 `gitea.db` / `gitea-repositories` 存在，ourfruit 会自动沿用旧路径。显式配置的 `[database] PATH` 与 `[repository] ROOT` 优先级最高。
- **外部搜索索引**：若使用外部全文索引，请在 `[indexer]` 下显式设置 `ISSUE_INDEXER_NAME` 和 `REPO_INDEXER_NAME` 为原有索引名称。
- **对象存储**：若此前依赖默认桶名 `gitea`，请显式配置 `MINIO_BUCKET` 或 `AZURE_BLOB_CONTAINER`。
- **Docker 挂载目录**：
  - Root 镜像持久化路径为 `/var/lib/ourfruit`，旧版 `/data/gitea`、`/data/git`、`/data/ssh` 分别对应其下的 `app`、`git`、`ssh`（请同步调整配置中的绝对路径或提供兼容挂载）。
  - Rootless 镜像请将原有工作目录与配置卷分别挂载至 `/var/lib/ourfruit` 和 `/etc/ourfruit`。
- **环境变量前缀**：部署环境变量应改为 `OURFRUIT_` 前缀。迁移过渡期二进制仍兼容 `GITEA_WORK_DIR`、`GITEA_CUSTOM` 与 `GITEA__section__key`，当同时存在时以 `OURFRUIT_` 为准。
- **Git Hooks 与 SSH 密钥**：迁移后请在管理后台重新生成仓库 Git Hooks 与 `authorized_keys`，并保留原 SSH 主机密钥以维持指纹一致。
- **备份导出文件名**：新版 `dump` 归档中的数据库导出文件名为 `ourfruit-db.sql`，请更新依赖 `gitea-db.sql` 的恢复脚本。
- **登录 Cookie 兼容**：如需保留现有用户登录态，请显式配置 `[session] COOKIE_NAME` 与 `[security] COOKIE_REMEMBER_NAME` 为旧值。
- **版本更新检查**：更新检查任务需要在 `[cron.update_checker] HTTP_ENDPOINT` 中配置发布元数据 URL；若该项为空，即使 `ENABLED = true` 也会跳过检查。

## 交叉编译

ourfruit 直接使用 Go 工具链环境变量进行交叉编译，例如编译 Linux ARM64 版本：

```bash
GOOS=linux GOARCH=arm64 TAGS="bindata" make build
```

## Shell 自动补全

可通过二进制直接生成补全脚本（支持 `bash`、`fish`、`pwsh`、`zsh`）：

```sh
ourfruit completion <shell>
```

具体加载方式请执行 `ourfruit completion <shell> --help` 查看。

## 前端 Source Map 控制

构建时可通过环境变量 `ENABLE_SOURCEMAP` 控制前端 Source Map 的生成级别：

- `ENABLE_SOURCEMAP=true`：生成完整 Source Map（开发构建默认）
- `ENABLE_SOURCEMAP=reduced`：仅生成精简 Source Map（生产构建默认，节省体积）
- `ENABLE_SOURCEMAP=false`：不生成 Source Map
