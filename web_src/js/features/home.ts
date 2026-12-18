import {GET} from '../modules/fetch.ts';
import {registerGlobalInitFunc} from '../modules/observer.ts';
import {showErrorToast} from '../modules/toast.ts';
import {errorMessage} from '../modules/errors.ts';
import {parseDom} from '../utils.ts';

const paperHref = (item: Element) => item.querySelector('.item-title .name')!.getAttribute('href');

async function loadMorePapers(link: HTMLAnchorElement) {
  const list = document.querySelector('.home-paper-list > .flex-divided-list')!;
  link.classList.add('is-loading');
  try {
    const resp = await GET(link.href);
    if (!resp.ok) throw new Error(`${resp.status} ${resp.statusText}`);
    const page = parseDom(await resp.text(), 'text/html');
    // a paper published meanwhile shifts the pages, so the next one can repeat papers
    const shown = new Set(Array.from(list.children, paperHref));
    list.append(...Array.from(page.querySelectorAll('.home-paper-list > .flex-divided-list > .item')).filter((item) => !shown.has(paperHref(item))));
    const next = page.querySelector('.home-more-papers');
    if (next) link.replaceWith(next); else link.remove();
  } catch (err) {
    link.classList.remove('is-loading'); // stays clickable to retry
    showErrorToast(errorMessage(err));
  }
}

export function initHome() {
  registerGlobalInitFunc('initHomeMorePapers', (link: HTMLAnchorElement) => {
    const observer = new IntersectionObserver((entries) => {
      if (entries.every((entry) => !entry.isIntersecting)) return;
      observer.disconnect(); // after a failure only a click retries
      loadMorePapers(link);
    }, {rootMargin: '0px 0px 800px'});
    observer.observe(link);
    link.addEventListener('click', (e) => {
      e.preventDefault();
      loadMorePapers(link);
    });
  });
}
