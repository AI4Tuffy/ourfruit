# 0001: 仓库裁剪、构件隔离与 paper 领域收口

<!-- doc-summary: 记录仓库构建产物隔离、历史迁移压缩、认证/模块裁剪与 paper 领域收口决策 -->

| 属性 | 内容 |
| --- | --- |
| 状态 | 已采纳 |
| 日期 | 2026-11-28 |

## 背景

ourfruit 基于 Gitea 衍生，早期继承了大量仅面向通用代码托管与多发行版历史升级路径的代码、迁移脚本、测试夹具和前端运行时依赖，给日常构建、测试隔离和论文协作核心演进带来明显负担。同时，论文协作相关逻辑最初分散在 `repo`、`issue` 与通用模板目录中，不利于独立维护。

## 决策

1. **构建与运行时产物隔离**：编译输出二进制统一落盘到 `bin/ourfruit`，开发期运行与监听临时目录收口到 `.local/`；集成测试默认在系统临时目录（`os.TempDir()`）中创建隔离工作区并自动清理，仅在设置 `OURFRUIT_TEST_KEEP_WORKDIR=1` 时保留。
2. **数据库与配置历史裁剪**：不再保留从旧版 Gitea 逐版本升级的路径，将历史迁移压缩收敛至 `modelmigration/v1/`；本地化语言保留 `en-US` 与 `zh-CN`；系统服务脚本保留 `systemd` 与 Docker 相关配置。
3. **非目标能力与静态夹具清理**：物理移除 LDAP / PAM / SSPI / SMTP Auth、外部第三方验证码（仅保留内置图片验证码）、ActivityPub 与版本更新检查器（`updatechecker`）；静态 Git 测试夹具打包为 `tests/gitea-repositories-meta.tar.gz` 按需解压使用。
4. **`paper` 领域纵向收口**：论文协作相关模型、服务、Web/API 路由、模板与 CLI 入口统一归口至 `models/paper/`、`services/paper/`、`routers/web/paper/`、`routers/api/v1/paper/`、`templates/paper/` 与 `cmd/paper/`。
5. **前端运行时收口**：页面交互统一由 Go HTML 模板、Tailwind CSS、Vue 3 与原生 TypeScript 模块承载，移除 jQuery 与 Fomantic-UI JS 运行时，以渐进方式维持服务端渲染主架构。

## 影响

- 代码体积、仓库文件数与测试工作目录污染显著降低，论文业务边界清晰可读。
- 不再支持直接从旧版 Gitea 跨历史大版本自动升级数据库（已有实例迁移需按[迁移说明](../guide/deployment.md#从已有实例迁移)进行）。
- 后续前端交互扩展与新组件需遵循原生 TypeScript 模块及 Vue 3 规范，不得重新引入 jQuery 或 Fomantic-UI JS。
