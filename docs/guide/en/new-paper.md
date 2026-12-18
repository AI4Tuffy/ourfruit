# Creating a paper

<!-- doc-summary: Creating a paper in four steps, importing an existing manuscript, writing in LaTeX and publishing the first version -->

Creating a paper takes four steps: the paper details, the text, the references and a final check. Saving gives you a working draft, and you publish the first version when it is ready.

## Creating the paper

Start from the "+" in the top right, the "+" next to recently updated papers in the sidebar, or your home page. Creating from an organization's view selects that organization as the owner.

1. **Paper details**: enter the title and optionally an abstract, keywords and language. The creator’s account appears on the byline, including for papers owned by an organization.
2. **Text**: choose rich text, Markdown or LaTeX, or import an existing manuscript. Click Insert citation at the cursor, search by title or author and choose a whole paper or a specific paragraph.
3. **References**: check the automatically added works and their relationships. You can also add a paper link, DOI or arXiv ID. Paste a permanent link from Revision history to cite an earlier publication.
4. **Final check**: review the content, confirm the owner, the paper address and the visibility, and save the working draft.

Go back with the previous button or by clicking a finished step, nothing you entered is lost. Anyone who can read a public paper can also read its working draft before it is published.

## Authors and invitations

Open **Draft authors** on the paper page to invite a co-author by username. Give them read access first if the paper is private. Invitees can accept or decline in **Co-author invitations** in the sidebar. Acceptance adds the author to the byline. Editing rights are separate.

The creator or a repository administrator can change the order, cancel invitations and remove co-authors. Co-authors can leave. Each release records only the accepted authors, in order, with their display names at publication. Later changes apply to the draft. Older single-file papers keep their existing bylines.

The website and [ourfruit CLI](paper-cli.md) share one draft. `paper.yaml` holds the title, abstract and other details, `paper.md` holds the text and `references.yaml` holds the references. The site manages the byline for you.

## Importing a manuscript

LaTeX (`.tex`), Word (`.docx`), UTF-8 plain text and Markdown are supported.

- Each file can be up to 8 MB, and the converted text up to 1 MB.
- Before importing you confirm whether to replace existing text. Paper details and references you already entered are not overwritten.
- Importing `.tex` tries to fill in an empty title and abstract.
- After importing, check headings, tables and formulas. Images and footnotes need to be added separately, and the original file is not added to the materials.

## Writing in LaTeX

- With LaTeX selected you can insert a paper outline, and use the toolbar to insert sections and formulas.
- The LaTeX preview handles common sections, lists, simple tables and formulas. For full typesetting, custom packages and external files, compile locally, and upload `paper.pdf` when the typeset result should be shown.
- The reading page shows the title, account byline and abstract. Changing them does not rewrite the source.
- For an existing `\cite{smith2024}` or Markdown `[@smith2024]`, enter `smith2024` as the citation key under References. Check each source yourself. Importing `.bib` files is not yet supported.

## Publishing the first version

1. After saving, go to the paper page and click to edit the working draft to keep editing and previewing.
2. Check the working draft and materials. If you need a PDF, put `paper.pdf` in the repository root first.
3. On the paper page, click to publish the first version, write the version notes and confirm.

After publication, Revision history shows the publication date. Later edits to the working draft leave the published text intact.
