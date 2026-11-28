import {showModal} from '../modules/modal.ts';
import {scrollToAnchor} from '../markup/anchors.ts';
import {svg} from '../svg.ts';

function isStandaloneImage(img: HTMLElement): boolean {
  if (img.classList.contains('emoji') || img.closest('figure, table, h1, h2, h3, h4, h5, h6')) return false;
  const wrapper = img.parentElement?.tagName === 'A' ? img.parentElement : img;
  const container = wrapper.parentElement;
  if (!container) return true;
  for (const node of container.childNodes) {
    if (node === wrapper) continue;
    if (node.nodeType === Node.TEXT_NODE && node.textContent?.trim()) return false;
    if (node.nodeType === Node.ELEMENT_NODE && (node as Element).tagName !== 'BR') return false;
  }
  return true;
}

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
  const elements = reader.querySelectorAll<HTMLElement>('.paper-manuscript :is(h1[id], h2[id], h3[id], h4[id], h5[id], h6[id], table, figure, img)');

  let tableNumber = 0;
  let figureNumber = 0;
  for (const element of elements) {
    if (element.tagName === 'IMG' && !isStandaloneImage(element)) continue;
    const isTable = element.tagName === 'TABLE';
    const isFigure = element.tagName === 'FIGURE' || element.tagName === 'IMG';
    if (isTable) {
      element.id ||= `paper-table-${++tableNumber}`;
    } else if (isFigure) {
      element.id ||= `paper-figure-${++figureNumber}`;
    }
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
    }
    if ((isTable || isFigure) && targetHash && targetHash === element.id) element.scrollIntoView();
  }
}

export function initPaperDiscussions() {
  // links from the reading page land here with this hash to start a discussion right away
  const dialog = document.querySelector<HTMLDialogElement>('dialog#new-discussion');
  if (dialog && location.hash === '#new-discussion') showModal(dialog);
}
