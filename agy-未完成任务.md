# agy（Antigravity）未完成任务清单

**整理日期：2026-11-26** · 来源：deja-vu 索引的 11 个 Antigravity 会话（10 个 `ourfruit`，1 个 `anti-stripping-research`），并对照 `ourfruit` 仓库当前状态（`docs/design/improvement-plan.md`、`pages.md`、`visual-language.md`、`go build`）核实。

## 0. 当前最紧急：Batch 4b 做到一半中断，仓库编译不过

- **来源会话**：`c3ade12b`（11-26，「看看现在的项目，是否能和我想做的论文平台相符」→ `/goal 一直推进完`）
- **中断位置**：03:57 宣布进入 Batch 4b（物理删除 Fork、代码语言统计、冗余 Deploy Key、Repo Template），04:07 最后一步编辑 `services/context/repo_test.go` 时报错 `target content not found in the file`，之后会话没有继续。
- **现状（2026-11-26 实测）**：`go build ./...` 失败，引用了已删除的包：
  - `routers/private/key.go` → `models/deploykey`
  - `routers/web/repo/blame.go` → `modules/git/languagestats`
  - `routers/web/repo/setting/setting.go` → `modules/indexer/stats`
- **待做**：
  - [ ] 清理上述及其他残留引用，恢复 `go build ./...` 与 `go test -run=^$ ./...`
  - [ ] 完成 Fork / 语言统计 / Deploy Key / Repo Template 的物理删除（`services/repository/create.go`、`routers/api/v1/repo/repo.go`、`routers/web/user/profile.go` 等仍有 Fork/Template 相关代码）
  - [ ] 跑 `make tidy`、`make fmt`、`make generate-swagger`、`make lint-go`、`make lint-templates`、`make lint-js`、`make lint-css`、vitest、`TestPaper|TestLinks` 等集成测试
  - [ ] 在 `improvement-plan.md` 中把第四批标为已完成（目前仍写着「待清理」，但其中 4a——聊天工具 Webhook、第三方迁移器、Pull/Push 镜像——会话里已做完）
- **另注意**：工作区有约 1735 个文件改动（1179 删除、556 修改、32 未跟踪），**全部未提交**。建议修好编译后按批次提交。

## 1. 阶段四 · Gitea 边界收口（剩余）

- [ ] **第五批**：传统源码 Release 流程与遗留附件入口（等 `paper_revision` 完全替代后收口）
- [ ] 明确 `zh-CN` 文案维护方式，补齐论文界面本地化文本
- [ ] 补浏览器端到端测试：阅读切换、锚点讨论、PR 成稿预览、引用谱系、验证提交

## 2. 阶段一 · 底座数据模型（剩余）

`paper_revision` 与「移除 Actions、PDF 改为仓库内 `paper.pdf`」已完成，以下未做：

- [ ] `paper_revision` 补字段：`evidence_level`（L0–L2）、版本状态（Unverified / Under Challenge / Verified / Falsified / Retracted）、撤回原因与时间
- [ ] `paper_discussion_anchor` 结构化讨论锚点（`issue_id`、`revision_id`、锚点标识、话题类型 discussion / suggested_edit / challenge），统一前后端锚点命名
- [ ] 发布与静态校验对齐：补全 `paper.md` 元数据分级校验，把校验和证据等级接入所有发布入口（含手动 / API 发布），L0 稿不进公开主榜

## 3. 阶段二 · 体验修复

- [ ] Web 阅读页复用论文引用解析服务（缺 `CITATION.*` 时也能弹出引用）；改进 BibTeX 键名与转义（中文作者）
- [ ] 统一顶栏与 `/citations` 的被引用计数口径；`references` 解析支持仓库改名重定向；把被引用计数查询移出全局中间件
- [ ] 修订记录页：仅在工作稿领先已发布版本时显示「发布新修订」；单条更多菜单加撤回入口
- [ ] 讨论页抽屉换成标准 Markdown 编辑器（公式预览、附件上传）
- [ ] PR 成稿预览：静态校验收成顶部单行状态条，全通过时自动收起
- [ ] 阅读页：底部 Git 克隆折叠区收进 `···`
- [ ] 发现页：去掉给登录用户注入私有仓库的查询；评估摘要/作者全文索引
- [ ] 全局顶栏收拢（工作台 / 发现 / 搜索 / 新建·书签·通知·头像），论文顶栏 `Watch` 收进 `···`

## 4. 阶段三 · 开放科学验证闭环（Phase 1，均未开始）

- [ ] `Bookmark` 私有收藏模型与 `/bookmarks` 页（分组、「上次读到版本 vs 最新版本」），顶栏独立「收藏」按钮
- [ ] `Endorse`（认可此版）与 `Attestation`（reproduced / challenged / falsified）模型，作者自认自测隔离
- [ ] `/{owner}/{repo}/verifications` 验证与认可页
- [ ] 阅读页聚合状态胶囊、「认可此版」按钮
- [ ] 已发布版本撤回流程
- [ ] 发现页四视图（已验证 / 高热待验 / 交锋中 / 最新发表）与最低证据等级筛选，首页同步入口
- [ ] 讨论内行内建议修改（Suggested Edit），作者一键采纳
- [ ] REST API 与 CLI：`/paper/citations`、`/paper/endorsements`、`/paper/attestations`；`paper feed / endorse / attest / create --cite / pr create --discussion / pr review / publish --request-id`

## 5. 视觉设计语言遗留（`visual-language.md` §6–7）

- [ ] 输入框的上下文芯片与类型选择（依赖验证数据模型）
- [ ] 新标识：logo 仍是 Gitea 茶杯，需要重新设计
- [ ] 第 4 步收尾：`/devtest` 浅色/深色逐项人工回归、补端到端/集成测试（会话 `559f206a` 当时未重跑 `TestMarkupExternal`）

## 6. pages.md 中标「待增强」的页面细项

- [ ] 补充材料页：单行概览（文件数、分类、推荐复现脚本）+ 外部数据集名称/版本/DOI
- [ ] 引用关系页：版本选择器、每行聚合验证状态、撤回版本过滤
- [ ] 新建论文页：结构模板选择与文件树预览
- [ ] 工作台：「需要我处理」加入待处理质疑与待采纳建议修改；动态按论文聚合
- [ ] 通知：按论文设置通知粒度
- [ ] 用户主页：公开 `Endorse` / `Attestation` 标签页

## 7. 其他零散事项

- [ ] **Git 推送**：`7b9c1f6a88`、`ed5efd4a62` 两个文档提交只在本地 `main`，还没推到 `origin/main`（会话 `c68323c4`）
- [ ] **开发凭据**：`custom/dev-credentials.txt` 存有本地测试账户密码和 API token（会话 `f33ba8cb`），确认它在 `.gitignore` 中，不要提交
- [ ] **环境**：本机未装 Playwright Firefox，vitest 目前只在 Chromium 上跑；Python 3.15 下 djlint 需要 `uv run --python 3.13`（会话 `1a0e1ab9`）
- [ ] 去 Fork 化的第一步实现建议（会话 `10f081fc`）：禁止论文仓库 Fork 入口 + `paper_citation` 表 + `references` 解析 + 顶栏「引用（Cited by N）」——其中 `/citations` 页与顶栏引用已完成，Fork 代码删除并入上面的 Batch 4b
- [ ] 中长期暂搁置：信誉图、Weighted Endorsements、分级连坐扣分；P1/P2 的 LaTeX 多文件、PDF 导入、渲染级 diff、具名同行评审、ORCID/DOI、MCP 工具

## 已确认完成（无需跟进）

- 前端技术问题排查与修复（`9b993a8a`，带 `GOAL_COMPLETE`）
- 前端 22 项小问题修复、去页脚并入顶栏（`f33ba8cb`）
- 设计语言第 1 步「主题与基础控件」（`559f206a`）
- 文档中文重构、删除 snap、Star 拆分（`c57f70c7`）
- pages.md 层级设计合并（`bbbfffb8`）
- 前端结构与合成流程问答（`31b16408`）、运行环境搭建（`1a0e1ab9`）
- `anti-stripping-research` 的个人简介改写（`44e1bcd4`）——问答类，已给出结果
