# 测试指南

<!-- doc-summary: 后端/前端单元测试、集成测试（SQLite/PostgreSQL）、E2E 与迁移测试 -->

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

集成测试位于 `tests/integration/`，会在真实数据库上运行完整应用链路。通过 `OURFRUIT_TEST_DATABASE` 选择数据库后端；留空则默认使用 SQLite（无需外部服务）：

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

### 在 PostgreSQL 上运行

使用 Linux 本地文件存储时，先安装 PostgreSQL 服务端和客户端工具，再以普通用户执行 `make test-postgres`。该命令通过 `pg_config` 查找程序，使用临时目录和独立 Unix 套接字运行迁移与集成测试，结束后清理临时集群。

设置 `OURFRUIT_TEST_DATABASE=pgsql` 及对应的 `TEST_*` 连接环境变量即可。以下示例命令会启动临时容器（按 `Ctrl-C` 停止并自动删除）并执行测试。

自行指定 PostgreSQL 服务时务必使用可清空的测试数据库。默认使用 MinIO 提供对象存储，设置 `TEST_PGSQL_STORAGE=local` 可改用本地存储。

```bash
docker run -e "POSTGRES_DB=test" -e "POSTGRES_USER=postgres" -e "POSTGRES_PASSWORD=postgres" -p 127.0.0.1:5432:5432 --rm --name pgsql postgres:latest
docker run --rm -p 127.0.0.1:9000:9000 -e MINIO_ROOT_USER=123456 -e MINIO_ROOT_PASSWORD=12345678 --name minio bitnamilegacy/minio:2023.8.31
```

```bash
OURFRUIT_TEST_DATABASE=pgsql TEST_MINIO_ENDPOINT=localhost:9000 TEST_PGSQL_HOST=localhost:5432 TEST_PGSQL_DBNAME=ourfruit_test TEST_PGSQL_USERNAME=postgres TEST_PGSQL_PASSWORD=postgres make test-integration
```

## Git 测试夹具

`modules/git` 等单元测试使用的裸仓库打包在 `modules/git/tests/repos.tar.gz` 中，测试时通过 `test.GitTestReposDir()` 按需解压到系统临时目录。修改夹具时先解压归档，改完后重新打包（保留顶层 `repos/` 目录）并提交新的归档。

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
