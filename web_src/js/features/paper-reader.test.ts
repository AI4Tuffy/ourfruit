import {initPaperDialog, initPaperReader} from './paper-reader.ts';
import {hideModal} from '../modules/modal.ts';

afterEach(() => {
  window.history.replaceState(null, '', window.location.pathname + window.location.search);
  document.body.replaceChildren();
});

test('initPaperReader scrolls from TOC links and only annotates standalone figures and tables', () => {
  document.body.innerHTML = `
    <div class="paper-reader">
      <nav class="paper-contents"><ul><li><a href="#intro">Introduction</a></li><li class="paper-toc-depth-1"><a href="#setup">Setup</a></li></ul></nav>
      <div class="paper-reading-column">
        <a data-paper-discussion href="https://example.test/owner/repo/discussions?commit=abc"
          data-section-label="Discuss section" data-table-label="Discuss table" data-figure-label="Discuss figure"></a>
        <article class="paper-manuscript">
          <h2 data-paper-anchor="section" data-discussion-count="2" id="user-content-intro">Introduction</h2>
          <p>Inline badge <img src="badge.svg" alt="badge"> and emoji <img class="emoji" src="e.png" alt="smile"></p>
          <p><img data-paper-anchor="figure" id="paper-figure-1" src="fig1.png" alt="Standalone"></p>
          <p><a href="fig2.png"><img data-paper-anchor="figure" id="paper-figure-2" src="fig2.png" alt="Linked standalone"></a></p>
          <h3 data-paper-anchor="section" id="user-content-setup">Setup</h3>
          <figure data-paper-anchor="figure" id="paper-figure-3"><img src="fig3.png" alt="In figure"></figure>
          <table data-paper-anchor="table" id="表一"><tbody><tr><td><img src="cell.png" alt="In table"></td></tr></tbody></table>
        </article>
      </div>
    </div>
  `;
  window.location.hash = `#${encodeURIComponent('表一')}`;
  const table = document.querySelector('table')!;
  const scrollSpy = vi.spyOn(table, 'scrollIntoView');

  const reader = document.querySelector<HTMLElement>('.paper-reader')!;
  initPaperReader(reader);

  const tocLinks = Array.from(reader.querySelectorAll<HTMLAnchorElement>('.paper-contents a'));
  const introHeading = reader.querySelector('#user-content-intro')!;
  const introScrollSpy = vi.spyOn(introHeading, 'scrollIntoView');
  tocLinks[0].click();
  expect(introScrollSpy).toHaveBeenCalledTimes(1);

  const imgs = reader.querySelectorAll('img');
  expect(imgs[0].id).toBe(''); // inline badge ignored
  expect(imgs[1].id).toBe(''); // emoji ignored
  expect(imgs[2].id).toBe('paper-figure-1');
  expect(imgs[3].id).toBe('paper-figure-2');
  expect(reader.querySelector('figure')!.id).toBe('paper-figure-3');
  expect(imgs[4].id).toBe(''); // img inside figure ignored
  expect(imgs[5].id).toBe(''); // img inside table ignored
  expect(scrollSpy).toHaveBeenCalledTimes(1);

  const discussLinks = Array.from(reader.querySelectorAll<HTMLAnchorElement>('.paper-discuss-link'));
  expect(discussLinks[0].textContent).toContain('2');
  expect(discussLinks.map((a) => new URL(a.href).searchParams.get('section'))).toEqual([
    'user-content-intro',
    'paper-figure-1',
    'paper-figure-2',
    'user-content-setup',
    'paper-figure-3',
    '表一',
  ]);
});

test('initPaperDialog opens new-discussion dialog on matching hash', () => {
  document.body.innerHTML = `<dialog id="new-discussion" class="modal-dialog"><div class="header">New</div>
    <select name="topic_type"><option>discussion</option><option>suggested_edit</option></select>
    <div data-suggested-edit><textarea name="original_text"></textarea></div></dialog>`;
  window.location.hash = '#new-discussion';
  const dialog = document.querySelector<HTMLDialogElement>('dialog#new-discussion')!;
  initPaperDialog(dialog);
  expect(dialog.open).toBe(true);
  const type = dialog.querySelector('select')!;
  const original = dialog.querySelector('textarea')!;
  expect(original.parentElement!.classList.contains('tw-hidden')).toBe(true);
  type.value = 'suggested_edit';
  type.dispatchEvent(new Event('change'));
  expect(original.parentElement!.classList.contains('tw-hidden')).toBe(false);
  expect(original.required).toBe(true);
  hideModal(dialog);
});
