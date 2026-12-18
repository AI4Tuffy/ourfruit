import {initManuscriptEditor} from './manuscript-editor.ts';
import {initManuscriptFields} from './manuscript-fields.ts';
import {needsSource, parseManuscript, serializer} from './manuscript-markdown.ts';

afterEach(() => {
  vi.restoreAllMocks();
  document.body.replaceChildren();
});

function setupEditor(value = '', initialFormat = 'markdown') {
  document.body.innerHTML = `
    <form>
    <input type="hidden" name="paper_body_format">
    <div class="paper-source-fields"><ol class="paper-source-list"></ol>
      <div data-unmatched-citations><strong></strong></div>
      <template data-source-template><li><input name="cite"><input name="cite_key"><input name="cite_version"><select class="paper-source-relation"></select></li></template>
      <button type="button" data-add-source></button><input name="reference_order">
    </div>
    <div class="paper-body-editor">
      <button type="button" data-insert-citation></button>
      <template data-citation-picker><dialog class="modal-dialog">
        <div class="header"></div><input><div data-citation-results></div>
        <div><select><option></option></select><p data-passage-preview></p></div>
        <p data-citation-status></p><div class="actions"><button class="ok"></button></div>
      </dialog></template>
      <div class="paper-editor-controls"><select></select><button data-command="undo"></button></div>
      <div class="paper-latex-controls">
        <div class="paper-latex-commands"><button data-latex="section"></button><button data-latex="inline"></button></div>
        <button data-latex-preview></button><button data-latex-edit></button>
      </div>
      <div class="paper-latex-hint"><button data-latex="outline" data-outline="Introduction|Results"></button></div>
      <div class="paper-latex-preview"></div><div class="paper-latex-error"></div>
      <button data-mode="rich">Rich text</button><button data-mode="source">Markdown</button>
      <button data-mode="latex" data-switch="Keep text?" data-to-rich="Use Markdown first" data-confirm="Continue">LaTeX</button>
      <div class="paper-editor-surface"></div><div class="paper-editor-warning"></div>
    </div>
    <textarea data-manuscript="Manuscript"></textarea><div class="editor-loading"></div></form>
  `;
  for (const button of document.querySelectorAll('button')) button.type = 'button';
  initManuscriptFields(document.querySelector('.paper-source-fields')!);
  const textarea = document.querySelector('textarea')!;
  const format = document.querySelector('input')!;
  format.value = initialFormat;
  textarea.value = value;
  initManuscriptEditor(textarea);
  return {textarea, format};
}

function click(selector: string) {
  document.querySelector<HTMLButtonElement>(selector)!.click();
}

test('imported manuscript tables edit in place and preserve source until a cell changes', async () => {
  const {textarea} = setupEditor();
  const source = '## 结果\n\n| 组别 | 样本 | 完成率 |\n| --- | --- | --- |\n| 分段阅读 | 20 | 90% |\n';
  textarea.value = source;
  textarea.dispatchEvent(new Event('ce-manuscript-import'));
  const editor = document.querySelector('.paper-editor-surface')!;
  expect(editor.classList.contains('tw-hidden')).toBe(false);
  expect(editor.querySelector('th')!.textContent).toBe('组别');
  expect(textarea.value).toBe(source);
  editor.querySelector('td:last-child')!.textContent = '95%';
  await vi.waitFor(() => expect(textarea.value).toContain('| 分段阅读 | 20 | 95% |'));
  click('[data-command="undo"]');
  expect(textarea.value).toBe(source);
});

test('LaTeX commands wrap the selection and the outline leaves existing text in place', () => {
  const {textarea, format} = setupEditor();
  click('[data-mode="latex"]');
  expect(format.value).toBe('latex');
  textarea.value = 'Results';
  textarea.select();
  click('[data-latex="section"]');
  expect(textarea.value).toBe('\\section{Results}\n\n');
  textarea.value = 'x = y';
  textarea.select();
  click('[data-latex="inline"]');
  expect(textarea.value).toBe('\\(x = y\\)');
  expect(textarea.value.slice(textarea.selectionStart, textarea.selectionEnd)).toBe('x = y');
  textarea.select();
  click('[data-latex="outline"]');
  expect(textarea.value).toBe('\\(x = y\\)\n\n\\section{Introduction}\n\n\\section{Results}\n\n');
});

test('switching out of LaTeX requires confirmation and keeps raw source out of rich text', async () => {
  const original = '\\section{One}\n\n% preserve comments\n\\custom{a_b}\n';
  const {textarea, format} = setupEditor(original, 'latex');
  expect(document.querySelector('[data-mode="latex"]')!.getAttribute('aria-pressed')).toBe('true');
  click('[data-mode="source"]');
  click('dialog .cancel');
  expect(format.value).toBe('latex');
  click('[data-mode="rich"]');
  expect(document.querySelector('dialog .content')!.textContent).toBe('Use Markdown first');
  click('dialog .ok');
  await vi.waitFor(() => expect(format.value).toBe('markdown'));
  expect(document.querySelector('[data-mode="source"]')!.getAttribute('aria-pressed')).toBe('true');
  expect(document.querySelector('.ProseMirror')!.textContent).toBe('');
  expect(textarea.value).toBe(original);
});

test('LaTeX import and inline preview preserve source and react to failed previews', async () => {
  const {textarea, format} = setupEditor();
  const original = '\\begin{document}\n\\maketitle\n\\begin{abstract}Test\\end{abstract}\n\\section{Methods}\n\\[x+y\\]\n\\end{document}';
  textarea.value = original;
  format.value = 'latex';
  textarea.dispatchEvent(new Event('ce-manuscript-import'));
  expect(textarea.selectionStart).toBe(original.indexOf('\\section'));
  const request = vi.spyOn(window, 'fetch').mockResolvedValueOnce(new Response('<div class="markup">Methods</div>'))
    .mockResolvedValueOnce(Response.json({errorMessage: 'Source too large'}, {status: 413}));
  click('[data-latex-preview]');
  await vi.waitFor(() => expect(document.querySelector('.paper-latex-preview .markup')!.textContent).toBe('Methods'));
  expect(request.mock.calls[0][0]).toBe('/repo/create/latex-preview');
  expect((request.mock.calls[0][1]!.body as URLSearchParams).get('paper_body')).toBe(original);
  expect(textarea.classList.contains('tw-hidden')).toBe(true);
  click('[data-latex-edit]');
  expect(textarea.classList.contains('tw-hidden')).toBe(false);
  click('[data-latex-preview]');
  await vi.waitFor(() => expect(document.querySelector('.paper-latex-error')!.classList.contains('tw-hidden')).toBe(false));
  expect(document.querySelector('.paper-latex-error')!.textContent).toBe('Source too large');
  expect(textarea.value).toBe(original);
});

test('table formatting, alignment, escaped pipes and the surrounding manuscript round trip together', () => {
  const markdown = '# Results\n\nGroup | Outcome | Value\n:--- | :---: | ---:\nA\\|B | **Count** | 12\nC | *Rate* | 90%\n| - | - | - |\n\n> Note\n\n* One\n* Two';
  expect(needsSource(markdown)).toBe(false);
  const doc = parseManuscript(markdown);
  expect(doc.child(1).type.name).toBe('table');
  expect(doc.child(1).child(1).firstChild!.textContent).toBe('A|B');
  const output = serializer.serialize(doc);
  expect(output).toContain('| :--- | :---: | ---: |');
  expect(parseManuscript(output).eq(doc)).toBe(true);
});

test('irregular tables and unsupported manuscript extensions stay in source mode', () => {
  const ragged = '| A | B |\n| --- | --- |\n| 1 | 2 | Important |';
  expect(needsSource(ragged)).toBe(true);
  expect(parseManuscript(ragged).textContent).toContain('Important');
  for (const source of ['![figure](test.png)', 'note[^1]', '$x^2$', '<table></table>']) expect(needsSource(source)).toBe(true);
});

test('insert and reuse a citation across rich text and Markdown', async () => {
  const {textarea} = setupEditor();
  click('[data-insert-citation]');
  const search = document.querySelector<HTMLInputElement>('dialog input')!;
  search.value = '10.1000/sample';
  search.dispatchEvent(new Event('input'));
  await vi.waitFor(() => expect(document.querySelector<HTMLButtonElement>('dialog .ok')!.disabled).toBe(false));
  click('dialog .ok');
  expect(textarea.value).toBe('[@ref1]');
  expect(document.querySelector('[data-cite]')!.textContent).toBe('[1]');
  click('[data-mode="source"]');
  click('[data-insert-citation]');
  click('dialog .paper-suggest-item');
  click('dialog .ok');
  expect(textarea.value).toBe('[@ref1][@ref1]');
  expect(document.querySelectorAll('[name="cite"]')).toHaveLength(1);
  click('[data-mode="rich"]');
  expect(document.querySelector('.ProseMirror')!.textContent).toBe('[1][1]');
  const text = 'Study [@key+p3].\n\nAnother finding [@key+p4]. See `[@key]` and [@user](https://example.org).';
  expect(serializer.serialize(parseManuscript(text))).toBe(text);
});
