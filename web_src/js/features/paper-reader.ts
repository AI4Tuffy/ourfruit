import {showElem} from '../utils/dom.ts';

export function initPaperReader(reader: HTMLElement) {
  const contents = reader.querySelector<HTMLElement>('.paper-contents')!;
  const list = contents.querySelector('ul')!;
  const discuss = reader.querySelector<HTMLAnchorElement>('[data-paper-discussion]');
  let tableNumber = 0;
  let figureNumber = 0;
  for (const element of reader.querySelectorAll<HTMLElement>('.paper-manuscript :is(h1[id], h2[id], h3[id], h4[id], h5[id], h6[id], table, figure, img)')) {
    if (element.tagName === 'IMG' && element.closest('figure')) continue;
    const isTable = element.tagName === 'TABLE';
    const isFigure = element.tagName === 'FIGURE' || element.tagName === 'IMG';
    if (isTable) {
      element.id ||= `paper-table-${++tableNumber}`;
    } else if (isFigure) {
      element.id ||= `paper-figure-${++figureNumber}`;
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
      const labelAttr = isTable ? 'data-table-label' : (isFigure ? 'data-figure-label' : 'data-section-label');
      action.textContent = discuss.getAttribute(labelAttr)!;
      action.className = 'paper-discuss-link';
      const anchor = element.tagName === 'IMG' && element.parentElement?.tagName === 'A' ? element.parentElement : element;
      anchor.after(action);
    }
    if ((isTable || isFigure) && location.hash === `#${element.id}`) element.scrollIntoView();
  }
  if (list.childElementCount) showElem(contents);
}
