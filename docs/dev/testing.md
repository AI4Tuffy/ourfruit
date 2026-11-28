# 测试指南

<!-- doc-summary: 后端/前端单元测试、集成测试（SQLite/MySQL/PostgreSQL/MSSQL）、E2E 与迁移测试 -->

ourfruit 包含四类自动化测试：单元测试（后端/前端）、集成测试、端到端（E2E）测试和迁移测试。本地运行默认使用 SQLite，无需启动外部数据库即可开始。

环境准备见 [开发环境准备](setup.md)，构建流程见 [日常开发工作流](workflow.md)。

## 单元测试

后端单元测试位于对应源码同级的 `*_test.go` 文件中。设置 `OURFRUIT_TEST_LOG_SQL=1` 可打印测试期间执行的全部 SQL 语句。

```bash
make test-backend
```

运行单个后端测试，可直接使用 `go test` 或 Makefile 的 `#` 选择器：

```bash
go test -run '^TestName$' ./modulepath/
make test-backend#TestName
```

前端单元测试使用 [Vitest](https://vitest.dev/) 浏览器模式运行：

```bash
make test-frontend
# 运行单个文件：
pnpm exec vitest <path-filter>
```

## 集成测试

集成测试位于 `tests/integration/`，会在真实数据库上运行完整应用链路，且依赖 [Git LFS](https://git-lfs.com/)。通过 `OURFRUIT_TEST_DATABASE` 选择数据库后端；留空则默认使用 SQLite（无需外部服务）：

```bash
make test-integration
```

使用 `#` 选择器运行单个集成测试：

```bash
make test-integration#TestName
```

每次运行都会在系统临时目录（`os.TempDir()`）下创建独立工作目录并分配随机端口，静态 Git 测试夹具从归档 `tests/gitea-repositories-meta.tar.gz` 按需解压到该临时目录，因此 SQLite 测试支持并发执行；运行其他数据库时仍会共享数据库实例与对象存储。测试结束后工作目录默认自动清理，如需保留现场可设置 `OURFRUIT_TEST_KEEP_WORKDIR=1`。

若遇到数据库版本不匹配或 SSH 推送失败等问题，可先尝试清理并重新构建：

```bash
make clean build
```

### 在其他数据库上运行

设置 `OURFRUIT_TEST_DATABASE` 及对应的 `TEST_*` 连接环境变量即可。以下示例命令会启动临时容器（按 `Ctrl-C` 停止并自动删除）并执行测试。

#### MySQL

```bash
docker run -e "MYSQL_DATABASE=test" -e "MYSQL_ALLOW_EMPTY_PASSWORD=yes" -p 3306:3306 --rm --name mysql mysql:latest
```

```bash
OURFRUIT_TEST_DATABASE=mysql TEST_MYSQL_HOST=localhost:3306 TEST_MYSQL_DBNAME=test TEST_MYSQL_USERNAME=root TEST_MYSQL_PASSWORD='' make test-integration
```

#### PostgreSQL

PostgreSQL 集成测试同时需要一个 MinIO 容器提供对象存储：

```bash
docker run -e "POSTGRES_DB=test" -e "POSTGRES_USER=postgres" -e "POSTGRES_PASSWORD=postgres" -p 5432:5432 --rm --name pgsql postgres:latest
docker run --rm -p 9000:9000 -e MINIO_ROOT_USER=123456 -e MINIO_ROOT_PASSWORD=12345678 --name minio bitnamilegacy/minio:2023.8.31
```

```bash
OURFRUIT_TEST_DATABASE=pgsql TEST_MINIO_ENDPOINT=localhost:9000 TEST_PGSQL_HOST=localhost:5432 TEST_PGSQL_DBNAME=postgres TEST_PGSQL_USERNAME=postgres TEST_PGSQL_PASSWORD=postgres make test-integration
```

#### MSSQL

```bash
docker run -e "ACCEPT_EULA=Y" -e "MSSQL_PID=Standard" -e "SA_PASSWORD=MwantsaSecurePassword1" -p 1433:1433 --rm --name mssql microsoft/mssql-server-linux:latest
```

```bash
OURFRUIT_TEST_DATABASE=mssql TEST_MSSQL_HOST=localhost:1433 TEST_MSSQL_DBNAME=gitea_test TEST_MSSQL_USERNAME=sa TEST_MSSQL_PASSWORD=MwantsaSecurePassword1 make test-integration
```

## 录制的 API 响应数据

仓库迁移相关的单元测试与集成测试会回放 `_mock_data/` 下保存的 API 响应以支持离线运行。配置测试读取的环境变量（通常是 API 凭据）后，测试会改为请求真实接口并录制响应。如需重新录制，删除对应测试的 `_mock_data` 目录，带上凭据变量运行测试并更新断言即可。

## 端到端（E2E）测试

E2E 测试使用 [Playwright](https://playwright.dev/) 驱动运行中的 ourfruit 实例：

```bash
make test-e2e
```

通过 `OURFRUIT_TEST_E2E_FLAGS` 运行单个测试文件或透传 Playwright 参数：

```bash
OURFRUIT_TEST_E2E_FLAGS='<filepath>' make test-e2e
```

常用环境变量：

| 变量 | 说明 |
| --- | --- |
| `OURFRUIT_TEST_E2E_DEBUG` | 设置后在控制台输出 ourfruit 服务端日志 |
| `OURFRUIT_TEST_E2E_FLAGS` | 传递给 Playwright 的额外参数（例如 `--ui`） |
| `OURFRUIT_TEST_E2E_TIMEOUT_FACTOR` | 超时倍率（CI 默认 `4`，本地默认 `1`） |

## 迁移测试

修改 `models/` 中的数据库持久化结构体后，若需变更表结构请在 `modelmigration/` 中补充迁移逻辑（历史 Gitea 迁移已合并收敛至 `modelmigration/v1/`）。运行迁移测试：

```bash
make test-migration
```
