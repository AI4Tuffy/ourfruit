# Paper PDF Build and Preview

ourfruit renders `paper.pdf` directly on the paper reading page and pull request manuscript preview using either:

1. A committed `paper.pdf` at the repository root for that commit or revision.
2. A workflow artifact named `paper-pdf` uploaded by an Actions Runner for the commit.

## Setting Up an Actions Runner Workflow

Generate a workflow file into `.gitea/workflows/paper-pdf.yml` using the CLI:

```sh
ourfruit paper workflow init --engine typst
```

Supported engines:

- `typst` (default): compiles `paper.typ` with Typst if present, otherwise `pandoc paper.md -o paper.pdf --pdf-engine=typst`.
- `pandoc`: runs `pandoc paper.md -o paper.pdf`.
- `weasyprint`: runs `pandoc paper.md -o paper.pdf --pdf-engine=weasyprint`.

Commit and push `.gitea/workflows/paper-pdf.yml` to your repository. Once a runner builds the commit and uploads the `paper-pdf` artifact containing `paper.pdf`, the paper reading page and pull request preview automatically offer **View PDF** and **Download PDF**.
