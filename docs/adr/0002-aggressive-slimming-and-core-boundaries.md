# 0002: 极限瘦身与核心能力边界

<!-- doc-summary: 确立纯论文平台与最小 Git 底座的保留红线（SSH/PG/Redis/S3/OAuth）及非核心 Gitea 子系统物理移除决策 -->

| 属性 | 内容 |
| --- | --- |
| 状态 | 已采纳 |
| 日期 | 2026-11-28 |

## 背景

在完成 [ADR 0001](0001-repository-simplification-and-paper-domain.md)（构建产物隔离、历史迁移压缩、部分认证裁剪、`paper` 领域收口及前端移除 jQuery/Fomantic JS）后，仓库仍保留 `4,022` 个跟踪文件、约 `49.3 万行` 代码与文本、`85 MB` 的编译二进制及 `22 MB` 的前端资源；而 `paper` 核心领域仅占约 `5,400` 行（`1.1%`）。大量企业级通用代码托管壳层、重型多引擎后端与前端展示库持续拖慢构建、测试与后续演进。因此需要为仓库确立「纯论文平台 + 最小 Git 底座」的极限瘦身边界。

## 决策

按 [深度瘦身与底座收口计划](../design/slimming-plan.md) 分六个阶段执行物理瘦身，并确立以下五项不可违背的架构边界：

1. **明确保留的核心底座与能力红线**：
   - **论文领域**：完整保留论文阅读、PDF 预览归档、不可变修订、引用与引用谱系、补充材料、锚点讨论、同仓 PR 成稿预览及 `ourfruit paper` CLI。
   - **Git 传输**：保留 HTTP(S) 与内置 SSH Server 及用户 SSH 密钥管理。
   - **数据与基础设施**：保留 **SQLite + PostgreSQL**、**本地存储 + S3（MinIO）**、**内存/LevelDB + Redis**。
   - **认证体系**：保留本地账号、**外部 OAuth 登录与 OAuth2 Provider** 及 Access Token。
2. **API 与文档界面大幅收敛**：物理移除 `templates/swagger/` 等 Swagger 静态文档与生成链，仅保留 `paper` 全部接口及 Auth / User / Repo / Org 最小核心接口，移除其余旧版 Gitea 兼容 API。
3. **非论文业务子系统物理移除**：分批删除 Git LFS、Webhook、GPG/X.509 提交签名验证（与 SSH 密钥拆离）、Incoming Email（IMAP）、AGit Flow、Automerge、RSS/Atom Feeds、Audit Log、Devtest、Turnstile、冗余 Markup、代码统计与冗余运维子命令；**先将 `paper_revision` 从 `repo_model.Release` 解耦后，再物理移除传统源码 Release 流程**。
4. **基础设施单栈/轻栈去重**：移除 MySQL、MSSQL、Azure Blob、Memcache、DBFS、Egress、Prometheus Metrics、`gtprof`/`pprof`、代码全文索引（`modules/indexer/code`）及 Bleve / Elasticsearch / Meilisearch，收口至轻量 DB 索引。
5. **前端重依赖与静态资源收敛**：卸载 `online-3d-viewer`、`asciinema-player`、`swagger-ui-dist`、`chart.js`、`material-icon-theme` 与冗余 CodeMirror 语言包；主题从 25 套收敛为 Ourfruit 3 套（`auto`/`light`/`dark`）；移除 `options/fileicon/` 并裁剪未引用 SVG 与零散测试夹具。

## 影响

- **正面收益**：预计将跟踪文件降至 `≤ 1,800`、总行数降至 `≤ 15 万行`（减重约 `70%`），大幅压缩编译产物体积、依赖树与集成测试负担，使代码结构与产品定位高度一致。
- **兼容性边界**：不再兼容通用 Gitea REST API v1 全集、Git LFS、Webhook、GPG 验签、MySQL/MSSQL、Azure Blob/Memcache 及外部全文搜索引擎。
- **执行约束**：任何涉及 Release 删除的工作必须排在 `paper_revision` 与 `release` 表解耦之后；拆分 `asymkey` 时严禁破坏 SSH 密钥与内置 SSH 服务。
