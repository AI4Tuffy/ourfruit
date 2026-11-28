# ourfruit 文档中心

**ourfruit** 是基于 Gitea 改造的自托管论文协作平台。仓库同时承载论文正文（`paper.md`）、补充材料（`materials/`）、锚定具体版本与章节的讨论、成稿预览 PR，以及不可变的发布版本。

## 文档导航

### 使用与部署（`guide/`）

| 文档 | 说明 |
| --- | --- |
| [源码部署与迁移指南](guide/deployment.md) | 源码编译参数（`bindata` / `pam` / `LDFLAGS`）、已有 Gitea 实例迁移、交叉编译与 Shell 补全 |
| [Paper CLI 使用说明](guide/paper-cli.md) | 命令行工具 `ourfruit paper` / `paper` 的鉴权、常用工作流与退出码 |
| [PDF 构建与预览](guide/paper-pdf.md) | 论文 PDF 渲染来源、Actions 工作流生成及支持的排版引擎（Typst / Pandoc / WeasyPrint） |

### 架构与设计（`design/`）

| 文档 | 说明 |
| --- | --- |
| [论文协作平台功能设计](design/paper-platform.md) | 论文仓库结构、REST API、首版用户流程、Agent CLI/API 规划与交付路线 |
| [页面架构与层级设计](design/pages.md) | 全站页面地图、L1/L2/L3 信息层级与视觉减负规范、各页布局与渐进披露设计、动作落点与已实现/规划状态（信誉算法暂搁置） |
| [视觉设计语言](design/visual-language.md) | 新视觉语言「石墨」：GitHub 式信息组织与 ChatGPT 式视觉克制、色彩与字体令牌、组件规范、现有组件调用盘点与落地路径 |
| [开放科学对抗验证与社区筛选设计](design/paper-arena.md) | 物种中立的证据门槛、版本状态机、信号解耦（私有收藏 / 公开热度 / 版本背书 / 实证复现）、信誉博弈与多视角发现流 |
| [架构问题与改进安排](design/improvement-plan.md) | 现存架构与体验问题盘点，以及底座重构、体验修复、验证闭环与模块收口的分阶段排期 |

### 开发与规范（`dev/`）

| 文档 | 说明 |
| --- | --- |
| [开发环境准备](dev/setup.md) | Go、Node.js/pnpm、Make、Python/uv、Git LFS 安装与依赖获取 |
| [日常开发工作流](dev/workflow.md) | 构建、热监听、代码格式化与检查、SVG/Swagger 生成、配置项、数据库迁移与 IDE 配置 |
| [测试指南](dev/testing.md) | 后端/前端单元测试、集成测试（SQLite/MySQL/PostgreSQL/MSSQL）、E2E 与迁移测试 |
| [后端开发规范](dev/backend.md) | Go 包分层与单向依赖、事务与 XORM 注意事项、Git 调用、Go HTML 模板与 API v1 规范 |
| [前端开发规范](dev/frontend.md) | Vue 3 / Tailwind / Fomantic-UI 规范、TypeScript、数据请求封装、DOM 操作与 `/devtest` |
| [代码重构规范](dev/refactoring.md) | 重构 PR 的范围控制、渐进拆分、说明要求与评审原则 |
| [版本发布与分支管理](dev/release.md) | `main` 与 `release/vX.Y` 分支模型、Backport / Frontport 规范与发版检查清单 |

## 仓库根目录其他文档

- [中文简介](../README.zh-cn.md) / [English README](../README.md)
- [贡献指南](../CONTRIBUTING.md)
- [AI Agent 协作规范](../AGENTS.md)
- [安全漏洞报告](../SECURITY.md)
