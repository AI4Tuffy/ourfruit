import MarkdownIt, {type Token} from 'markdown-it';
import {defaultMarkdownParser, defaultMarkdownSerializer, MarkdownParser, MarkdownSerializer, schema as commonmark} from 'prosemirror-markdown';
import {Schema, type Node} from 'prosemirror-model';

export const schema = new Schema({
  marks: commonmark.spec.marks,
  nodes: commonmark.spec.nodes.append({
    citation: {
      group: 'inline', inline: true, atom: true,
      attrs: {key: {}},
      parseDOM: [{
        tag: 'span[data-cite]',
        getAttrs: (el) => {
          const key = el.getAttribute('data-cite')!;
          return /^[a-zA-Z0-9][\w.:-]{0,63}(?:\+p[1-9]\d{0,8})?$/.test(key) ? {key} : false;
        },
      }],
      toDOM: (node) => ['span', {'data-cite': node.attrs.key}, `[@${node.attrs.key}]`],
    },
    table: {
      group: 'block', content: 'table_row+', isolating: true,
      parseDOM: [{tag: 'table'}],
      toDOM: () => ['table', ['tbody', 0]],
    },
    table_row: {
      content: 'table_cell+',
      parseDOM: [{tag: 'tr'}],
      toDOM: () => ['tr', 0],
    },
    table_cell: {
      content: '(text | image | citation)*', isolating: true,
      attrs: {header: {default: false}, align: {default: null}},
      parseDOM: [{
        tag: 'th, td',
        getAttrs: (cell) => ({header: cell.tagName === 'TH', align: cell.getAttribute('data-align')}),
      }],
      toDOM: (cell) => [cell.attrs.header ? 'th' : 'td', {'data-align': cell.attrs.align}, 0],
    },
  }),
});

function cellAttrs(token: Token) {
  const style = token.attrGet('style');
  return {header: token.type === 'th_open', align: typeof style === 'string' ? style.split(':')[1] : null};
}

const markdown = new MarkdownIt('commonmark', {html: false}).enable('table');
markdown.inline.ruler.before('link', 'citation', (state, silent) => {
  if (state.linkLevel || !state.src.startsWith('[@', state.pos)) return false;
  const match = /^\[@([a-zA-Z0-9][\w.:-]{0,63}(?:\+p[1-9]\d{0,8})?)\](?!\()/.exec(state.src.slice(state.pos));
  if (!match) return false;
  if (!silent) state.push('citation', '', 0).content = match[1];
  state.pos += match[0].length;
  return true;
});
const parser = new MarkdownParser(schema, markdown, {
  ...defaultMarkdownParser.tokens,
  citation: {node: 'citation', getAttrs: (token) => ({key: token.content})},
  table: {block: 'table'},
  thead: {ignore: true},
  tbody: {ignore: true},
  tr: {block: 'table_row'},
  th: {block: 'table_cell', getAttrs: cellAttrs},
  td: {block: 'table_cell', getAttrs: cellAttrs},
});
const plainParser = new MarkdownParser(schema, defaultMarkdownParser.tokenizer, defaultMarkdownParser.tokens);

function columnCount(line: string) {
  return line.trim().replace(/^\||(?<!\\)\|$/g, '').split(/(?<!\\)\|/).length;
}

// Markdown-it silently discards extra cells and pads short rows.
function unsupportedTable(text: string) {
  if (!text.includes('|') || !text.includes('-')) return false;
  const lines = text.split('\n');
  const delimiters = new Set<number>();
  for (const [index, line] of lines.entries()) {
    if (line.includes('|') && line.includes('-') && /^[\t :|-]+$/.test(line)) delimiters.add(index);
  }
  for (const token of markdown.parse(text, {})) {
    if (token.type !== 'table_open') continue;
    if (token.level) return true;
    const [start, end] = token.map!;
    const width = columnCount(lines[start + 1]);
    for (let i = start; i < end; i++) {
      if (columnCount(lines[i]) !== width) return true;
      delimiters.delete(i);
    }
  }
  return delimiters.size > 0;
}

export function needsSource(text: string) {
  const checklist = /^[ \t]*[-+*] \[[ xX]\]/m;
  const footnoteOrReference = /^[ \t]*\[[^\]\n]+\]:|\[\^/m;
  const htmlOrImage = /<\/?[a-z][^>]*>|<!--|!\[/i;
  const equation = /\$\$|\$[^$\n]+\$|\\\(|\\\[(?!\d[\d,– -]*\\\])|\\begin\{/;
  return checklist.test(text) || footnoteOrReference.test(text) || htmlOrImage.test(text) ||
    equation.test(text) || text.includes('~~') || unsupportedTable(text);
}

export function parseManuscript(text: string) {
  return (unsupportedTable(text) ? plainParser : parser).parse(text);
}

const separators: Record<string, string> = {left: ':---', right: '---:', center: ':---:'};

export const serializer = new MarkdownSerializer({
  ...defaultMarkdownSerializer.nodes,
  citation(state, node) {
    state.text(`[@${node.attrs.key}]`, false);
  },
  table(state, table) {
    table.forEach((row, _, index) => {
      state.write(`| ${row.children.map(cellText).join(' | ')} |`);
      if (!index) {
        state.ensureNewLine();
        const rules = row.children.map((cell) => separators[cell.attrs.align] || '---');
        state.write(`| ${rules.join(' | ')} |`);
      }
      if (index + 1 < table.childCount) state.ensureNewLine();
    });
    state.closeBlock(table);
  },
}, defaultMarkdownSerializer.marks);

function cellText(cell: Node) {
  const paragraph = schema.nodes.paragraph.create(null, cell.content);
  const doc = schema.topNodeType.create(null, paragraph);
  return serializer.serialize(doc).replaceAll('|', '\\|');
}
