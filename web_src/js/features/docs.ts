import {registerGlobalInitFunc} from '../modules/observer.ts';
import {scrollToAnchor} from '../markup/anchors.ts';

function initDocsPage(page: HTMLElement) {
  const links = Array.from(page.querySelectorAll<HTMLAnchorElement>('.docs-toc a'));
  if (!links.length) return;
  // the contents list is rendered by the server, link targets carry the "user-content-" prefix only in the article
  const fragments = links.map((link) => link.getAttribute('href')!.substring(1));
  const headings = fragments.map((fragment) => document.querySelector(`#${CSS.escape(`user-content-${decodeURIComponent(fragment)}`)}`)!);
  let clicked = -1; // headings near the page end can't scroll to the top, so a clicked one stays current until the reader scrolls
  let frame = 0;
  const markCurrent = () => {
    frame = 0;
    let current = 0;
    for (const [index, heading] of headings.entries()) {
      if (heading.getBoundingClientRect().top < window.innerHeight / 4) current = index;
    }
    if (window.scrollY + window.innerHeight >= document.documentElement.scrollHeight - 1) current = headings.length - 1;
    if (clicked >= 0) current = clicked;
    for (const [index, link] of links.entries()) link.classList.toggle('active', index === current);
  };
  for (const [index, link] of links.entries()) {
    link.addEventListener('click', () => {
      clicked = index;
      scrollToAnchor(fragments[index]);
      markCurrent();
    });
  }
  for (const type of ['wheel', 'touchmove', 'keydown']) {
    window.addEventListener(type, () => {
      clicked = -1;
    }, {passive: true});
  }
  window.addEventListener('scroll', () => {
    frame ||= requestAnimationFrame(markCurrent);
  }, {passive: true});
  markCurrent();
}

export function initDocs() {
  registerGlobalInitFunc('initDocsPage', initDocsPage);
}
