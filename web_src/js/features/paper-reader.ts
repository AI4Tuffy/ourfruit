import {showModal} from '../modules/modal.ts';
import {scrollToAnchor} from '../markup/anchors.ts';
import {svg} from '../svg.ts';

export function initPaperReader(reader: HTMLElement) {
  // the contents list is rendered by the server, link targets carry the "user-content-" prefix only in the article
  for (const link of reader.querySelectorAll<HTMLAnchorElement>('.paper-contents a[href^="#"]')) {
    link.addEventListener('click', () => scrollToAnchor(link.getAttribute('href')!.substring(1)));
  }
  const discuss = reader.querySelector<HTMLAnchorElement>('[data-paper-discussion]');
  let targetHash = '';
  try {
    targetHash = decodeURIComponent(location.hash.slice(1));
  } catch {}
  const elements = reader.querySelectorAll<HTMLElement>('.paper-manuscript [data-paper-anchor]');
  for (const element of elements) {
    const kind = element.getAttribute('data-paper-anchor');
    const isTable = kind === 'table';
    const isFigure = kind === 'figure';
    if (discuss) {
      const action = document.createElement('a');
      const url = new URL(discuss.href);
      url.searchParams.set('section', element.id);
      action.href = url.href;
      const labelAttr = isTable ? 'data-table-label' : (isFigure ? 'data-figure-label' : 'data-section-label');
      const label = discuss.getAttribute(labelAttr)!;
      action.className = 'paper-discuss-link';
      if (isTable || isFigure) {
        action.textContent = label;
        const anchor = element.tagName === 'IMG' && element.parentElement?.tagName === 'A' ? element.parentElement : element;
        anchor.after(action);
      } else {
        action.innerHTML = svg('octicon-comment-discussion');
        action.setAttribute('aria-label', label);
        action.setAttribute('data-tooltip-content', label);
        element.append(action);
      }
      const count = element.getAttribute('data-discussion-count');
      if (count) action.append(` ${count}`);
    }
    if ((isTable || isFigure) && targetHash && targetHash === element.id) element.scrollIntoView();
  }
}

export function initPaperDiscussions() {
  // links from the reading page land here with this hash to start a discussion right away
  const dialog = document.querySelector<HTMLDialogElement>('dialog#new-discussion');
  if (dialog && location.hash === '#new-discussion') showModal(dialog);
}
