import {toggleElem} from '../utils/dom.ts';

export function appendReference(list: HTMLOListElement) {
  const template = list.parentElement!.querySelector<HTMLTemplateElement>('[data-source-template]')!;
  const row = template.content.firstElementChild!.cloneNode(true) as HTMLLIElement;
  list.append(row);
  return row;
}

export function initManuscriptFields(fields: HTMLElement) {
  const list = fields.querySelector<HTMLOListElement>('.paper-source-list')!;
  const add = fields.querySelector<HTMLButtonElement>('[data-add-source]')!;
  const marker = fields.querySelector<HTMLInputElement>('[name="reference_order"]')!;
  const inputs = () => Array.from(list.querySelectorAll<HTMLInputElement | HTMLSelectElement>('input, select'));
  const original = inputs().map((el) => el.value);

  function refresh() {
    const current = inputs().map((el) => el.value);
    // Added and removed rows are not tracked by the form's original field list.
    marker.value = JSON.stringify(current) === JSON.stringify(original) ? '' : 'changed';
    marker.dispatchEvent(new Event('input', {bubbles: true}));
    list.dispatchEvent(new Event('ce-references-changed'));
  }

  function showPaperOptions(input: HTMLInputElement) {
    const external = /^(?:10\.\d+\/|doi:|arxiv:|\d{4}\.\d+|(?:https?:\/\/)?(?:(?:dx\.)?doi|(?:www\.)?arxiv)\.org\/)/i.test(input.value.trim());
    toggleElem(input.closest('li')!.querySelector('.paper-source-relation')!, !external);
  }

  for (const input of list.querySelectorAll<HTMLInputElement>('input[name="cite"]')) showPaperOptions(input);
  add.addEventListener('click', () => {
    const row = appendReference(list);
    row.querySelector('input')!.focus();
    refresh();
  });
  list.addEventListener('input', (event) => {
    const input = event.target as HTMLInputElement;
    if (input.name === 'cite') {
      input.closest('li')!.querySelector<HTMLInputElement>('[name="cite_version"]')!.value = '';
      showPaperOptions(input);
    }
    refresh();
  });
  list.addEventListener('click', (event) => {
    const row = (event.target as Element).closest('[data-remove-source]')?.closest('li');
    if (!row) return;
    const next = row.nextElementSibling ?? row.previousElementSibling;
    row.remove();
    (next?.querySelector('input') ?? add).focus();
    refresh();
  });
  fields.addEventListener('invalid', () => {
    fields.closest('form')!.querySelector<HTMLButtonElement>('button[data-tab="write"]:not(.active)')?.click();
  }, {capture: true});
}
