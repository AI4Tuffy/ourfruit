import {baseKeymap, chainCommands, exitCode, lift, setBlockType, toggleMark, wrapIn} from 'prosemirror-commands';
import {history, redo, undo} from 'prosemirror-history';
import {keymap} from 'prosemirror-keymap';
import {liftListItem, sinkListItem, splitListItem, wrapInList} from 'prosemirror-schema-list';
import {EditorState, Plugin, Selection, type Command} from 'prosemirror-state';
import {EditorView} from 'prosemirror-view';
import {hideElem, showElem, toggleElem} from '../utils/dom.ts';
import {confirmModal, createConfirmModal} from './comp/ConfirmModal.ts';
import {replaceTextareaSelection} from './comp/EditorMarkdown.ts';
import {initManuscriptCitations} from './manuscript-citations.ts';
import {initLatexTools, placeLatexCaret} from './manuscript-latex.ts';
import {needsSource, parseManuscript, schema, serializer} from './manuscript-markdown.ts';

const {nodes, marks} = schema;

function cleanPastedHTML(html: string) {
  const template = document.createElement('template');
  template.innerHTML = html;
  for (const img of template.content.querySelectorAll('img')) img.replaceWith(img.alt);
  for (const link of template.content.querySelectorAll('a[href]')) {
    const href = link.getAttribute('href')!;
    if (!URL.canParse(href, document.baseURI) || !['http:', 'https:', 'mailto:'].includes(new URL(href, document.baseURI).protocol)) {
      link.removeAttribute('href');
    }
  }
  return template.innerHTML;
}

function ancestor(state: EditorState, ...types: string[]) {
  const {$from} = state.selection;
  for (let depth = $from.depth; depth > 0; depth--) {
    if (types.includes($from.node(depth).type.name)) return depth;
  }
  return 0;
}

function listCommand(type: 'bullet_list' | 'ordered_list'): Command {
  return (state, dispatch) => {
    const depth = ancestor(state, 'bullet_list', 'ordered_list');
    if (!depth) return wrapInList(nodes[type], {tight: true})(state, dispatch);
    const {$from} = state.selection;
    const list = $from.node(depth);
    if (list.type === nodes[type]) return liftListItem(nodes.list_item)(state, dispatch);
    if (dispatch) dispatch(state.tr.setNodeMarkup($from.before(depth), nodes[type], {tight: list.attrs.tight}));
    return true;
  };
}

const commands: Record<string, Command> = {
  bold: toggleMark(marks.strong),
  italic: toggleMark(marks.em),
  bullet_list: listCommand('bullet_list'),
  ordered_list: listCommand('ordered_list'),
  blockquote: (state, dispatch) => (ancestor(state, 'blockquote') ? lift : wrapIn(nodes.blockquote))(state, dispatch),
  undo,
  redo,
};

function pressed(state: EditorState, command: string) {
  if (command === 'bold' || command === 'italic') {
    const mark = command === 'bold' ? marks.strong : marks.em;
    const {empty, $from, from, to} = state.selection;
    return empty ? Boolean(mark.isInSet(state.storedMarks || $from.marks())) : state.doc.rangeHasMark(from, to, mark);
  }
  return Boolean(ancestor(state, command));
}

function moveCell(direction: number, appendParagraph = false): Command {
  return (state, dispatch) => {
    const {$from} = state.selection;
    if ($from.parent.type !== nodes.table_cell) return false;
    const boundary = direction > 0 ? $from.after() : $from.before();
    const next = Selection.findFrom(state.doc.resolve(boundary), direction, true);
    if (next) {
      if (dispatch) dispatch(state.tr.setSelection(next).scrollIntoView());
      return true;
    }
    if (!appendParagraph) return false;
    const end = $from.after(-2);
    const tr = state.tr.insert(end, nodes.paragraph.create());
    if (dispatch) dispatch(tr.setSelection(Selection.near(tr.doc.resolve(end))).scrollIntoView());
    return true;
  };
}

const keepTableShape = new Plugin({
  filterTransaction(transaction) {
    if (!transaction.docChanged) return true;
    let valid = true;
    transaction.doc.descendants((node) => {
      if (node.type !== nodes.table) return valid && !node.isTextblock;
      valid &&= node.children.every((row) => row.childCount === node.firstChild!.childCount);
      return false;
    });
    return valid;
  },
});

function createState(text: string) {
  return EditorState.create({
    doc: parseManuscript(text),
    plugins: [
      history(),
      keepTableShape,
      keymap({
        'Mod-b': commands.bold, 'Mod-i': commands.italic,
        'Mod-z': undo, 'Mod-y': redo, 'Shift-Mod-z': redo,
        'Enter': chainCommands(moveCell(1, true), splitListItem(nodes.list_item)),
        'Tab': chainCommands(moveCell(1), sinkListItem(nodes.list_item)),
        'Shift-Tab': chainCommands(moveCell(-1), liftListItem(nodes.list_item)),
        'Shift-Enter': chainCommands(moveCell(1, true), exitCode, (state, dispatch) => {
          if (dispatch) dispatch(state.tr.replaceSelectionWith(nodes.hard_break.create()).scrollIntoView());
          return true;
        }),
      }),
      keymap(baseKeymap),
    ],
  });
}

export function initManuscriptEditor(textarea: HTMLTextAreaElement) {
  const field = textarea.parentElement!;
  const editor = field.querySelector<HTMLElement>('.paper-body-editor')!;
  const controls = editor.querySelector<HTMLElement>('.paper-editor-controls')!;
  const surface = editor.querySelector<HTMLElement>('.paper-editor-surface')!;
  const warning = editor.querySelector<HTMLElement>('.paper-editor-warning')!;
  const block = controls.querySelector('select')!;
  const buttons = controls.querySelectorAll('button');
  const rich = editor.querySelector<HTMLButtonElement>('[data-mode="rich"]')!;
  const source = editor.querySelector<HTMLButtonElement>('[data-mode="source"]')!;
  const latex = editor.querySelector<HTMLButtonElement>('[data-mode="latex"]')!;
  const format = field.querySelector<HTMLInputElement>('[name="paper_body_format"]')!;
  const modes = [rich, source, latex];
  const setLatex = initLatexTools(editor, textarea);

  function refresh(state: EditorState) {
    const parent = state.selection.$from.parent;
    block.value = parent.type === nodes.heading ? parent.attrs.level : '0';
    const inCell = parent.type === nodes.table_cell;
    editor.querySelector<HTMLButtonElement>('[data-insert-citation]')!.disabled = Boolean(parent.type.spec.code);
    block.disabled = inCell || (state.selection.empty && !parent.isTextblock);
    for (const button of buttons) {
      const name = button.getAttribute('data-command')!;
      button.disabled = (inCell && ['bullet_list', 'ordered_list', 'blockquote'].includes(name)) || !commands[name](state);
      if (name !== 'undo' && name !== 'redo') button.setAttribute('aria-pressed', String(pressed(state, name)));
    }
    const first = state.doc.firstChild!;
    surface.classList.toggle('is-empty', state.doc.childCount === 1 && !first.content.size && first.type === nodes.paragraph);
  }

  let initialText = '';
  let currentText = '';
  const empty = createState('');
  let initialDoc = empty.doc;
  const updateMarker = initManuscriptCitations(textarea, insertCitation);
  const view = new EditorView(surface, {
    state: empty,
    transformPastedHTML: cleanPastedHTML,
    attributes: {
      'class': 'markup',
      'role': 'textbox',
      'aria-label': textarea.getAttribute('data-manuscript')!,
      'aria-multiline': 'true',
      'data-placeholder': textarea.placeholder,
    },
    nodeViews: {
      citation(node) {
        const dom = document.createElement('span');
        dom.setAttribute('data-cite', node.attrs.key);
        updateMarker(dom);
        return {dom};
      },
      image(node) {
        // Do not fetch external images from imported manuscripts.
        const dom = document.createElement('span');
        dom.textContent = `![${node.attrs.alt || node.attrs.src}]`;
        return {dom};
      },
    },
    markViews: {
      link() {
        const dom = document.createElement('span');
        dom.className = 'paper-editor-link';
        return {dom, contentDOM: dom};
      },
    },
    dispatchTransaction(transaction) {
      const state = view.state.apply(transaction);
      if (state === view.state) return;
      view.updateState(state);
      refresh(state);
      if (!transaction.docChanged || rich.getAttribute('aria-pressed') !== 'true') return;
      currentText = state.doc.eq(initialDoc) ? initialText : serializer.serialize(state.doc);
      textarea.value = currentText;
      textarea.dispatchEvent(new Event('input', {bubbles: true}));
    },
  });

  function insertCitation(key: string) {
    if (rich.getAttribute('aria-pressed') === 'true') {
      view.dispatch(view.state.tr.insert(view.state.selection.to, nodes.citation.create({key})).scrollIntoView());
      view.focus();
    } else {
      textarea.setSelectionRange(textarea.selectionEnd, textarea.selectionEnd);
      replaceTextareaSelection(textarea, format.value === 'latex' ? `\\cite{${key}}` : `[@${key}]`);
    }
  }

  function setMode(mode: HTMLButtonElement) {
    const useRich = mode === rich;
    if (useRich) {
      if (currentText !== textarea.value) {
        initialText = currentText = textarea.value;
        const state = createState(initialText);
        initialDoc = state.doc;
        view.updateState(state);
      }
      refresh(view.state);
    } else {
      editor.querySelector<HTMLButtonElement>('[data-insert-citation]')!.disabled = false;
    }
    for (const button of modes) button.setAttribute('aria-pressed', String(mode === button));
    toggleElem(controls, useRich);
    toggleElem(surface, useRich);
    toggleElem(textarea, !useRich);
    toggleElem(warning, mode === source && needsSource(textarea.value));
    setLatex(mode === latex);
    const nextFormat = mode === latex ? 'latex' : 'markdown';
    if (format.value !== nextFormat) {
      format.value = nextFormat;
      format.dispatchEvent(new Event('input', {bubbles: true}));
    }
  }

  async function switchMode(target: HTMLButtonElement) {
    const changingFormat = (format.value === 'latex') !== (target === latex);
    if (changingFormat && textarea.value) {
      const toRich = target === rich;
      const modal = createConfirmModal({
        header: target.textContent.trim(),
        content: latex.getAttribute(toRich ? 'data-to-rich' : 'data-switch')!,
      });
      modal.querySelector('.ok')!.textContent = toRich ? source.textContent.trim() : latex.getAttribute('data-confirm');
      if (!await confirmModal(modal)) return;
      if (toRich) target = source;
    } else if (target === rich && currentText !== textarea.value && needsSource(textarea.value)) {
      const modal = createConfirmModal({header: rich.textContent.trim(), content: warning.textContent.trim()});
      modal.querySelector('.ok')!.textContent = rich.getAttribute('data-confirm');
      if (!await confirmModal(modal)) return;
    }
    setMode(target);
    if (target === rich) view.focus();
    else textarea.focus();
  }

  for (const button of buttons) {
    button.addEventListener('mousedown', (event) => event.preventDefault());
    button.addEventListener('click', () => {
      commands[button.getAttribute('data-command')!](view.state, view.dispatch);
      view.focus();
    });
  }
  block.addEventListener('change', () => {
    const level = Number(block.value);
    const change = level ? setBlockType(nodes.heading, {level}) : setBlockType(nodes.paragraph);
    change(view.state, view.dispatch);
    view.focus();
  });
  for (const button of modes) button.addEventListener('click', () => switchMode(button));
  textarea.addEventListener('input', () => {
    if (source.getAttribute('aria-pressed') === 'true') toggleElem(warning, needsSource(textarea.value));
  });
  function reload() {
    if (format.value === 'latex') {
      setMode(latex);
      placeLatexCaret(textarea);
    } else {
      setMode(needsSource(textarea.value) ? source : rich);
    }
  }
  textarea.addEventListener('ce-manuscript-import', reload);
  reload();
  hideElem(field.querySelector('.editor-loading')!);
  showElem(editor);
}
