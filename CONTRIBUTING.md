# 贡献指南

欢迎参与 **ourfruit** 的开发与完善！各项专题文档已拆分在 `docs/` 目录下，方便快速查阅：

| 主题 | 文档 |
| --- | --- |
| 文档总览 | [docs/README.md](docs/README.md) |
| 开发环境准备 | [docs/dev/setup.md](docs/dev/setup.md) |
| 日常开发工作流 | [docs/dev/workflow.md](docs/dev/workflow.md) |
| 源码部署与迁移 | [docs/guide/deployment.md](docs/guide/deployment.md) |
| 运行测试 | [docs/dev/testing.md](docs/dev/testing.md) |
| 后端开发规范 | [docs/dev/backend.md](docs/dev/backend.md) |
| 前端开发规范 | [docs/dev/frontend.md](docs/dev/frontend.md) |
| 代码重构规范 | [docs/dev/refactoring.md](docs/dev/refactoring.md) |
| 版本发布与分支管理 | [docs/dev/release.md](docs/dev/release.md) |
| 论文平台设计 | [docs/design/paper-platform.md](docs/design/paper-platform.md) |

## 安全漏洞报告

如发现安全漏洞或敏感数据泄露风险，请勿在公开 Issue 中披露，请按照 [安全说明](SECURITY.md) 私下报告。

## AI 辅助贡献规范

我们欢迎借助 AI 工具参与贡献，但提交者必须对提交内容负全责并如实披露：

1. 在提交评审前仔细审查 AI 生成的代码，确保完全理解并能解释、修改其中的设计。
2. 手动验证改动效果，并按要求补充自动化测试。
3. 在提交信息或 PR 描述中清楚注明 AI 辅助信息（使用 `Assisted-by: AGENT_NAME:MODEL_VERSION` 尾注，参见 [AGENTS.md](AGENTS.md)）。
4. 讨论和回复评审意见时保持简洁准确，不要直接用未经人工校验的 AI 模板回复敷衍评审。

## 提交 Issue 与设计讨论

### 报告问题

提交前请先在 Issue 列表搜索确认没有重复问题；如未找到，请 [新建 Issue](https://github.com/AI4Tuffy/ourfruit/issues/new)，尽量提供清晰、可复现的最小步骤和运行环境信息。

### 常见 Issue 类型

- `bug`：前端或后端出现非预期行为
- `feature`：全新功能（需先说清楚使用场景与交互预期）
- `enhancement`：现有功能或体验优化
- `refactoring`：结构整理与可维护性重构

### 大型改动先讨论设计

如果你准备开发较大的新功能或调整核心流程，请先在 Issue 中讨论方案，避免实现后因方向冲突而返工。Pull Request 应聚焦具体改动本身，而非从零开始的架构争论。

### 已关闭的 Issue / PR

不建议在已关闭或已合并的 Issue/PR 下继续展开新话题；如有新需求或后续问题，请新建 Issue 并引用原链接。

## 构建、格式化与测试

- 开发环境准备见 [docs/dev/setup.md](docs/dev/setup.md)，日常构建与 IDE 配置见 [docs/dev/workflow.md](docs/dev/workflow.md)。
- 提交前务必执行 `make fmt` 格式化代码，并运行相关 lint（`make lint` 或 `make lint-backend` / `make lint-frontend`）及测试（详见 [docs/dev/testing.md](docs/dev/testing.md)）。

## 版权声明

新增的 `.go` 源文件需在文件头包含合规的版权与开源协议声明（年份请写当前年份）：

```go
// Copyright <当前年份> The ourfruit Authors. All rights reserved.
// SPDX-License-Identifier: MIT
```

已有文件的版权头在非作者变更时无需修改。

## 多语言文案

仓库内仅维护英文源文案文件 [`options/locale/locale_en-US.json`](options/locale/locale_en-US.json)，其他语言文案由同步流程更新，请勿在常规功能 PR 中手工批量修改其他语言文件（除非明确要求同步翻译）。

## Pull Request 规范

### 保持 PR 聚焦与小粒度

- **小步提交**：一次只解决一个明确问题，避免把无关的顺手重构或格式清理混入功能 PR。
- **允许维护者编辑**：开启允许维护者向 PR 分支推送修改的选项，方便协助收尾合并。

### 标题格式与描述

PR 标题须遵循 [Conventional Commits](https://www.conventionalcommits.org/)（同时支持 ourfruit/Gitea 的 `enhance` 类型），格式为：

```text
type(scope)!: subject
```

常用 `type` 包括：

- `feat`：重要的用户可见新功能
- `enhance`：小幅用户可见优化（文案、样式微调、交互改进等）
- `fix`：缺陷修复、安全修复或体验修正
- `docs`：仅文档更新
- `refactor`：不改变外部行为的代码重构
- `perf`：性能优化
- `test`：补充或修正测试
- `build` / `ci` / `chore` / `style` / `revert`：构建、CI、杂项、格式或回滚（勿与 `!` 破坏性标记连用）

PR 描述应简洁说明**改了什么与为什么这样改**：

- 涉及界面改动时，需提供深色主题下的改前/改后对比截图。
- 如关联关闭 Issue，在描述末尾使用完整链接或标准关键字（如 `Fixes https://github.com/AI4Tuffy/ourfruit/issues/123`）。

### 破坏性变更（Breaking PRs）

若改动会导致不兼容的 API 输出变更、移除现有配置项或改变既有默认值导致需要人工干预，必须在 PR 描述中说明原因，并增加醒目章节说明影响与迁移方式：

```md
## :warning: BREAKING :warning:
```

### 维护已开启的 PR

进入评审后请通过**追加新 commit** 来响应评审意见，不要强行 rebase 或 squash 改写评审过程中的历史，以免评审人难以查看增量 diff。合并时仓库会统一处理提交历史。

## 文档更新

若改动影响了用户使用方式、CLI、API 或配置项，请在同一 PR 或配套 PR 中同步更新 [`docs/`](docs/README.md) 下的对应中文文档。

## 开发者原创声明（DCO）

向本仓库提交 Pull Request 即表示你同意遵守 [DCO](https://developercertificate.org/) 与 [MIT 许可证](LICENSE) 条款。如希望显式签名，可在提交时使用 `git commit -s` 添加 `Signed-off-by:` 行。
