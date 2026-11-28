import fs from 'node:fs';
import path from 'node:path';
import process from 'node:process';

type LinkError = {
  file: string;
  line: number;
  target: string;
  reason: string;
};

const repoRoot = path.resolve(import.meta.dirname, '../..');
const docsDir = path.join(repoRoot, 'docs');

const headingCache = new Map<string, Set<string>>();

function collectMarkdownFiles(): string[] {
  const files: string[] = [];

  for (const entry of fs.readdirSync(repoRoot, {withFileTypes: true})) {
    if (entry.isFile() && entry.name.endsWith('.md')) {
      files.push(path.join(repoRoot, entry.name));
    }
  }

  function walk(dir: string): void {
    for (const entry of fs.readdirSync(dir, {withFileTypes: true})) {
      if (entry.name === 'node_modules' || entry.name.startsWith('.')) {
        continue;
      }
      const fullPath = path.join(dir, entry.name);
      if (entry.isDirectory()) {
        walk(fullPath);
      } else if (entry.isFile() && entry.name.endsWith('.md')) {
        files.push(fullPath);
      }
    }
  }

  if (fs.existsSync(docsDir)) {
    walk(docsDir);
  }

  return files.sort((a, b) => a.localeCompare(b, 'en'));
}

function stripInlineMarkdown(text: string): string {
  return text
    .replaceAll(/`([^`]+)`/g, '$1')
    .replaceAll(/!\[([^\]]*)\]\([^)]*\)/g, '$1')
    .replaceAll(/\[([^\]]+)\]\([^)]*\)/g, '$1')
    .replaceAll(/<[^>]+>/g, '')
    .replaceAll(/[*_~]/g, '')
    .trim();
}

// Matches GitHub / Gitea markdown heading anchor generation for ASCII and CJK titles.
function slugifyHeading(raw: string): string {
  const cleaned = stripInlineMarkdown(raw)
    .toLowerCase()
    .replaceAll(/[^\p{L}\p{M}\p{N}\s_-]/gu, '')
    .replaceAll(/\s+/g, '-')
    .replaceAll(/^-+|-+$/g, '');
  return cleaned;
}

function getAnchorsForFile(filePath: string): Set<string> {
  const cached = headingCache.get(filePath);
  if (cached) {
    return cached;
  }

  const anchors = new Set<string>();
  const slugCounts = new Map<string, number>();
  const content = fs.readFileSync(filePath, 'utf8');
  const lines = content.split(/\r?\n/);

  let inFence = false;
  let fenceChar = '';

  for (const line of lines) {
    const trimmed = line.trimStart();
    const fenceMatch = /^(?<char>`{3,}|~{3,})/.exec(trimmed);
    if (fenceMatch?.groups) {
      const char = fenceMatch.groups.char[0];
      if (!inFence) {
        inFence = true;
        fenceChar = char;
      } else if (char === fenceChar) {
        inFence = false;
        fenceChar = '';
      }
      continue;
    }

    if (inFence) {
      continue;
    }

    const headingMatch = /^#{1,6}\s+(?<title>.+?)\s*#*$/.exec(trimmed);
    if (headingMatch?.groups) {
      const baseSlug = slugifyHeading(headingMatch.groups.title);
      if (baseSlug) {
        const count = slugCounts.get(baseSlug) ?? 0;
        const finalSlug = count === 0 ? baseSlug : `${baseSlug}-${count}`;
        slugCounts.set(baseSlug, count + 1);
        anchors.add(finalSlug);
      }
    }

    const htmlAnchorRegex = /<(?:[a-z]+[^>]*\sid|a[^>]*\sname)=["'](?<id>[^"']+)["']/gi;
    for (const match of line.matchAll(htmlAnchorRegex)) {
      if (match.groups?.id) {
        anchors.add(match.groups.id.toLowerCase());
      }
    }
  }

  headingCache.set(filePath, anchors);
  return anchors;
}

function stripInlineCodeSpans(line: string): string {
  return line.replaceAll(/`+[^`]*`+/g, (match) => ' '.repeat(match.length));
}

function normalizeLinkTarget(rawTarget: string): string {
  let target = rawTarget.trim();
  if (target.startsWith('<') && target.endsWith('>')) {
    return target.slice(1, -1).trim();
  }
  const titleMatch = /^(?<url>\S+)\s+(?:"[^"]*"|'[^']*'|\([^)]*\))$/.exec(target);
  if (titleMatch?.groups) {
    target = titleMatch.groups.url;
  }
  return target;
}

function isExternalTarget(target: string): boolean {
  const lower = target.toLowerCase();
  return (
    lower.startsWith('http://') ||
    lower.startsWith('https://') ||
    lower.startsWith('mailto:') ||
    lower.startsWith('tel:') ||
    lower.startsWith('data:') ||
    lower.startsWith('//')
  );
}

function safeDecode(value: string): string {
  try {
    return decodeURIComponent(value);
  } catch {
    return value;
  }
}

function validateTarget(
  sourceFile: string,
  line: number,
  rawTarget: string,
  errors: LinkError[],
): number {
  const target = normalizeLinkTarget(rawTarget);
  if (!target || isExternalTarget(target) || target.includes('{') || target.includes('<')) {
    return 0;
  }

  const hashIndex = target.indexOf('#');
  const filePart = hashIndex === -1 ? target : target.slice(0, hashIndex);
  const hashPart = hashIndex === -1 ? '' : target.slice(hashIndex + 1);

  let resolvedPath: string;
  if (!filePart) {
    resolvedPath = sourceFile;
  } else if (filePart.startsWith('/')) {
    resolvedPath = path.join(repoRoot, safeDecode(filePart.slice(1)));
  } else {
    resolvedPath = path.resolve(path.dirname(sourceFile), safeDecode(filePart));
  }

  const relSource = path.relative(repoRoot, sourceFile);

  if (!fs.existsSync(resolvedPath)) {
    errors.push({
      file: relSource,
      line,
      target,
      reason: `target does not exist (${path.relative(repoRoot, resolvedPath)})`,
    });
    return 1;
  }

  if (hashPart && resolvedPath.endsWith('.md')) {
    const stat = fs.statSync(resolvedPath);
    if (stat.isFile()) {
      const anchors = getAnchorsForFile(resolvedPath);
      const decodedHash = safeDecode(hashPart).toLowerCase();
      if (!anchors.has(decodedHash)) {
        errors.push({
          file: relSource,
          line,
          target,
          reason: `anchor #${hashPart} not found in ${path.relative(repoRoot, resolvedPath)}`,
        });
      }
    }
  }

  return 1;
}

function main(): void {
  const files = collectMarkdownFiles();
  const errors: LinkError[] = [];
  let checkedLinks = 0;

  for (const filePath of files) {
    const content = fs.readFileSync(filePath, 'utf8');
    const lines = content.split(/\r?\n/);

    let inFence = false;
    let fenceChar = '';

    for (let i = 0; i < lines.length; i++) {
      const line = lines[i];
      const lineNumber = i + 1;
      const trimmed = line.trimStart();

      const fenceMatch = /^(?<char>`{3,}|~{3,})/.exec(trimmed);
      if (fenceMatch?.groups) {
        const char = fenceMatch.groups.char[0];
        if (!inFence) {
          inFence = true;
          fenceChar = char;
        } else if (char === fenceChar) {
          inFence = false;
          fenceChar = '';
        }
        continue;
      }

      if (inFence) {
        continue;
      }

      const scrubbed = stripInlineCodeSpans(line);

      // Reference link definitions: [id]: target
      const refDefMatch = /^\s{0,3}\[[^\]]+\]:\s*(?<target>\S+(?:\s+(?:"[^"]*"|'[^']*'|\([^)]*\)))?)/.exec(scrubbed);
      if (refDefMatch?.groups) {
        checkedLinks += validateTarget(filePath, lineNumber, refDefMatch.groups.target, errors);
        continue;
      }

      // Inline links & images: [text](target) or ![alt](target)
      const inlineLinkRegex = /!?\[[^\]]*\]\((?<target>(?:[^()\s]+|\([^()\s]*\)|<[^>]+>)(?:\s+(?:"[^"]*"|'[^']*'))?)\)/g;
      for (const match of scrubbed.matchAll(inlineLinkRegex)) {
        if (match.groups?.target) {
          checkedLinks += validateTarget(filePath, lineNumber, match.groups.target, errors);
        }
      }
    }
  }

  if (errors.length > 0) {
    for (const err of errors) {
      process.stderr.write(`${err.file}:${err.line} -> ${err.target} (${err.reason})\n`);
    }
    process.stderr.write(`Found ${errors.length} broken link(s) across ${files.length} markdown file(s).\n`);
    process.exit(1);
  }

  process.stdout.write(`Checked ${files.length} markdown file(s), ${checkedLinks} internal link(s): OK\n`);
}

main();
