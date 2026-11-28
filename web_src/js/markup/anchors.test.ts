import {initMarkupAnchors} from './anchors.ts';

test('initMarkupAnchors scopes duplicate IDs across compare panes while keeping unscoped behavior', () => {
  document.body.innerHTML = `
    <article class="markup" data-anchor-scope="base">
      <h2 id="user-content-results">Results</h2>
      <p><a class="ref" href="#user-content-fn">note</a></p>
      <p id="user-content-fn">Base note</p>
      <a name="legacy"></a>
    </article>
    <article class="markup" data-anchor-scope="head">
      <h2 id="user-content-results">Results</h2>
      <p><a class="ref" href="#user-content-fn">note</a></p>
      <p id="user-content-fn">Head note</p>
      <a name="legacy"></a>
    </article>
    <article class="markup" id="unscoped">
      <h2 id="user-content-intro">Intro</h2>
      <p><a class="ref" href="#user-content-intro">top</a></p>
    </article>
  `;

  initMarkupAnchors();

  const base = document.querySelector('[data-anchor-scope="base"]')!;
  const head = document.querySelector('[data-anchor-scope="head"]')!;
  const unscoped = document.querySelector('#unscoped')!;

  expect(base.querySelector('h2')!.id).toBe('user-content-base-results');
  expect(head.querySelector('h2')!.id).toBe('user-content-head-results');
  expect(base.querySelector('h2 > a.anchor')!.getAttribute('href')).toBe('#base-results');
  expect(head.querySelector('h2 > a.anchor')!.getAttribute('href')).toBe('#head-results');
  expect(base.querySelector('a.ref')!.getAttribute('href')).toBe('#base-fn');
  expect(head.querySelector('a.ref')!.getAttribute('href')).toBe('#head-fn');
  expect(base.querySelector('p[id]')!.id).toBe('user-content-base-fn');
  expect(head.querySelector('p[id]')!.id).toBe('user-content-head-fn');
  expect(base.querySelector('a[name]')!.getAttribute('name')).toBe('user-content-base-legacy');
  expect(head.querySelector('a[name]')!.getAttribute('name')).toBe('user-content-head-legacy');

  expect(unscoped.querySelector('h2')!.id).toBe('user-content-intro');
  expect(unscoped.querySelector('h2 > a.anchor')!.getAttribute('href')).toBe('#intro');
  expect(unscoped.querySelector('a.ref')!.getAttribute('href')).toBe('#intro');
});
