import {POST} from '../modules/fetch.ts';
import {showElem, hideElem} from '../utils/dom.ts';
import {confirmModal} from './comp/ConfirmModal.ts';

type ImportedManuscript = {
  body: string;
  title?: string;
  authors?: string[];
  abstract?: string;
  errorMessage?: string;
};

function fillEmptyDetails(form: HTMLFormElement, manuscript: ImportedManuscript) {
  const fill = (name: string, value?: string) => {
    const field = form.elements.namedItem(name) as HTMLInputElement | HTMLTextAreaElement;
    if (!value || field.value.trim() || (field.maxLength > 0 && value.length > field.maxLength)) return;
    field.value = value;
    field.dispatchEvent(new Event('input', {bubbles: true}));
  };
  fill('paper_title', manuscript.title);
  if (form.elements.namedItem('paper_authors')) fill('paper_authors', manuscript.authors?.join('\n'));
  fill('paper_abstract', manuscript.abstract);
}

export async function initManuscriptBody(root: HTMLElement) {
  const textarea = root.querySelector<HTMLTextAreaElement>('[data-manuscript]')!;
  const format = root.querySelector<HTMLInputElement>('[name="paper_body_format"]')!;
  const fileInput = root.querySelector<HTMLInputElement>('input[type="file"]')!;
  const formats = fileInput.accept;
  const button = root.querySelector<HTMLButtonElement>('[data-import-body]')!;
  const status = root.querySelector<HTMLElement>('[data-import-status]')!;
  const form = textarea.form!;
  const latexButton = form.querySelector<HTMLButtonElement>('[data-import-latex]');
  const latexStatus = form.querySelector<HTMLElement>('[data-latex-status]');

  async function importFile(file: File) {
    const fromDetails = fileInput.accept === '.tex';
    const trigger = fromDetails ? latexButton! : button;
    const messageBox = fromDetails ? latexStatus! : status;
    function report(message: string, error = true) {
      messageBox.classList.toggle('negative', error);
      messageBox.textContent = message;
      showElem(messageBox);
    }
    hideElem(messageBox);
    const extension = file.name.split('.').pop()!.toLowerCase();
    if (!fileInput.accept.split(',').includes(`.${extension}`)) return report(fileInput.getAttribute('data-invalid')!);
    if (file.size > 8 * 1024 * 1024) return report(fileInput.getAttribute('data-limit')!);
    if (textarea.value.trim() && !await confirmModal({header: trigger.textContent.trim(), content: fileInput.getAttribute('data-confirm')!})) return;

    trigger.classList.add('is-loading');
    form.inert = true;
    try {
      const response = await POST(`${window.config.appSubUrl}/repo/create/import?format=${extension}`, {
        headers: {'Content-Type': 'application/octet-stream'}, body: file, signal: AbortSignal.timeout(60000),
      });
      const manuscript: ImportedManuscript = await response.json();
      if (!response.ok || !manuscript.body) return report(manuscript.errorMessage || fileInput.getAttribute('data-error')!);
      const isLaTeX = extension === 'tex';
      if (isLaTeX && latexButton) fillEmptyDetails(form, manuscript);
      hideElem(status);
      if (latexStatus) hideElem(latexStatus);
      format.value = isLaTeX ? 'latex' : 'markdown';
      const eol = root.querySelector<HTMLInputElement>('[name="paper_body_eol"]')!;
      eol.value = manuscript.body.includes('\r\n') ? 'crlf' : 'lf';
      textarea.value = manuscript.body;
      textarea.dispatchEvent(new Event('ce-manuscript-import'));
      textarea.dispatchEvent(new Event('input', {bubbles: true}));
      report(fileInput.getAttribute(isLaTeX ? 'data-latex-result' : 'data-result')!, false);
    } catch {
      report(fileInput.getAttribute('data-error')!);
    } finally {
      form.inert = false;
      trigger.classList.remove('is-loading');
    }
  }

  function choose(accept: string) {
    fileInput.accept = accept;
    fileInput.click();
  }
  latexButton?.addEventListener('click', () => choose('.tex'));
  button.addEventListener('click', () => choose(formats));
  fileInput.addEventListener('change', () => {
    const file = fileInput.files![0];
    fileInput.value = '';
    if (file) importFile(file);
  });
  try {
    const {initManuscriptEditor} = await import('./manuscript-editor.ts');
    initManuscriptEditor(textarea);
  } catch (err) {
    console.error(err);
    hideElem(root.querySelectorAll('.paper-body-editor, .editor-loading'));
    showElem(textarea);
  }
}
