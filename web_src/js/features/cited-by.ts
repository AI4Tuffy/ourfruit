import {toggleElem} from '../utils/dom.ts';

export function initCitedBy(root: HTMLElement) {
  const search = root.querySelector<HTMLInputElement>('input[type="search"]')!;
  const order = root.querySelector<HTMLSelectElement>('select')!;
  const list = root.querySelector<HTMLElement>('.citation-list')!;
  const count = root.querySelector<HTMLElement>('.citation-result-count')!;
  const empty = root.querySelector<HTMLElement>('[data-no-matches]')!;
  const showAll = root.querySelector<HTMLButtonElement>('[data-show-all]')!;
  const filters = root.querySelectorAll<HTMLButtonElement>('.citation-filter');
  const arcs = root.querySelectorAll<SVGCircleElement>('.citation-donut circle');
  const papers = Array.from(list.querySelectorAll<HTMLElement>('.citing-paper'), (el) => ({
    el,
    relation: el.getAttribute('data-relation')!,
    published: Number(el.getAttribute('data-published')),
    text: Array.from(el.querySelectorAll('h3, .citation-authors, .citation-repo'), (part) => part.textContent).join(' ').toLowerCase(),
  }));
  let relation = '';

  function filter() {
    const query = search.value.trim().toLowerCase();
    let visible = 0;
    for (const paper of papers) {
      const match = (!relation || relation === paper.relation) && paper.text.includes(query);
      toggleElem(paper.el, match);
      if (match) visible++;
    }
    count.textContent = query || relation ? String(visible) : '';
    toggleElem(showAll, Boolean(query || relation));
    toggleElem(empty, !visible);
    toggleElem(list, visible > 0);
  }

  function selectRelation(next: string) {
    relation = next === relation ? '' : next;
    for (const button of filters) button.ariaPressed = String(button.getAttribute('data-relation') === relation);
    for (const arc of arcs) arc.classList.toggle('dimmed', Boolean(relation) && arc.getAttribute('data-relation') !== relation);
    filter();
  }

  for (const control of [...filters, ...arcs]) {
    control.addEventListener('click', () => selectRelation(control.getAttribute('data-relation')!));
  }
  function clearFilters() {
    search.value = '';
    selectRelation('');
  }
  showAll.addEventListener('click', clearFilters);
  empty.querySelector('button')!.addEventListener('click', () => {
    clearFilters();
    search.focus();
  });
  search.addEventListener('input', filter);
  function sort() {
    const direction = order.value === 'latest' ? -1 : 1;
    const sorted = order.value === 'type' ? papers : papers.toSorted((a, b) => direction * (a.published - b.published));
    list.replaceChildren(...sorted.map((paper) => paper.el));
  }
  order.addEventListener('change', sort);
  if (order.value !== 'type') sort();
  if (search.value) filter();
}
