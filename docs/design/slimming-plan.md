# ourfruit 深度瘦身与底座收口计划

<!-- doc-summary: 基于当前论文平台状态的极限瘦身路线图：保留边界、分批裁剪清单、依赖解耦与验收标准 -->

**演进路线 · 2026-11-28** · 关联文档：[架构问题与改进安排](improvement-plan.md) · [页面架构与层级设计](pages.md) · [代码重构规范](../dev/refactoring.md) · [ADR 0001](../adr/0001-repository-simplification-and-paper-domain.md) · [ADR 0002](../adr/0002-aggressive-slimming-and-core-boundaries.md)

## 1. 背景与体量基线（2026-11-28）

在完成 [ADR 0001](../adr/0001-repository-simplification-and-paper-domain.md)（构建产物隔离、历史迁移压缩、移除 LDAP/PAM/ActivityPub、`paper` 领域收口及前端移除 jQuery/Fomantic JS）与前四批非论文 Gitea 模块清理后，仓库已具备清晰的论文核心边界，但整体代码与依赖体量依然过度继承了通用代码托管平台的企业级壳层。

以当前仓库为基准盘点：

| 指标 | 当前基线 | 说明 |
| --- | --- | --- |
| Git 跟踪文件数 | `4,022` | 含 Go、TS/CSS/Vue、模板、静态资源与遗留测试 |
| 文本总行数 | 约 `49.3 万行` | Go `33.2 万` / JSON `7.9 万` / TS+CSS+Vue `4.2 万` / 模板 `2.1 万` |
| 编译后二进制（`bin/ourfruit`） | `85 MB` | 打包了多 DB 驱动、多搜索引擎与全量遗留后端 |
| 构建后前端资源（`public/assets`） | `22 MB` | 含重型第三方前端库、25 套主题与未裁剪图标（`node_modules` `662 MB`） |
| `paper` 核心领域代码 | `41` 文件 / 约 `5,400` 行 | 仅占总行数的 `1.1%`（`models/paper/`、`services/paper/`、`routers/*/paper/`、`templates/paper/`、`cmd/paper/`） |

本计划面向「**纯论文平台 + 最小 Git 底座**」的目标，在严格保护已确认的核心能力前提下，分 6 个阶段将全库体量缩减 65%–70%+。

---

## 2. 目标边界：保留红线与物理移除范围

一切裁剪动作必须以 [ADR 0002](../adr/0002-aggressive-slimming-and-core-boundaries.md) 确立的边界为准则，不以界面隐藏替代物理删除。

### 明确保留的核心能力

- **论文核心业务链路**：阅读页、PDF 预览与归档、不可变修订快照、引用与引用谱系、补充材料、锚点讨论、同仓 PR 成稿预览、个人工作台、发现页、用户/组织主页、站点管理及 `ourfruit paper` CLI。
- **Git 传输协议**：同时保留 **HTTP(S) 与 SSH**（保留内置 SSH Server 与用户 SSH 密钥管理）。
- **数据库**：保留 **SQLite 与 PostgreSQL** 并存。
- **存储、缓存与队列**：保留 **本地文件系统 + S3（MinIO）**，**内存/LevelDB + Redis**。
- **认证与授权体系**：保留 **本地账号 + 外部 OAuth 登录（GitHub/Google 等）+ OAuth2 Provider + Access Token**。
- **REST API**：仅保留 `paper` 全部接口与 `ourfruit paper` CLI / 认证 / 用户 / 仓库 / 组织所需的最小核心接口。

### 明确物理移除的非目标能力

- **非核心 Git/Forge 业务**：Git LFS、Webhook、传统源码 Release 流程（先完成 `paper_revision` 解耦）、GPG / X.509 提交签名验证（须与 SSH 密钥拆离）。
- **Swagger 与冗余旧版 API v1**：`templates/swagger/` 静态生成物、Swagger UI 与非白名单的旧 Gitea 兼容接口。
- **重型多搜索引擎与代码搜索**：`modules/indexer/code` 及 Bleve / Elasticsearch / Meilisearch 后端。
- **多余基础设施后端与运维壳层**：MySQL、MSSQL、Azure Blob、Memcache、DBFS、Egress、Metrics（Prometheus）、gtprof/pprof、Incoming Email（IMAP）、AGit Flow、Automerge 队列、RSS/Atom Feeds、Audit Log、Devtest、Turnstile、冗余运维命令（`doctor`/`dump`/`cert`/`acme`/`manager`/`gitproxy`）、冗余 Markup（Jupyter/External/Console）与代码统计图表/Blame/Git Graph。
- **前端重依赖与静态资源膨胀**：`online-3d-viewer`、`asciinema-player`、`swagger-ui-dist`、`chart.js`、`chartjs-plugin-zoom`、`material-icon-theme`、冗余 CodeMirror 语言包、非 Ourfruit 主题（25 套收敛为 3 套）、`options/fileicon/`（1.43 MB）、未引用 SVG 与零散测试夹具。

---

## 3. 分阶段裁剪路线（Phase 1 – Phase 6）

### 阶段总览

| 阶段 | 主题 | 核心删减目标 | 主要风险与前提 | 预期收益 |
| --- | --- | --- | --- | --- |
| **Phase 1** | 前端重依赖、主题与静态资源瘦身 | 卸载 3D/Asciinema/Chart/Swagger 等 npm 包，收敛主题与图标，归档测试夹具 | 保留 `katex`、`mermaid`、`pdfobject` 及基础 Markdown 编辑 | `public/assets` 与 `node_modules` 大幅减重，减少约 `2.5 MB` 源码静态资产 |
| **Phase 2** | 移除 Swagger 与收敛 REST API v1 | 删除 5.1 万行 Swagger 静态文档与生成链，按白名单裁剪 `routers/api/v1` | 先核对 `cmd/paper/cli/` 与集成测试在用接口，避免误删 `/paper/builds` | 删除约 `7 万+` 行模板/API/转换死代码，二进制与编译耗时下降 |
| **Phase 3** | 物理移除非论文业务子系统 | 分批删 LFS、Webhook、GPG 验签、IMAP、AGit、Feeds、Audit、Devtest、冗余 CLI | 拆分 `asymkey` 时**严禁删除 SSH 密钥**；不得误触 OAuth/OAuth2 | 清理约 `2.5 万+` 行后端与模板逻辑，剥离多项外部 Go 依赖 |
| **Phase 4** | 传统 Release 解耦与彻底清理 | 先解耦 `paper_revision` 与 `repo_model.Release`，再删传统 Release 全链路 | 必须先迁移标题/摘要/Tag/附件等字段关联，再删除 `release` 模块 | 完成 [improvement-plan.md](improvement-plan.md) 第五批清理，消除模型历史包袱 |
| **Phase 5** | 基础设施轻量栈收口 | 删 MySQL/MSSQL、代码搜索与 Bleve/ES/Meilisearch、AzureBlob/Memcache/DBFS/Metrics | 保留 PostgreSQL/SQLite、MinIO/Local、Redis/LevelDB，并统一 SQLite 驱动 | `bin/ourfruit` 体积显著压缩，依赖树与配置复杂度大幅下降 |
| **Phase 6** | 遗留测试、文案、模板与文档收口 | 清理对应遗留集成测试、失效 locale 键、死模板/死 CSS 与失效配置项 | 补齐核心链路（Paper/同仓 PR/SSH/OAuth2/PG+SQLite）回归测试 | 仓库全面收敛至目标体量与长期可维护基线 |

### Phase 1 · 前端重依赖、主题与静态资源瘦身

- **移除重型 npm 依赖**（`package.json`）：删除 `online-3d-viewer`、`asciinema-player`、`swagger-ui-dist`、`chart.js`、`chartjs-plugin-zoom`、`material-icon-theme`，以及冗余 CodeMirror 语言包（`@codemirror/language-data`、`@codemirror/legacy-modes`、`codemirror-lang-elixir`、`@replit/codemirror-lang-nix`、`@replit/codemirror-lang-svelte`、`@replit/codemirror-vscode-keymap`）。保留 `katex`、`mermaid`、`pdfobject` 与 Markdown/JSON/基础编辑能力。
- **清理对应渲染器与统计组件**：删除 `web_src/js/render/frontend-viewer-3d.ts`、`frontend-asciicast.ts`、`frontend-openapi-swagger.ts`、`swagger.ts`，删除代码统计 Vue 组件（`RepoActivityTopAuthors.vue`、`RepoCodeFrequency.vue`、`RepoContributors.vue`、`RepoRecentCommits.vue`、`ChartCanvas.vue`）及对应后端 `models/repostats/`、Pulse/贡献者图表路由。
- **主题收敛（25 套 → 3 套）**：`web_src/css/themes/` 仅保留 `ourfruit-common.css` 与 `theme-ourfruit-auto.css`、`theme-ourfruit-light.css`、`theme-ourfruit-dark.css`（对应样式文件合并或按 3 套收敛），移除所有 `theme-gitea-*` 与色盲衍生主题变体，并将系统默认主题锁定为 `ourfruit-auto`。
- **图标与静态夹具清理**：删除 `options/fileicon/`（1.43 MB）与 `modules/fileicon/material.go`，文件树退回基础文件类型图标；扫描 `templates/`、`web_src/` 与 `modules/` 实际引用，物理裁剪 `public/assets/img/svg/`（475 个）与 `web_src/svg/` 中未引用图标；将 `modules/git/tests/`（217 个零散夹具）参考 `tests/gitea-repositories-meta.tar.gz` 打包归档或精简；核查 `assets/go-licenses.json`（828 KB）生成链路与必要性，去除冗余嵌入。

**进度（2026-11-28）**：

- **已完成**：卸载 `online-3d-viewer`、`asciinema-player`、`chart.js`、`chartjs-plugin-zoom`、`dayjs`、`material-icon-theme`、`codemirror-lang-elixir`、`@replit/codemirror-lang-nix`、`@replit/codemirror-lang-svelte` 与 `@replit/codemirror-vscode-keymap`（改用 CodeMirror 自带快捷键）；移除 iframe 前端渲染器（3D / asciicast / OpenAPI）、贡献者 / 代码频率 / 最近提交三个统计页及其 Vue 组件；移除 Material 文件图标主题与 `FILE_ICON_THEME` / `FOLDER_ICON_THEME` 配置；内置主题收敛为 `ourfruit-auto` / `light` / `dark`。`public/assets` 由 `22 MB` 降至 `20 MB`。
- **范围修正**：
  - 保留 `@codemirror/language-data` 与 `@codemirror/legacy-modes`：论文源码以 LaTeX 为主，其高亮来自这两个包。
  - 保留 `models/repostats/`：它是定时任务与 doctor 使用的仓库计数校正，与统计图表无关。
  - 保留 `assets/go-licenses.json`：用于发布第三方许可证声明（`/assets/licenses.txt`），随 Go 依赖裁剪自然缩小。
  - 保留仓库动态页（Pulse）及其无依赖的 SVG 作者图，是否移除随 Phase 3 一并评估。
- **顺延**：`swagger-ui-dist` 随 Phase 2 移除 API 文档页时卸载；未引用 SVG 的裁剪顺延至 Phase 6（模板大量以 `printf "octicon-%s"` 动态拼接图标名，需在模板收口后再建立白名单）；`modules/git/tests/` 夹具随 Phase 3 中对应功能（Blame、gitproxy、钩子校验等）一并删除，不再单独打包。
- **第二轮（2026-11-29）**：移除 EasyMDE 旧版编辑器及 `tributejs`、`@types/codemirror`；`make svg` 只生成源码引用到的 Octicons（`475` → `263` 个）；`modules/git/tests/repos/`（`195` 个文件）打包为 `repos.tar.gz`；生产构建默认不再生成 Source Map（仍可用 `ENABLE_SOURCEMAP=reduced` 开启）。
- **第二轮范围修正**：保留 `licenseclassifier`：它只比对内置的 10 种许可证（含 CC-BY-4.0、CC0-1.0），用于仓库页展示论文许可证，且不嵌入许可证库；保留 `github.com/google/pprof/profile`：管理端进程监视器靠它解析 goroutine 标签。

### Phase 2 · 移除 Swagger 与收敛 REST API v1

- **清除 Swagger 生成链**：物理删除 `templates/swagger/`（4 文件 / 5.1 万行 / 1.38 MB）、`routers/api/v1/swagger/`、`routers/web/swagger_json.go`、Makefile 中 `generate-swagger` 目标及无其他调用方的 `github.com/getkin/kin-openapi` 依赖；同步清除路由注释中的过期 swagger 元数据依赖。
- **按白名单收敛 `routers/api/v1/`**（当前 110 文件 / 2.75 万行）：
  - **白名单保留**：`routers/api/v1/paper/` 全部端点（含 `/paper`、`/paper/revisions`、`/paper/citation`、`/paper/pdf`、`/paper/builds`、`/discussions`、`/pulls/{index}/paper-preview`），以及 `cmd/paper/cli/`、认证与基础协作依赖的最小集合：`/user`、`/user/repos`、`/user/starred/{owner}/{repo}`、`/user/keys`、`/user/tokens`、`/orgs/{org}/repos`、`/repos/{owner}/{repo}`、`/repos/{owner}/{repo}/pulls` 及 `merge`、`/repos/{owner}/{repo}/issues/{index}/comments`、`/version` 与必要权限校验辅助接口。
  - **物理移除**：其余旧 Gitea API（Hook、LFS、传统 Release、GPG Key、Git 底层冗余端点、Commit Status 兼容端点、大量 Admin/Org/Repo 历史兼容接口），并联动清理 `modules/structs/` 与 `services/convert/` 中的无引用结构体与转换函数。
- **前置核查**：执行裁剪前必须逐条核对 `cmd/paper/cli/commands.go` 与 `tests/integration/paper_test.go` 的 HTTP 请求路径，确保 `/paper/builds` 等在用端点完整保留。

**进度（2026-11-28）**：

- **已完成**：删除 `templates/swagger/`、`routers/api/v1/swagger/`、`build/openapi3gen/`、API 文档页与 `/swagger.v1.json` 等端点，以及 `generate-swagger` / `swagger-check` / `swagger-validate` / `lint-swagger` 等 Make 目标、`[api] ENABLE_SWAGGER` 配置、`kin-openapi`、`swagger-ui-dist` 与 `spectral-cli-bundle` 依赖；API 错误响应不再返回指向 Swagger 的 `url` 字段；清除 300 余处 `swagger:` 注释。按白名单移除通知、设置、GPG、关注、订阅、Webhook、头像、屏蔽、转移、代码搜索、标签保护、Issue 附件 / 依赖 / 置顶 / 锁定 / 反应 / 订阅、组织标签与公开成员、活动流、热力图、管理端 Cron / 邮箱 / 徽章等端点及其处理函数、转换函数与集成测试。
- **范围修正**：白名单额外保留端到端测试与集成测试搭建依赖的端点（管理员用户、组织与团队、分支与分支保护、协作者、文件内容、Issue 与标签、Git 标签、PR 评审），以及论文构建依赖的提交状态端点；`/repos/{owner}/{repo}/releases` 随 Phase 4 解耦后再删除。
- **第二轮（2026-11-29）**：继续移除比较、归档下载（`archive` / `tarball` / `zipball` / `bundle`）、`contents-ext`、`file-contents`、仓库与 Issue 指派人、评审人列表、Issue 时间线、按 Issue 编辑或删除评论的旧路径，以及组织与用户改名端点，并清理 50 余个无引用的接口结构体与转换函数。保留 `/git/{commits,refs,trees,blobs,tags}` 只读端点：内容、提交与标签响应中的链接指向它们。团队单元权限会忽略已移除的单元键（如 `repo.releases`）。

### Phase 3 · 物理移除非论文业务子系统

按独立小批依次推进，避免单次变更面过大：

1. **移除 Git LFS**：删除 `services/lfs/`、`modules/lfs/`、`modules/lfstransfer/`、`routers/web/repo/setting/lfs.go`、`routers/web/repo/lfs_locks.go`、`routers/web/repo/githttp.go` 中的 LFS 端点及 `github.com/charmbracelet/git-lfs-transfer` 依赖。
2. **移除 Webhook**：删除 `services/webhook/`、`models/webhook/`、`modules/webhook/`、`templates/webhook/`、`routers/web/repo/setting/webhook.go`、`routers/web/admin/hooks.go`、组织/仓库设置中的 Webhook 模板与通知触发器。
3. **移除 GPG / X.509 提交签名验证（严格保留 SSH）**：将 `models/asymkey/` 与 `services/asymkey/` 拆离，**完整保留** `ssh_key*.go`、`authorized_keys`、`principals` 及内置 SSH Server（`modules/ssh/`、`cmd/serv.go`、`cmd/keys.go`）；物理删除 `gpg_key*.go`、提交 GPG 验签逻辑、`routers/web/user/setting/keys_gpg.go` 及 `github.com/ProtonMail/go-crypto` 依赖。
4. **移除其余非论文业务与冗余运维子系统**：
   - 邮件与流式协议：Incoming Email（`services/mailer/incoming` 及 `go-imap`/`enmime`）、RSS/Atom Feeds（`services/feed/`、`routers/web/feed/` 及 `gorilla/feeds`）。
   - 代码协作外围：AGit Flow（`services/agit/`）、Automerge（`services/automerge/`、`services/automergequeue/`）、Audit Log（`services/audit/`、`models/audit/`）、Devtest（`routers/web/devtest/`、`templates/devtest/`）、Turnstile（`modules/turnstile/`）、冗余 Markup（`modules/markup/jupyter/`、`external/`、`console/`）、低频源码视图（`routers/web/repo/blame.go`、Git Graph）。
   - 冗余运维子命令与辅助包：`cmd/doctor*.go` 与 `services/doctor/`、`cmd/dump.go` 与 `modules/dump/`、`cmd/cert.go`、`cmd/web_acme.go` 与 `certmagic`、`cmd/manager*.go`、`services/gitproxy/`。

- **保护红线**：外部 OAuth 登录与 OAuth2 Provider（`services/auth/source/oauth2/`、`services/oauth2_provider/`、`routers/web/auth/oauth.go`、`routers/web/user/setting/applications_oauth2.go`、`cmd/admin_auth_oauth.go`）不在清理范围内，推进期间须保持全部通过验证。

**进度（2026-11-28）**：

- **已完成**：移除 Webhook（仓库 / 组织 / 用户 / 系统与默认 Webhook、投递历史、`[webhook]` 与 `DISABLE_WEBHOOKS` 配置、`cleanup_hook_task_table` 定时任务、`hook_task` 统计与 Webhook 载荷类型）；移除 RSS/Atom 订阅（`routers/web/feed/`、`[other] ENABLE_FEED`、`gorilla/feeds`）；移除 Cloudflare Turnstile，验证码仅保留图片验证码（原配置为其他类型时启动告警并回退）。移除 Incoming Email（邮件回复，`[email.incoming]`、`go-imap`、`enmime`）与 `ourfruit cert`（改用 `openssl` 生成自签名证书）。旧数据库中遗留的 `webhook`、`hook_task` 表不再使用，保留不删。
- **继续完成**：移除 Automerge（合并框「检查通过后自动合并」、调度队列与取消接口，历史时间线评论仍可显示）、Audit Log（记录调用、各级审计页面、`[audit]` 配置与清理任务）、External / Jupyter / Console 渲染器及 iframe 渲染链路（`[markup.<name>]` 外部渲染配置启动时告警并忽略，`[markup.sanitizer.*]` 继续生效）、Git Graph、Blame（保留评审评论所需的单行 blame）、GPG / X.509 签名验证与用户 GPG 密钥（提交验证与服务端签名只支持 SSH，`SIGNING_FORMAT = openpgp` 启动告警并停用签名）、AGit Flow（推送 `refs/for/*` 会被拒绝，已有 AGit PR 仍可查看与合并）、ACME 自动证书。
- **范围修正**：
  - 保留 `services/feed/`：它生成仪表盘与个人主页的动态时间线，并非 RSS 输出。
  - ~~保留 Git LFS~~：第二轮已移除 LFS 及 `git-lfs-transfer` 依赖，论文 PDF 与补充材料直接读取 Git 对象；存量 LFS 文件需在升级前用 `git lfs migrate export` 转回普通文件。
  - 保留 `dump`、`doctor` 与 `manager`：分别承担备份、升级修复与运行时运维，且无额外依赖；ACME 改由反向代理（Caddy / nginx）签发证书。
  - 保留 `services/gitproxy/` 与 `modules/egress/`：二者为外连请求提供 SSRF 防护，属于安全控制。
  - ~~保留 Devtest~~：第二轮按 [ADR 0002](../adr/0002-aggressive-slimming-and-core-boundaries.md) 移除 `/devtest` 及仅被它使用的 ANSI 终端渲染器，对应端到端用例一并删除。
  - 第二轮同时移除 Go Get 元数据、HTTP 签名认证、Pulse 动态页与热力图、Issue 依赖、徽章、Git 钩子在线编辑、Cherry-pick / Patch 编辑器，以及 `go-enry`：代码高亮只按文件名、扩展名与 `.gitattributes` 语言选择词法分析器，Diff 中的 vendored / generated 判定改用内置规则（仍可被 `.gitattributes` 覆盖）。

### Phase 4 · 传统 Release 解耦与彻底清理

- **关键前置解耦**：当前 `models/paper/paper_revision.go`、`models/paper/paper_citation.go`、`services/paper/publish.go` 与 `services/paper/pdf.go` 仍通过 `ReleaseID` 强耦合 `repo_model.Release` 与 `Attachment.ReleaseID`，且自动发布开关挂载在 `unit.TypeReleases` 上。必须在删除传统 Release 前完成以下重构：
  1. 在 `paper_revision` 中直接承载修订标题、摘要、Tag/Commit 标识、发布者、发布时间及归档 `paper.pdf` 附件关联（不再依赖 `release` 表主键）。
  2. 将 `AutoPublishOnMerge` 等论文发布配置从 `unit.TypeReleases` 迁至独立的论文仓库配置或 `paper` 单元，同时提供旧版 `release` 记录向 `paper_revision` 的一次性数据迁移。
  3. 确保 `?revision=<id>` 既有外链与 API 返回契约平稳过渡。
- **物理清理（完成 [improvement-plan.md](improvement-plan.md) 第五批目标）**：解耦验证通过后，物理删除 `services/release/`、`routers/web/repo/release.go`、`routers/web/repo/release_test.go`、`templates/repo/release/` 及 `models/repo/release*`。

**进度（2026-11-28）**：

- **已完成**：采用不迁移数据的方案，`release` 表继续作为论文修订（`paper_revision.release_id`）与历史标签的存储；物理删除传统 Release 的列表 / 详情 / 新建 / 编辑 / 删除 / 发布说明生成 / 反应页面、`/repos/{owner}/{repo}/releases` API、仓库首页「最新发布」侧栏与对应模板、表单、接口结构体和测试。标签页保留，标签链接改指向源码；论文修订链接指向 `?revision=<id>`，原有附件下载地址保持可用。
- **范围修正**：~~修订标题、发布者、附件等字段暂不迁入 `paper_revision`~~。第二轮已通过迁移 `#376` 完成解耦：`paper_revision` 直接保存标签、标题、说明、发布者与发布时间，附件与引用改为引用修订 ID，`AutoPublishOnMerge` 迁至代码单元；非论文 Release 的附件解除关联，避免与同 ID 的修订混淆。`release` 表保留不删，旧 `?revision=<release_id>` 链接仍可解析。

### Phase 5 · 基础设施轻量栈收口

- **数据库双栈收敛**：移除 MySQL（`github.com/go-sql-driver/mysql`）与 MSSQL（`github.com/microsoft/go-mssqldb`）支持及测试配置，仅保留 **SQLite + PostgreSQL**；统一 SQLite 驱动（消除 `mattn/go-sqlite3` 与 `modernc.org/sqlite` 双份并存，选定单一维护方案）。
- **搜索与索引器收敛**：物理移除 `modules/indexer/code/`（代码全文搜索）以及 `modules/indexer/internal/bleve/`、`elasticsearch/`、`meilisearch/`（清除 `blevesearch` 整棵依赖树与 `meilisearch-go`），仅保留轻量 DB 索引通道（`modules/indexer/internal/db/`），为后续论文全文检索直连 SQLite FTS5 / PostgreSQL `tsvector` 铺平底座。
- **存储、缓存、队列与可观测性收敛**：
  - 存储保留 `local` + `minio`（S3），删除 `modules/storage/azureblob.go` 与对应配置；精简 `cmd/migrate_storage.go` 中的废弃分支。
  - 缓存/队列/Session 保留内存、LevelDB 与 Redis，删除 `modules/cache/cache_memcache.go`（`bradfitz/gomemcache`）与 `models/dbfs/`。
  - 移除 `modules/egress/`、`modules/metrics/`（`prometheus/client_golang`）、`modules/gtprof/`、`modules/pprof/`；核查 `services/websocket/` 与 `services/pubsub/` 在前端无实际活跃订阅后一并删除。
  - 清理 `modules/setting/` 中对应已删组件的失效配置项与安装向导选项。

**进度（2026-11-28）**：

- **已完成**：移除 MySQL 与 MSSQL（驱动、方言分支、排序规则检查、`doctor convert`、测试模板与 Make 变量，安装向导只提供 PostgreSQL / SQLite）；统一使用纯 Go 的 `modernc.org/sqlite`，移除 CGO 的 `mattn` 驱动标签；移除代码搜索（Bleve / Elasticsearch 索引、git grep 搜索、全站 / 用户 / 组织 / 仓库代码搜索页），Issue 搜索固定走数据库索引，移除 Bleve / Elasticsearch / Meilisearch 后端；移除 Azure Blob、Memcache、DBFS、Prometheus 指标、`ENABLE_PPROF` 调试端口、`serv --enable-pprof`、gtprof 链路追踪与后台性能日志页。旧配置启动时告警并回退到保留的实现。
- **范围修正**：保留 `services/websocket/` 与 `services/pubsub/`：前端共享 Worker 仍通过它们接收通知计数与登出事件。保留 `modules/egress/`（见 Phase 3）。

### Phase 6 · 遗留测试、文案、模板与文档收口

- **集成测试瘦身与对齐**：清理 `tests/integration/`（当前 167 文件 / 3.47 万行）中测试已被移除模块的用例与过时夹具，保留并补齐论文阅读/发布/引用/预览、同仓分支 PR、SSH 推送、OAuth 登录与 SQLite/PostgreSQL 核心测试。
- **本地化文案清理**：清理 `options/locale/locale_en-US.json` 中已失效的旧 Gitea 界面文案键，并按规范同步更新 `locale_zh-CN.json`。
- **模板、样式与依赖收口**：清扫 `templates/` 与 `web_src/css/modules/` 中残留的孤立片段和无用选择器；执行 `go mod tidy` 与前端死代码检查；同步更新 [部署指南](../guide/deployment.md)、[开发工作流](../dev/workflow.md) 与 [测试指南](../dev/testing.md)。

---

**进度（2026-11-28）**：

- **已完成**：随各批删除同步清理集成测试、e2e 用例与夹具；删除仅被已移除代码引用的 locale 键；用 `deadcode` 与未引用类型扫描清除连带的死函数、表单与接口结构体；同步更新[部署指南](../guide/deployment.md)、[测试指南](../dev/testing.md)与[后端开发指南](../dev/backend.md)。
- **第二轮（2026-11-29）**：`locale_en-US.json` 删除 1,304 个无引用键（`3,928` → `2,624`，单段键因模板中无法可靠判定而全部保留）；删除 Webhook 遗留夹具，用 `paper_revision` 夹具替换已删除的 `release` 夹具。
- **收尾（2026-11-29）**：移除 3 个无引用 Go 包（`models/shared/types`、`modules/git/pipeline`、`modules/util/filebuffer`）、5 个孤立模板、18 个无调用导出 Go 函数/方法、3 处前端死代码（含 `web_src/js/utils/time.ts`）与 2 个未用 npm 运行时依赖（`compare-versions`、`js-yaml`）；按 `locale_en-US.json` 裁剪 `locale_zh-CN.json` 过期键（`4,018` → `2,436`），并以 fast-forward 合入 `main`。

## 4. 预期量化目标

| 维度 | 当前基线（2026-11-28） | 第二轮与收尾后实测（2026-11-29） | 完成 Phase 1–6 目标 | 预计缩减幅度 |
| --- | --- | --- | --- | --- |
| Git 跟踪文件数 | `4,022` | `3,025` | `≤ 1,800` | `≥ 55%` |
| 代码与数据总行数 | 约 `49.3 万行` | 约 `34.7 万行`（Go `25.5 万`） | `≤ 15 万行` | `~70%` |
| Go 编译二进制（`bin/ourfruit`） | `85 MB` | `59 MB` | `≤ 35–45 MB` | `~50%–58%` |
| 前端产物（`public/assets`） | `22 MB` | `11 MB` | `≤ 8 MB` | `≥ 63%` |

**本轮交付实测（2026-11-30）**：3,013 个 Git 文件，文本约 34.36 万行，服务端二进制 58.61 MiB，生产前端资源 9.28 MiB。距原目标仍多 1,213 个文件、约 19.36 万行、13.61 MiB 二进制和 1.28 MiB 前端资源。文件与文本按 Git 跟踪路径计，二进制按文件大小计，前端按 `public/assets` 文件字节数求和。

剩余差距主要来自继承的 Issue / PR / 组织协作链路与其集成测试，它们仍是同仓 PR 与讨论的底座，继续缩减需要先完成论文讨论模型的独立演进。

---

## 5. 下一阶段清理候选

严格意义上的无引用死代码已基本清零；后续剩余体量主要来自仍与现行流程耦合的 Gitea 继承模块。按照「不阻塞论文核心功能迭代、随功能演进分批收口」的原则，下一阶段清理按优先级分为以下四类：

| 优先级 | 清理方向 | 当前体量 / 范围 | 前置条件 |
| --- | --- | --- | --- |
| **P1** | 零散低耦合残留 | `CODEOWNERS`、迁移器配置、`options/gitignore/`、旧配置告警分支、闲置夹具 | 核对默认夹具加载清单及配置兼容过渡期 |
| **P2** | 数据库遗留表与列 | `release`、`webhook`、`hook_task`、`deploy_key`、`language_stat` 表及 `is_fork` 等列 | 确认存量实例无回滚需求后统一写迁移删除 |
| **P3** | 遗留集成测试与非 Paper API v1 | `tests/integration/` 约 `117` 文件 / `2.39 万行`；非 Paper `routers/api/v1/` 约 `42` 文件 / `8,943 行` | 用同仓 PR 与论文场景测试替代通用代码托管测试 |
| **P4** | Issue / PR 底座解耦与深度瘦身 | 约 `271` 文件 / `4.42 万行` | 落地 `paper_discussion_anchor` 与验证闭环 |

### P1 · 零散低耦合残留（可随时独立清理）

- **`CODEOWNERS` 机制**：评估移除 `models/issues/code_owner.go` 及仓库自动指派代码所有者逻辑，可一并剥离唯一的 `github.com/dlclark/regexp2/v2` 直接依赖。
- **外部迁移器残余配置与静态模板**：清理失去迁移器后端后的 `modules/setting/migrations.go` 残留开关，以及代码托管场景遗留的 `options/gitignore/`（17 个模板文件）。
- **旧配置兼容告警回退分支**：`modules/setting/` 中针对已删后端（MySQL / MSSQL / Bleve / Elasticsearch / Meilisearch / Memcache / LFS / Webhook / GPG）保留的启动告警与回退逻辑，待版本过渡期结束后集中清除。
- **闲置测试夹具**：核查 `models/fixtures/` 中未被测试按表名显式引用的历史 YAML 夹具（确认未参与全局默认 fixture 加载后物理删除）。

### P2 · 数据库遗留表与列清理（待升级窗口统一迁移）

- 历史裁剪暂保留未删的 `release`、`webhook`、`hook_task`、`deploy_key`、`language_stat` 数据表，以及 `repository` 表上的 `is_fork`、`fork_id`、`is_template`、`template_id` 等列，待确认存量实例完成过渡且不再需要回滚兼容后，通过独立 Schema 迁移统一删除。

### P3 · 遗留集成测试与非 Paper API v1 收敛

- 当前仍有较多集成测试依赖传统代码托管接口搭建测试夹具或验证通用 Forge 行为，反过来牵制了非 Paper `routers/api/v1/` 端点及 `modules/structs/` / `services/convert/` 转换层的裁剪。
- 先用同仓分支 PR 与论文场景集成测试替代通用代码托管用例，再按实际前端、CLI 与测试调用白名单进一步收缩非 Paper API v1 端点。

### P4 · Issue / PR 底座解耦与深度瘦身

- 论文讨论与同仓修订 PR 目前仍复用 Gitea 原生 Issue / PR 体系，是距离 `≤ 15 万行` 目标的最大剩余体量。
- 须先完成 [improvement-plan.md](improvement-plan.md) 规划的结构化讨论锚点（`paper_discussion_anchor`）与开放科学验证闭环，再评估将讨论模型从通用 Issue 体系独立或收缩非论文属性。

### P1–P4 验收（2026-11-30）

| 批次 | 交付结果 |
| --- | --- |
| P1 | 移除 CODEOWNERS 自动指派、建仓 gitignore 模板和已退役导入器的配置。保留历史事件显示、仍在过渡期的旧配置提示，以及外连请求的安全配置。 |
| P2 | 迁移 376 将修订和附件与 Release 解耦，377 删除遗留 Forge 表和列。PostgreSQL 从带显式修订 ID 的数据升级时会继续从可用主键分配，原有修订链接仍可访问。 |
| P3 | 收敛通用 Forge API，保留同仓 PR、评审、文件操作、Git 传输与鉴权所需的入口。补充材料下载使用固定提交的 raw 地址。 |
| P4 | 讨论按提交、章节、表格或图绑定，迁移 378 识别旧式页尾链接。验证按不可变版本记录，覆盖个人收藏、认可、复现、质疑、证伪、撤回、四个发现视图及 CLI。建议修改可写入工作稿，讨论可关联解决它的新版。移除通用 Issue / PR 置顶、排序、路由与界面，保留讨论及评审共用的评论、权限和时间线。 |

本轮以保留功能和以上清单验收。第 4 节的数量目标用于跟踪差距。存量修订首次启动后分批评定证据等级，无法读取的 Git 对象会记录日志，后续启动可重试。信誉加权和分级惩罚属于验证路线图的第二阶段。

验收通过全仓 Go 测试、SQLite 与 PostgreSQL 迁移、PostgreSQL 配合 MinIO 的论文与认证回归、Redis 队列回归、Chromium 和 Firefox 的前端与端到端测试，以及前后端构建、静态检查和文档检查。

### 明确不纳入清理的保留项

- **在线编辑器与 Git Web 编辑**：支撑网页端直接编辑 `paper.md` 与 `materials/`。
- **组织 / 团队与管理后台**：属于 [ADR 0002](../adr/0002-aggressive-slimming-and-core-boundaries.md) 确立的核心协作与站点运维边界。
- **论文验证模板**：阅读页和验证页共用证据等级与版本状态标签。

---

## 6. 执行纪律与每批验收门禁

1. **小步独立交付**：遵循 [代码重构规范](../dev/refactoring.md)，每个子批次对应独立提交或 PR，禁止跨阶段大杂烩提交。
2. **禁止中途破坏保留红线**：每批合并前须显式确认 Git HTTP/SSH、SQLite/PostgreSQL、Redis/MinIO、外部 OAuth/OAuth2 与 `paper` 核心链路完好。
3. **每批必过门禁命令**（按改动范围执行）：
   - 后端构建与校验：`make backend`、`make fmt`、`make tidy`（修改 `go.mod` 时）、`make lint-go`
   - 前端构建与校验：`make frontend`、`make lint-js`、`make lint-css`、`make lint-templates`、`pnpm exec vitest run`
   - 测试与文档：`go test`（受影响 Go 包及 `tests/integration` 中的 `paper` 相关测试）、`make docs-check`
