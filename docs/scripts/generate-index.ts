import fs from 'node:fs';
import path from 'node:path';
import process from 'node:process';

type SectionSpec = {
  dir: string;
  heading: string;
};

type DocEntry = {
  relPath: string;
  title: string;
  summary: string;
};

const START_MARKER = '<!-- docs-index:start -->';
const END_MARKER = '<!-- docs-index:end -->';

const SECTIONS: SectionSpec[] = [
  {dir: 'guide', heading: '### 使用与部署（`guide/`）'},
  {dir: 'design', heading: '### 架构与设计（`design/`）'},
  {dir: 'dev', heading: '### 开发与规范（`dev/`）'},
  {dir: 'adr', heading: '### 架构决策记录（`adr/`）'},
];

const repoRoot = path.resolve(import.meta.dirname, '../..');
const docsDir = path.join(repoRoot, 'docs');
const docsReadmePath = path.join(docsDir, 'README.md');

function stripInlineMarkdown(text: string): string {
  return text
    .replaceAll(/\[([^\]]+)\]\([^)]*\)/g, '$1')
    .replaceAll(/\s+/g, ' ')
    .trim();
}

function escapeTableCell(text: string): string {
  return text.replaceAll('|', String.raw`\|`);
}

function parseDocMetadata(filePath: string): {title: string; summary: string} {
  const content = fs.readFileSync(filePath, 'utf8');
  const lines = content.split(/\r?\n/);

  let title = path.basename(filePath, '.md');
  let titleLineIndex = -1;
  let explicitSummary = '';

  for (let i = 0; i < lines.length; i++) {
    const trimmed = lines[i].trim();
    if (titleLineIndex === -1 && trimmed.startsWith('# ')) {
      title = trimmed.slice(2).trim();
      titleLineIndex = i;
      continue;
    }
    const summaryMatch = /^<!--\s*doc-summary:\s*(?<text>.+?)\s*-->$/.exec(trimmed);
    if (summaryMatch?.groups) {
      explicitSummary = summaryMatch.groups.text.trim();
      break;
    }
  }

  if (explicitSummary) {
    return {title, summary: escapeTableCell(explicitSummary)};
  }

  const paragraphLines: string[] = [];
  for (let i = Math.max(0, titleLineIndex + 1); i < lines.length; i++) {
    const trimmed = lines[i].trim();
    if (!trimmed) {
      if (paragraphLines.length > 0) {
        break;
      }
      continue;
    }
    if (trimmed.startsWith('<!--') || trimmed.startsWith('**') || trimmed.startsWith('|')) {
      continue;
    }
    if (trimmed.startsWith('#') || trimmed.startsWith('```') || trimmed.startsWith('---')) {
      break;
    }
    paragraphLines.push(trimmed.startsWith('> ') ? trimmed.slice(2).trim() : trimmed);
  }

  const fallback = stripInlineMarkdown(paragraphLines.join(' '));
  return {
    title,
    summary: escapeTableCell(fallback || '（暂无摘要）'),
  };
}

function collectSectionEntries(sectionDir: string): DocEntry[] {
  const fullDir = path.join(docsDir, sectionDir);
  if (!fs.existsSync(fullDir)) {
    return [];
  }

  const filenames = fs
    .readdirSync(fullDir, {withFileTypes: true})
    .filter((entry) => entry.isFile() && entry.name.endsWith('.md') && entry.name !== 'README.md' && entry.name !== 'template.md')
    .map((entry) => entry.name)
    .sort((a, b) => a.localeCompare(b, 'en'));

  const entries: DocEntry[] = [];
  for (const filename of filenames) {
    const meta = parseDocMetadata(path.join(fullDir, filename));
    entries.push({
      relPath: `${sectionDir}/${filename}`,
      title: meta.title,
      summary: meta.summary,
    });
  }
  return entries;
}

function renderIndexBlock(): string {
  const blocks: string[] = [];

  for (const section of SECTIONS) {
    const entries = collectSectionEntries(section.dir);
    if (entries.length === 0) {
      continue;
    }

    const lines = [
      section.heading,
      '',
      '| 文档 | 说明 |',
      '| --- | --- |',
      ...entries.map((entry) => `| [${entry.title}](${entry.relPath}) | ${entry.summary} |`),
    ];
    blocks.push(lines.join('\n'));
  }

  return `${START_MARKER}\n\n${blocks.join('\n\n')}\n\n${END_MARKER}`;
}

function buildUpdatedReadme(currentContent: string): string {
  const startIndex = currentContent.indexOf(START_MARKER);
  const endIndex = currentContent.indexOf(END_MARKER);
  if (startIndex === -1 || endIndex === -1 || endIndex < startIndex) {
    throw new Error(`Missing or invalid ${START_MARKER} / ${END_MARKER} markers in docs/README.md`);
  }

  const before = currentContent.slice(0, startIndex);
  const after = currentContent.slice(endIndex + END_MARKER.length);
  return `${before}${renderIndexBlock()}${after}`;
}

function main(): void {
  const args = new Set(process.argv.slice(2));
  const shouldWrite = args.has('--write');
  const shouldCheck = args.has('--check') || !shouldWrite;

  const currentContent = fs.readFileSync(docsReadmePath, 'utf8');
  const nextContent = buildUpdatedReadme(currentContent);

  if (shouldWrite) {
    if (currentContent === nextContent) {
      process.stdout.write('docs/README.md index is already up to date.\n');
    } else {
      fs.writeFileSync(docsReadmePath, nextContent, 'utf8');
      process.stdout.write('Updated docs/README.md index.\n');
    }
    return;
  }

  if (shouldCheck && currentContent !== nextContent) {
    process.stderr.write("docs/README.md index is out of date. Run 'make docs-index' to update it.\n");
    process.exit(1);
  }

  process.stdout.write('docs/README.md index is up to date.\n');
}

main();
