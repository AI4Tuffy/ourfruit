import {showElem} from '../utils/dom.ts';

export function initPaperReader(reader: HTMLElement) {
  const contents = reader.querySelector<HTMLElement>('.paper-contents')!;
  const list = contents.querySelector('ul')!;
  const discuss = reader.querySelector<HTMLAnchorElement>('[data-paper-discussion]');
  let tableNumber = 0;
  for (const element of reader.querySelectorAll<HTMLElement>('.paper-manuscript :is(h1[id], h2[id], h3[id], h4[id], h5[id], h6[id], table)')) {
    const isTable = element.tagName === 'TABLE';
    if (isTable) {
      element.id ||= `paper-table-${++tableNumber}`;
    } else {
      const item = document.createElement('li');
      const link = document.createElement('a');
      link.href = `#${encodeURIComponent(element.id)}`;
      link.textContent = element.textContent;
      item.append(link);
      list.append(item);
    }
    if (discuss) {
      const action = document.createElement('a');
      const url = new URL(discuss.href);
      url.searchParams.set('section', element.id);
      action.href = url.href;
      action.textContent = discuss.getAttribute(isTable ? 'data-table-label' : 'data-section-label')!;
      action.className = 'paper-discuss-link';
      element.after(action);
    }
    if (isTable && location.hash === `#${element.id}`) element.scrollIntoView();
  }
  if (list.childElementCount) showElem(contents);
}
