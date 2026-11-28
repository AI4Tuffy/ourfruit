# ourfruit 文档中心

**ourfruit** 是基于 Gitea 改造的自托管论文协作平台。仓库同时承载论文正文（`paper.md`）、补充材料（`materials/`）、锚定具体版本与章节的讨论、成稿预览 PR，以及不可变的发布版本。编写与维护文档请先阅读 [文档工程规范](CONVENTIONS.md)。

## 文档导航

<!-- docs-index:start -->

### 使用与部署（`guide/`）

| 文档 | 说明 |
| --- | --- |
| [源码部署与迁移指南](guide/deployment.md) | 源码编译参数（bindata / LDFLAGS）、已有 Gitea 实例迁移、交叉编译与 Shell 补全 |
| [Paper CLI 使用说明](guide/paper-cli.md) | 命令行工具 ourfruit paper / paper 的鉴权、常用工作流与退出码 |
| [PDF 预览与提交](guide/paper-pdf.md) | 论文 PDF 渲染来源与本地编译排版引擎（Typst / Pandoc / WeasyPrint）说明 |

### 架构与设计（`design/`）

| 文档 | 说明 |
| --- | --- |
| [ourfruit 架构问题与改进安排](design/improvement-plan.md) | 现存架构与体验问题盘点，以及底座重构、体验修复、验证闭环与模块收口的分阶段排期 |
| [ourfruit 页面架构与层级设计](design/pages.md) | 全站页面地图、L1/L2/L3 信息层级与视觉减负规范、各页布局与渐进披露设计 |
| [ourfruit 开放科学对抗验证与社区筛选设计](design/paper-arena.md) | 物种中立的证据门槛、版本状态机、信号解耦（私有收藏 / 公开热度 / 版本背书 / 实证复现）、信誉博弈与多视角发现流 |
| [ourfruit 论文协作平台功能设计](design/paper-platform.md) | 论文仓库结构、REST API、首版用户流程、Agent CLI/API 规划与交付路线 |
| [ourfruit 深度瘦身与底座收口计划](design/slimming-plan.md) | 基于当前论文平台状态的极限瘦身路线图：保留边界、分批裁剪清单、依赖解耦与验收标准 |
| [ourfruit 视觉设计语言：石墨（Graphite）](design/visual-language.md) | 新视觉语言「石墨」：色彩与字体令牌、组件规范、现有组件盘点与落地路径 |

### 开发与规范（`dev/`）

| 文档 | 说明 |
| --- | --- |
| [后端开发规范](dev/backend.md) | Go 包分层与单向依赖、paper 领域包、事务与 XORM 注意事项、Git 调用、模板与 API v1 规范 |
| [前端开发规范](dev/frontend.md) | Vue 3 / Tailwind / 原生 TypeScript 模块规范、数据请求封装、DOM 操作与 /devtest |
| [代码重构规范](dev/refactoring.md) | 重构 PR 的范围控制、渐进拆分、说明要求与评审原则 |
| [版本发布与分支管理](dev/release.md) | main 与 release/vX.Y 分支模型、Backport / Frontport 规范与发版检查清单 |
| [开发环境准备](dev/setup.md) | Go、Node.js/pnpm、Make、Python/uv、Git LFS 安装与依赖获取 |
| [测试指南](dev/testing.md) | 后端/前端单元测试、集成测试（SQLite/PostgreSQL）、E2E 与迁移测试 |
| [日常开发工作流](dev/workflow.md) | 构建、热监听、代码与文档检查、SVG 生成、配置项、数据库迁移与 IDE 配置 |

### 架构决策记录（`adr/`）

| 文档 | 说明 |
| --- | --- |
| [0001: 仓库裁剪、构件隔离与 paper 领域收口](adr/0001-repository-simplification-and-paper-domain.md) | 记录仓库构建产物隔离、历史迁移压缩、认证/模块裁剪与 paper 领域收口决策 |
| [0002: 极限瘦身与核心能力边界](adr/0002-aggressive-slimming-and-core-boundaries.md) | 确立纯论文平台与最小 Git 底座的保留红线（SSH/PG/Redis/S3/OAuth）及非核心 Gitea 子系统物理移除决策 |

<!-- docs-index:end -->

## 仓库根目录其他文档

- [中文简介](../README.zh-cn.md) / [English README](../README.md)
- [贡献指南](../CONTRIBUTING.md)
- [AI Agent 协作规范](../AGENTS.md)
- [安全漏洞报告](../SECURITY.md)
