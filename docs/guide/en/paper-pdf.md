# PDF preview and submission

<!-- doc-summary: Where paper PDFs come from and how to compile them locally with a typesetting engine such as Typst, Pandoc or WeasyPrint -->

ourfruit shows `paper.pdf` on the paper's reading page and in the preview of revision proposals. The PDF comes from:

1. A `paper.pdf` committed to the repository root of that commit or published version.
2. The PDF archived with an earlier published version. It stays readable and downloadable even after later commits change the file.

## Compiling and committing `paper.pdf` locally

Compile the paper locally with any typesetting tool into `paper.pdf` in the repository root, then commit and push it. For example with Typst or Pandoc:

```sh
# The repository root uses Typst
typst compile paper.typ paper.pdf

# The repository root uses Markdown
pandoc paper.md -o paper.pdf --pdf-engine=typst
```

Once a commit with `paper.pdf` is pushed, the reading page and the proposal preview offer to view and download the PDF.

For the command line options, see [ourfruit CLI](paper-cli.md).
