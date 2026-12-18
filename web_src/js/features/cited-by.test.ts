import {initCitedBy} from './cited-by.ts';

test('filter citing papers by relation and author, then restore their original order', () => {
  const root = document.createElement('section');
  root.innerHTML = `
    <button data-show-all></button>
    <button class="citation-filter" data-relation="extends"></button>
    <input type="search"><span class="citation-result-count"></span>
    <select><option value="type"></option><option value="latest"></option></select>
    <div class="citation-list">
      <article class="citing-paper" data-relation="extends" data-published="10"><h3>A</h3><span class="citation-authors">Ada</span></article>
      <article class="citing-paper" data-relation="extends" data-published="30"><h3>B</h3><span class="citation-authors">Lin</span></article>
      <article class="citing-paper" data-relation="cites" data-published="20"><h3>C</h3><span class="citation-authors">Ada</span></article>
    </div>
    <div data-no-matches><button></button></div>`;
  initCitedBy(root);
  const search = root.querySelector('input')!;
  const order = root.querySelector('select')!;
  const titles = () => Array.from(root.querySelectorAll('article:not(.tw-hidden) h3'), (el) => el.textContent);
  root.querySelector<HTMLButtonElement>('.citation-filter')!.click();
  expect(titles()).toEqual(['A', 'B']);
  search.value = 'ada';
  search.dispatchEvent(new Event('input'));
  expect(titles()).toEqual(['A']);
  search.value = 'unused';
  search.dispatchEvent(new Event('input'));
  expect(titles()).toEqual([]);
  root.querySelector<HTMLButtonElement>('[data-no-matches] button')!.click();
  expect(search.value).toBe('');
  order.value = 'latest';
  order.dispatchEvent(new Event('change'));
  expect(titles()).toEqual(['B', 'C', 'A']);
  order.value = 'type';
  order.dispatchEvent(new Event('change'));
  expect(titles()).toEqual(['A', 'B', 'C']);
});
