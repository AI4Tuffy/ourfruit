# PDF 预览与提交

<!-- doc-summary: 论文 PDF 渲染来源与本地编译排版引擎（Typst / Pandoc / WeasyPrint）说明 -->

ourfruit 会在论文阅读页与 Pull Request 成稿预览页自动渲染 `paper.pdf`，支持以下来源：

1. 对应提交或发布版本根目录中直接提交的 `paper.pdf` 文件。
2. 历史已随版本固化归档的不可变 PDF 附件（即使后续提交变更，已发布版本的 PDF 仍可永久阅读与下载）。

## 本地编译并提交 `paper.pdf`

在本地使用任意排版工具将论文编译为仓库根目录的 `paper.pdf` 并提交推送，例如使用 Typst 或 Pandoc：

```sh
# 若仓库根目录使用 Typst
typst compile paper.typ paper.pdf

# 若仓库根目录使用 Markdown
pandoc paper.md -o paper.pdf --pdf-engine=typst
```

推送包含 `paper.pdf` 的提交后，论文阅读页与 PR 成稿预览页会自动显示 **查看 PDF（View PDF）** 与 **下载 PDF（Download PDF）** 入口。

CLI 参数详见 [ourfruit CLI 使用说明](paper-cli.md)。
