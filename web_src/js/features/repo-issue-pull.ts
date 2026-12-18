import {GET} from '../modules/fetch.ts';
import {getAttachedTippyInstance} from '../modules/tippy.ts';
import {addDelegatedEventListener, createElementFromHTML, activePageTimerRefresh} from '../utils/dom.ts';

const reloadingIntervalAttr = 'data-pull-merge-box-reloading-interval';

class PullMergeBox {
  private readonly el: HTMLElement;
  constructor(el: HTMLElement) {
    this.el = el;
  }

  init() {
    addDelegatedEventListener(this.el, 'click', '[data-kind]', (toggle) => {
      toggle.setAttribute('aria-expanded', String(toggle.getAttribute('aria-expanded') !== 'true'));
    });
    activePageTimerRefresh({
      interval: () => this.el.isConnected ? Number(this.el.getAttribute(reloadingIntervalAttr)) : 0,
      callback: () => this.refresh(),
    });
  }

  private isBusy() {
    return Boolean(document.querySelector('dialog[open]') || this.el.querySelector(
      ':focus:not([data-kind]), [aria-haspopup][aria-expanded="true"], [data-fetch-is-loading], input:checked'));
  }

  private async refresh() {
    if (this.isBusy()) return;
    const pullLink = this.el.getAttribute('data-pull-link')!;
    const resp = await GET(`${pullLink}/merge_box`);
    if (!resp.ok) return;
    const respText = (await resp.text()).trim();
    if (this.isBusy()) return;
    const newEl = createElementFromHTML(respText);
    const newToggles = new Map([...newEl.querySelectorAll<HTMLElement>('[data-kind]')].map((toggle) => [toggle.getAttribute('data-kind'), toggle]));
    let focusedToggle: HTMLElement | undefined;
    for (const toggle of this.el.querySelectorAll('[data-kind]')) {
      const newToggle = newToggles.get(toggle.getAttribute('data-kind'));
      newToggle?.setAttribute('aria-expanded', toggle.getAttribute('aria-expanded')!);
      if (toggle === document.activeElement) focusedToggle = newToggle;
    }
    const scrollTop = this.el.querySelector<HTMLElement>('.merge-box-checks-body')?.scrollTop;
    const oldElements = this.el.querySelectorAll('*');
    for (const oldElement of oldElements) getAttachedTippyInstance(oldElement)?.destroy();
    this.el.replaceChildren(...newEl.childNodes);
    focusedToggle?.focus({preventScroll: true});
    this.el.setAttribute(reloadingIntervalAttr, newEl.getAttribute(reloadingIntervalAttr) ?? '0');
    if (scrollTop) this.el.querySelector<HTMLElement>('.merge-box-checks-body')?.scrollTo({top: scrollTop, behavior: 'instant'});
  }
}

export function initRepoPullMergeBox(el: HTMLElement) {
  return new PullMergeBox(el).init();
}
