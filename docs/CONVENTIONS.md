# 文档工程规范

<!-- doc-summary: docs/ 目录分类、命名、链接锚点、ADR 流程与自动化校验命令 -->

`docs/` 是 ourfruit 的独立文档工程目录，负责维护用户指南、架构设计、开发规范与架构决策记录（ADR），并通过统一脚本校验格式、内部链接和目录索引。

## 目录结构

| 目录 / 文件 | 用途 |
| --- | --- |
| [`docs/README.md`](README.md) | 文档中心首页与自动生成的分类导航索引 |
| [`docs/CONVENTIONS.md`](CONVENTIONS.md) | 本文档：目录分类、命名与质量校验约定 |
| [`docs/guide/`](guide/getting-started.md) | 面向用户与运维的使用、部署、CLI 与 PDF 指南，同时作为站内文档 `/-/docs` 按界面语言显示。[`guide/en/`](guide/en/getting-started.md) 是同名的英文版，两种语言一起修改；新增文章需加入 [`guide.go`](guide/guide.go) 的目录 |
| [`docs/design/`](design/paper-platform.md) | 产品功能设计、页面架构、视觉语言与演进规划 |
| [`docs/dev/`](dev/setup.md) | 团队内部的环境准备、[源码构建](dev/deployment.md)、工作流、前后端与测试规范 |
| [`docs/adr/`](adr/README.md) | 重要技术与架构选型的决策记录（Architecture Decision Records） |
| [`docs/scripts/`](scripts/check-links.ts) | 零依赖文档校验与索引生成脚本（Node.js 原生 TypeScript） |

## 编写与命名约定

- **文件命名**：除 `README.md` 与 `CONVENTIONS.md` 外，统一使用小写 `kebab-case.md`；ADR 文件以四位序号开头（例如 `0001-repository-simplification-and-paper-domain.md`）。
- **标题与摘要**：每篇文档应包含一个清晰的一级标题（`# 标题`）。如需自定义首页索引表中的一句话摘要，可在文档顶部添加 `<!-- doc-summary: 一句话摘要 -->`。
- **站内指南**：读者无需访问私有源码仓库。文章间用同语言的文件名互链，如 `[个人设置](settings.md)`。源码构建、内部协作流程和仓库文件链接只放在内部文档中。
- **内部链接**：仓库内跳转一律使用相对路径链接，不使用域名硬编码；引用章节锚点时，确保目标标题真实存在。
- **格式规范**：所有文档须符合根目录 [`.markdownlint.yaml`](../.markdownlint.yaml) 规则。
- **用户导向**：指南与规范优先说明当前真实行为与用法，不堆砌实现细节或已删除的历史特性。

## 新增 ADR 流程

当涉及包边界调整、数据库策略变更、前后端基础栈取舍等长期架构决策时：

1. 复制 [ADR 模板](adr/template.md) 为 `docs/adr/NNNN-简短英文主题.md`。
2. 填写状态（`提议中` / `已采纳` / `已废弃` / `已替代`）、背景、决策与影响。
3. 运行 `make docs-index` 更新文档索引，并更新 [ADR 索引](adr/README.md)。

## 校验命令

在仓库根目录执行：

```sh
# 重新生成 docs/README.md 文档导航表
make docs-index

# 校验全部 Markdown 格式、相对路径/锚点链接与索引同步状态
make docs-check

# 仅执行 Markdown 格式检查（支持 make lint-md-fix 自动修复）
make lint-md
```

也可以在 `docs/` 目录内直接执行：

```sh
pnpm --dir docs run check
```
