# 后端开发规范

<!-- doc-summary: Go 包分层与单向依赖、paper 领域包、事务与 XORM 注意事项、Git 调用、模板与 API v1 规范 -->

本文说明 ourfruit 后端的包结构、数据访问、模板与 API 设计规范。常规协作流程见 [贡献指南](../../CONTRIBUTING.md)，构建与测试见 [日常开发工作流](workflow.md) 和 [测试指南](testing.md)。

## 技术栈概览

后端使用 Go 编写，HTTP 路由基于 [chi](https://github.com/go-chi/chi)，数据库访问基于 [XORM](https://xorm.io/) ORM。编写后端代码前务必理解各层包之间的单向依赖规则。

## 包设计与分层

### 顶层包职责

- `build`：编译期辅助脚本与代码生成工具
- `cmd`：CLI 子命令入口（`web`、`serv`、`hook`、`doctor`、`paper` 及管理命令）
- `models`：数据结构与数据库读写操作（XORM），尽量减少外部依赖
  - `models/db`：核心数据库引擎、会话与事务封装
  - `models/fixtures`：测试使用的固定样本数据
- `modelmigration`：数据库 Schema 迁移脚本
- `modules`：低依赖的独立基础组件
  - `modules/setting`：配置读取与解析
  - `modules/git`：Git 命令行调用封装
- `routers`：HTTP 请求处理器，拆分为 `api`、`web`、`install`、`private`
- `services`：核心业务逻辑层，负责编排 `models` 与 `modules`
- `templates`：Go HTML 模板
- `public`：编译产出的前端静态资源
- `tests`：集成测试与 E2E 测试辅助代码

`paper` 论文协作领域包已纵向收口在对应层级下：`cmd/paper/`、`models/paper/`、`services/paper/`、`routers/web/paper/`、`routers/api/v1/paper/` 与 `templates/paper/`。

### 单向依赖原则

依赖关系严格单向流动：

```text
cmd → routers → services → models → modules
```

左侧的包可以导入右侧的包，严禁反向导入。

### 命名与导入别名

- 顶层目录使用复数形式：`services`、`models`、`routers`。
- 子包使用单数形式：`services/user`、`models/repo`。

不同层级出现同名子包时，使用蛇形命名别名区分：

```go
import user_service "github.com/AI4Tuffy/ourfruit/services/user"
```

### 数据库事务

需要原子回滚的一组操作应放在 `models/db/context.go` 提供的 `db.WithTx()`（或需要返回值时使用 `db.WithTx2()`）中执行。参与事务的函数应将 `context.Context` 作为第一个参数以便透传事务上下文。

PostgreSQL、MySQL 以及启用了 `READ_COMMITTED_SNAPSHOT` 的 MSSQL 在读操作时会读取最后已提交的行版本，因此读操作不会阻塞写操作。涉及「先读后写」的并发逻辑时，请使用条件 `UPDATE` 或显式加锁保护。

### XORM 使用注意事项

- **禁止无条件更新**：绝不能在没有显式 `WHERE` 条件的情况下调用 `x.Update(exemplar)`，否则会更新整张表的所有行。
- **部分表同步**：迁移中对部分字段同步必须使用 `SyncWithOptions(IgnoreDrop...)`，不要直接调用普通 `Sync`。
- **预设主键插入**：在指定 ID 插入记录时，MSSQL 需要开启 `SET IDENTITY_INSERT`，PostgreSQL 需要随后更新自增序列。
- **结构体条件的零值陷阱**：结构体查询条件会忽略零值字段（例如 `Get(&Reaction{IssueID: 1})` 也会匹配到评论表态）。零值有语义时请改用 `Where` 或 `builder`。
- **结构体更新的零值陷阱**：结构体更新同样会跳过零值字段，除非通过 `Cols` 或 `AllCols()` 指定（注意 `Cols` 会静默忽略不存在的列名）。除非调用 `NoAutoTime()`，否则 `updated` 列总是会自动写入。
- **软删除字段**：`xorm:"deleted"` 列会将 `0` 和 `NULL` 都视为未删除，手写 SQL 条件时需同时兼容两者。
- **索引同步与列属性**：每次启动时 `SyncAllTables` 会删除模型中未声明的索引，因此迁移新增的索引必须在模型 struct tag 中声明；对于非空约束或默认值变更，`SyncAllTables` 只会打警告，必须通过迁移脚本生效。
- **方言差异**：`ForUpdate` 仅在 MySQL 与 PostgreSQL 下有效；MSSQL 不支持在结构体条件中使用 `TEXT` 列，也不支持单次插入超过 1000 行。
- **分页稳定性**：所有分页查询都应附加唯一字段（如 `id`）作为次级排序键，确保结果顺序稳定。

### Git 调用规范

- 优先向下传递已打开的仓库对象，或使用 `git.RepositoryFromContextOrOpen`，避免重复打开仓库或反复拉起额外的 `git` 进程。
- 若调用方未自行处理 `git` 命令的标准错误输出，必须使用 `RunWithStderr`，确保错误信息能附带在返回的 error 与日志中。

## Go 依赖管理

Go 依赖通过 [Go Modules](https://go.dev/ref/mod) 管理。

功能或修复类的 PR 仅应在确实需要时修改 `go.mod` 和 `go.sum`；纯依赖升级应单独提交 PR。每次修改 `go.mod` 后必须运行 `make tidy`。并在 PR 描述中说明变更理由，确保引用的是可验证的上游提交。

## Go HTML 模板规范

ourfruit 使用 Go 内置 HTML 模板引擎（弱类型、动态求值）。为保证模板可维护性：

- 复杂逻辑与数据组装尽量在 Go 代码中完成，模板只负责渲染。
- 优先向模板传入强类型结构体，避免使用 `map` 传递上下文。
- 避免给非局部变量使用单个单词命名。
- 避免向子模板传入 `"root" $` 或 `"." .`，应仅传递子模板实际需要的字段。
- 在循环中显式声明变量名代替 `.` 访问数据，例如 `{{range $item := $.TargetItems}}{{$item.Name}}{{end}}`。
- 渲染逻辑过于复杂时，在 Go 侧实现专门的 render helper。

## API v1

API v1 使用 Swagger 文档化，整体设计遵循 [GitHub REST API](https://docs.github.com/en/rest) 风格。

### GitHub API 兼容性

- 若无充分理由，通用接口的端点路径与字段名应与 GitHub API 保持一致。
- ourfruit 独有的能力（如论文相关接口）可新增独立端点，或在避免与 GitHub 字段冲突的前提下补充字段。
- 无强理由不得删除已有字段或变更已有状态码语义；如确需破坏性调整，应在代码中留下注释留待未来规划的 v2 处理。

### 新增与维护 API 路由

- 在路由的 Swagger 注释中完整标注成功响应；通用错误响应统一使用引用 `#/responses/error` 的 `default` 响应。
- 所有 JSON 请求体必须定义为 `modules/structs/` 中的结构体，并在 [`routers/api/v1/swagger/options.go`](../../routers/api/v1/swagger/options.go) 注册。
- 所有 JSON 响应体必须定义为 `modules/structs/` 中的结构体，并按分类注册在 [`routers/api/v1/swagger/`](../../routers/api/v1/swagger) 下。

### HTTP 方法与状态码约定

- **GET**：查询对象，返回 **200 OK**。
- **POST**：创建对象（如用户、修订发布），返回 **201 Created** 及新建对象。
- **PUT**：关联或分配已有对象（如将用户加入团队），返回 **204 No Content**（无响应体）。
- **PATCH**：局部更新对象，返回 **200 OK** 及更新后对象。
- **DELETE**：删除对象，返回 **204 No Content**（无响应体）。

### API 路由设计要求

- 编辑类接口中，除定位目标对象必需的参数外，其余参数应全部为可选。
- 返回列表的接口必须支持分页参数（`page` 与 `limit`），并通过 `ctx.SetTotalCountHeader(...)` 设置 `X-Total-Count` 响应头。
