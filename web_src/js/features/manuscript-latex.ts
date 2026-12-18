import {POST} from '../modules/fetch.ts';
import {hideElem, showElem, toggleElem} from '../utils/dom.ts';
import {replaceTextareaSelection, EventEditorContentChanged} from './comp/EditorMarkdown.ts';

const delimiters: Record<string, [string, string]> = {
  section: ['\\section{', '}'],
  subsection: ['\\subsection{', '}'],
  inline: ['\\(', '\\)'],
  display: ['\\[\n', '\n\\]'],
};

export function placeLatexCaret(textarea: HTMLTextAreaElement) {
  // Imported source otherwise puts the caret after \end{document}.
  const source = textarea.value;
  const start = source.indexOf('\\begin{document}');
  let caret = 0;
  if (start >= 0) {
    for (const marker of ['\\end{abstract}', '\\maketitle', '\\begin{document}']) {
      const index = source.indexOf(marker, start);
      if (index < 0) continue;
      caret = index + marker.length;
      if (source[caret] === '\n') caret++;
      break;
    }
  }
  textarea.setSelectionRange(caret, caret);
  textarea.scrollTop = 0;
}

function insertCommand(textarea: HTMLTextAreaElement, button: HTMLButtonElement) {
  const command = button.getAttribute('data-latex')!;
  const {selectionStart, selectionEnd, value} = textarea;
  const outline = command === 'outline';
  const start = outline ? selectionEnd : selectionStart;
  const selected = value.slice(start, selectionEnd);
  let [before, after] = outline ? ['', ''] : delimiters[command];
  if (outline) {
    const sections = button.getAttribute('data-outline')!.split('|').map((title) => `\\section{${title}}\n\n`);
    before = sections[0];
    after = sections.slice(1).join('');
    textarea.setSelectionRange(start, start);
  }
  if (command !== 'inline') {
    if (start && value[start - 1] !== '\n') before = `\n\n${before}`;
    if (!outline && value[selectionEnd] !== '\n') after += '\n\n';
  }
  replaceTextareaSelection(textarea, before + selected + after);
  textarea.setSelectionRange(start + before.length, start + before.length + selected.length);
}

export function initLatexTools(editor: HTMLElement, textarea: HTMLTextAreaElement) {
  const controls = editor.querySelector<HTMLElement>('.paper-latex-controls')!;
  const commands = controls.querySelector<HTMLElement>('.paper-latex-commands')!;
  const preview = controls.querySelector<HTMLButtonElement>('[data-latex-preview]')!;
  const edit = controls.querySelector<HTMLButtonElement>('[data-latex-edit]')!;
  const panel = editor.querySelector<HTMLElement>('.paper-latex-preview')!;
  const error = editor.querySelector<HTMLElement>('.paper-latex-error')!;
  const defaultError = error.textContent;
  const hint = editor.querySelector<HTMLElement>('.paper-latex-hint')!;
  const firstSection = hint.querySelector('[data-outline]')!.getAttribute('data-outline')!.split('|')[0];
  const placeholder = textarea.placeholder;
  let active = false;
  let request: AbortController | null = null;

  function showPreview(visible: boolean) {
    toggleElem(commands, !visible);
    toggleElem(editor.querySelector('[data-insert-citation]')!, !visible);
    toggleElem(preview, !visible);
    toggleElem(edit, visible);
    toggleElem(hint, active && !visible);
    toggleElem(panel, visible);
    if (active) toggleElem(textarea, !visible);
  }

  function reset() {
    request?.abort();
    request = null;
    preview.disabled = !textarea.value.trim();
    preview.classList.remove('is-loading');
    hideElem(error);
    panel.replaceChildren();
    showPreview(false);
  }

  async function render() {
    const controller = new AbortController();
    let errorMessage = defaultError;
    request = controller;
    preview.disabled = true;
    preview.classList.add('is-loading');
    hideElem(error);
    try {
      const data = new URLSearchParams({paper_body: textarea.value});
      for (const input of textarea.form!.querySelectorAll<HTMLInputElement>('[name="cite_key"]')) data.append('cite_key', input.value.trim());
      const response = await POST(`${window.config.appSubUrl}/repo/create/latex-preview`, {
        data,
        signal: AbortSignal.any([controller.signal, AbortSignal.timeout(30000)]),
      });
      if (response.status === 413) errorMessage = (await response.json()).errorMessage || defaultError;
      if (!response.ok || response.redirected) throw new Error(response.statusText);
      const html = await response.text();
      if (controller.signal.aborted) return;
      panel.innerHTML = html;
      showPreview(true);
      edit.focus();
    } catch {
      if (!controller.signal.aborted) {
        error.textContent = errorMessage;
        showElem(error);
      }
    } finally {
      if (request === controller) {
        request = null;
        preview.disabled = false;
        preview.classList.remove('is-loading');
      }
    }
  }

  for (const button of editor.querySelectorAll<HTMLButtonElement>('[data-latex]')) {
    button.addEventListener('mousedown', (event) => event.preventDefault());
    button.addEventListener('click', () => insertCommand(textarea, button));
  }
  textarea.addEventListener(EventEditorContentChanged, () => textarea.dispatchEvent(new Event('input', {bubbles: true})));
  textarea.addEventListener('input', () => {
    if (!active) return;
    if (request) reset();
    preview.disabled = !textarea.value.trim();
    hideElem(error);
  });
  preview.addEventListener('click', render);
  edit.addEventListener('click', () => {
    reset();
    textarea.focus();
  });

  return (enabled: boolean) => {
    active = enabled;
    textarea.placeholder = active ? `\\section{${firstSection}}` : placeholder;
    toggleElem(controls, active);
    reset();
  };
}
