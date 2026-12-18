# ourfruit 文档中心

**ourfruit** 是基于 Gitea 改造的自托管论文协作平台。仓库同时承载论文正文（`paper.md`）、补充材料（`materials/`）、锚定具体版本与章节的讨论、成稿预览 PR，以及不可变的发布版本。编写与维护文档请先阅读 [文档工程规范](CONVENTIONS.md)。

## 文档导航

<!-- docs-index:start -->

### 使用与部署（`guide/`）

| 文档 | 说明 |
| --- | --- |
| [注册与登录](guide/account.md) | 注册与激活、登录与两步验证、外部账号登录、找回密码、授权第三方应用与退出 |
| [站点后台](guide/admin.md) | 首次安装与进入管理后台，管理账号、组织、论文仓库与登录方式，维护任务与运行监控 |
| [引用关系](guide/citations.md) | 复制引用格式，查看关系图、被引用、参考文献和引用重合，基于已有论文开展新研究 |
| [部署与迁移](guide/deployment.md) | 使用可执行文件启动站点，配置 systemd 服务，升级或迁移已有实例 |
| [讨论与建议修改](guide/discussions.md) | 针对段落发起讨论或质疑、浏览与筛选讨论、建议修改与采纳、标记解决版本、管理讨论与标签 |
| [编辑工作稿](guide/editing.md) | 在网页上编辑正文、新建与上传文件，保存时选择直接进入工作稿还是另存为修订稿 |
| [发现论文](guide/explore.md) | 首页、探索页的四种论文视图、搜索建议与筛选，以及作者和组织的主页 |
| [常见问题](guide/faq.md) | 找不到入口、内容或计数对不上、页面报错时的排查方法，页面上各种编号的含义，以及一次从质疑到修正的完整流程 |
| [快速开始](guide/getting-started.md) | ourfruit 的基本概念：工作稿、发布版本、修订稿与稿件快照，界面入口与常见任务的起点 |
| [Linux 服务器安装包](guide/linux.md) | 在全新 Ubuntu 服务器安装 PostgreSQL 和 Nginx，关闭注册，配置备份、监控与恢复 |
| [补充材料](guide/materials.md) | 按版本查看与下载数据、代码和图像，哪些文件算作材料，添加材料，以及证据等级 L0 到 L2 |
| [新建论文](guide/new-paper.md) | 分四步创建论文、导入已有稿件、用 LaTeX 写作、发布首版 |
| [组织与团队](guide/organizations.md) | 创建组织、组织主页与成员、用团队分配论文权限、团队邀请与组织设置 |
| [ourfruit CLI](guide/paper-cli.md) | 下载与校验 ourfruit CLI，连接站点，编辑和发布论文，查询版本与退出码 |
| [PDF 预览与提交](guide/paper-pdf.md) | 论文 PDF 渲染来源与本地编译排版引擎（Typst / Pandoc / WeasyPrint）说明 |
| [权限一览](guide/permissions.md) | 阅读、讨论、报告、编辑、发布和设置分别需要什么权限，权限从哪里来，找不到入口时先检查什么 |
| [提出修订与审阅](guide/proposals.md) | 另存修订稿并提交审阅，查看成稿预览与修改对照，审阅、采纳并发布 |
| [发布与撤回](guide/publishing.md) | 在修订记录中发布新版本、采纳后自动发布、查看与对比版本、撤回版本，以及稿件检查结果 |
| [阅读清单与通知](guide/reading-list.md) | 个人首页的待办与动态，阅读清单与阅读进度，点赞、关注与订阅，通知，以及跨论文的讨论和修订提案 |
| [阅读论文](guide/reading.md) | 确认正在读的版本、目录与版头、PDF、撤回的版本，以及论文仓库的源文件与历史 |
| [论文设置](guide/repo-settings.md) | 论文仓库名称与栏目、讨论与修订提案的发起范围、公开访问、协作者与团队、分支保护、归档、转移与删除 |
| [个人设置](guide/settings.md) | 个人资料、密码与邮箱、邮件通知、外观、两步验证、访问令牌、SSH 密钥、屏蔽用户与删除账号 |
| [报告与认可](guide/verifications.md) | 为已发布版本提交复现、质疑或反证报告，认可一个版本，填写证据与理解计数，关联稿件署名 |

### 架构与设计（`design/`）

| 文档 | 说明 |
| --- | --- |
| [ourfruit 架构问题与改进安排](design/improvement-plan.md) | 现存架构与体验问题盘点，以及底座重构、体验修复、验证闭环与模块收口的分阶段排期 |
| [ourfruit 访客首页设计](design/landing-page.md) | 未登录访客看到的首页：标语与文案规则、居中单屏布局、插画与按钮逻辑、各尺寸屏幕的适配 |
| [ourfruit 页面架构与层级设计](design/pages.md) | 全站页面地图、L1/L2/L3 信息层级与视觉减负规范、各页布局与渐进披露设计 |
| [ourfruit 开放科学对抗验证与社区筛选设计](design/paper-arena.md) | 公网首版的版本报告计数、合著者与团队关系、发现排序，以及启用信誉评议的条件 |
| [ourfruit 论文协作平台功能设计](design/paper-platform.md) | 论文仓库结构、REST API、首版用户流程、Agent CLI/API 规划与交付路线 |
| [ourfruit 深度瘦身与底座收口计划](design/slimming-plan.md) | 基于当前论文平台状态的极限瘦身路线图：保留边界、分批裁剪清单、依赖解耦与验收标准 |
| [ourfruit 视觉设计语言：石墨（Graphite）](design/visual-language.md) | 新视觉语言「石墨」：色彩与字体令牌、组件规范、现有组件盘点与落地路径 |

### 开发与规范（`dev/`）

| 文档 | 说明 |
| --- | --- |
| [后端开发规范](dev/backend.md) | Go 包分层与单向依赖、paper 领域包、事务与 XORM 注意事项、Git 调用、模板与 API v1 规范 |
| [从源码构建部署文件](dev/deployment.md) | 为部署准备 ourfruit、systemd 服务文件和独立 ourfruit CLI，设置编译路径、目标平台与 Source Map |
| [前端开发规范](dev/frontend.md) | Vue 3 / Tailwind / 原生 TypeScript 模块规范、数据请求封装、DOM 操作与图标 |
| [代码重构规范](dev/refactoring.md) | 重构 PR 的范围控制、渐进拆分、说明要求与评审原则 |
| [版本发布与分支管理](dev/release.md) | main 与 release/vX.Y 分支模型、Backport / Frontport 规范与发版检查清单 |
| [开发环境准备](dev/setup.md) | Go、Node.js/pnpm、Make、Python/uv 安装与依赖获取 |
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
- [贡献指南](../CONTRIBUTING.zh-cn.md)
- [AI Agent 协作规范](../AGENTS.md)
- [安全漏洞报告](../SECURITY.md)
