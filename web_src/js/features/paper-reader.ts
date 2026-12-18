import {GET} from '../modules/fetch.ts';
import {toggleElem} from '../utils/dom.ts';
import {showModal} from '../modules/modal.ts';
import {scrollToAnchor} from '../markup/anchors.ts';
import {svg} from '../svg.ts';

export function initPaperComparison(root: HTMLElement) {
  const groups: HTMLElement[][] = [];
  for (const element of root.querySelectorAll<HTMLElement>('[data-paper-change]')) {
    const index = Number(element.getAttribute('data-paper-change')) - 1;
    (groups[index] ||= []).push(element);
  }

  const navigation = root.querySelector<HTMLElement>('[data-change-navigation]')!;
  const position = navigation.querySelector('[data-change-position]');
  let current = -1;
  function jump(index: number) {
    if (current >= 0) {
      for (const element of groups[current]) element.classList.remove('is-current-change');
    }
    current = index;
    for (const element of groups[current]) element.classList.add('is-current-change');
    if (position) position.textContent = `${current + 1} / ${groups.length}`;
    groups[current][0].scrollIntoView({block: 'center', inline: 'nearest'});
  }
  navigation.querySelector('[data-change-prev]')?.addEventListener('click', () => jump(current > 0 ? current - 1 : groups.length - 1));
  navigation.querySelector('[data-change-next]')!.addEventListener('click', () => jump((current + 1) % groups.length));
  toggleElem(navigation, true);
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

export function initPaperDialog(dialog: HTMLDialogElement) {
  const topicType = dialog.querySelector<HTMLSelectElement>('select[name="topic_type"]');
  if (topicType) {
    const edit = dialog.querySelector<HTMLElement>('[data-suggested-edit]')!;
    const syncEdit = () => {
      const suggested = topicType.value === 'suggested_edit';
      toggleElem(edit, suggested);
      edit.querySelector<HTMLTextAreaElement>('[name="original_text"]')!.required = suggested;
    };
    topicType.addEventListener('change', syncEdit);
    syncEdit();
  }
  const discussion = dialog.querySelector<HTMLInputElement>('input[name="discussion_index"]');
  if (discussion) {
    const evidence = dialog.querySelector<HTMLInputElement>('input[name="evidence_url"]')!;
    const syncEvidence = () => {
      evidence.required = !discussion.value;
    };
    discussion.addEventListener('input', syncEvidence);
    syncEvidence();
  }
  if (location.hash === `#${dialog.id}`) showModal(dialog);
}

export function initReadingCitations(references: HTMLElement) {
  const article = references.previousElementSibling!;
  if (!article.matches('.paper-manuscript')) return;
  const scope = article.getAttribute('data-anchor-scope');
  const prefix = scope ? `${scope}-` : '';
  const items = references.querySelectorAll<HTMLElement>('ol > li');
  async function getChanges(path: string): Promise<Record<string, string>> {
    const response = await GET(path);
    if (!response.ok || response.redirected) throw new Error(response.statusText);
    return response.json();
  }

  async function showChange(request: Promise<Record<string, string>>, paragraph: string, badge: HTMLElement, original: HTMLElement) {
    badge.hidden = true;
    try {
      const status = (await request)[paragraph];
      if (!status) {
        badge.remove();
        return;
      }
      badge.textContent = references.getAttribute(`data-${status}`);
    } catch {
      badge.textContent = references.getAttribute('data-review');
    }
    badge.hidden = false;
    badge.classList.add('changed');
    original.after(badge.cloneNode(true));
  }

  const totals = new Map<HTMLElement, number>();
  const checks = new Map<HTMLElement, Promise<Record<string, string>>>();
  for (const link of article.querySelectorAll<HTMLAnchorElement>('a[href^="#"]')) {
    const match = /(?:^#|-)paper-ref-(\d+)(?:-p(\d+))?$/.exec(link.hash);
    if (!match) continue;
    const [, number, paragraph] = match;
    const item = items[Number(number) - 1];
    if (!item || link.textContent !== `[${number}]`) continue;
    const source = item.querySelector<HTMLAnchorElement>('a')!;
    item.id ||= `${prefix}paper-ref-${number}`;
    link.href = `#${item.id}`;
    link.classList.add('paper-cite');
    link.setAttribute('aria-label', `[${number}] ${source.textContent.trim()}`);
    link.setAttribute('data-tooltip-content', [source.textContent.trim(), item.getAttribute('data-authors'), item.getAttribute('data-summary')].filter(Boolean).join('\n'));
    let back = item.querySelector<HTMLElement>('.paper-cite-backlinks');
    if (!back) {
      back = document.createElement('div');
      back.className = 'paper-cite-backlinks flex-text-block tw-flex-wrap tw-text-sm';
      back.textContent = references.getAttribute('data-backlinks');
      item.append(back);
    }
    const index = (totals.get(item) ?? 0) + 1;
    totals.set(item, index);
    link.id = `${prefix}paper-cite-${number}-${index}`;
    const jump = document.createElement('a');
    jump.className = 'paper-cite-return';
    jump.href = `#${link.id}`;
    jump.textContent = `↩ ${index}`;
    jump.setAttribute('aria-label', `${references.getAttribute('data-backlinks')} ${index}`);
    const occurrence = document.createElement('span');
    occurrence.className = 'tw-whitespace-nowrap';
    occurrence.append(jump);
    back.append(occurrence);
    const paper = item.getAttribute('data-paper-link');
    if (!paper) continue;
    const badge = item.querySelector<HTMLElement>('.citation-status')?.cloneNode(true) as HTMLElement | undefined;
    if (badge) {
      const marker = document.createElement('span');
      marker.className = 'tw-whitespace-nowrap';
      link.replaceWith(marker);
      marker.append(link, badge);
    }
    if (!paragraph) continue;
    const original = document.createElement('a');
    original.href = `${source.href}#paper-passage-${paragraph}`;
    original.textContent = references.getAttribute('data-original');
    jump.after(' · ', original);
    const compare = item.getAttribute('data-compare');
    if (!(badge instanceof HTMLAnchorElement) || !compare) continue;
    badge.hash = `user-content-original-paper-passage-${paragraph}`;
    const revision = item.getAttribute('data-revision');
    if (!checks.has(item)) {
      checks.set(item, getChanges(`${paper}/citations/passages?revision=${revision}&compare=${compare}`));
    }
    showChange(checks.get(item)!, paragraph, badge, original);
  }
}
