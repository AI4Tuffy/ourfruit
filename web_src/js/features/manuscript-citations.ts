import {GET} from '../modules/fetch.ts';
import {showModal} from '../modules/modal.ts';
import {toggleElem} from '../utils/dom.ts';
import {debounce} from '../utils/func.ts';
import {appendReference} from './manuscript-fields.ts';

const field = (row: Element, name: string) => row.querySelector<HTMLInputElement>(`[name="${CSS.escape(name)}"]`)!;

function paperURL(target: string) {
  const {appSubUrl} = window.config;
  if (!target || /^(?:10\.\d+\/|doi:|arxiv:)/i.test(target)) return null;
  if (!URL.canParse(target, document.baseURI)) return null;
  const url = new URL(target, `${location.origin}${appSubUrl}/`);
  if (url.origin !== location.origin || !url.pathname.startsWith(`${appSubUrl}/`)) return null;
  const name = url.pathname.slice(appSubUrl.length + 1).replace(/\/$/, '');
  if (!/^[^/]+\/[^/]+$/.test(name)) return null;
  const paragraph = /^#paper-passage-(\d+)$/.exec(url.hash)?.[1];
  return {name, revision: url.searchParams.get('revision'), paragraph};
}

export function initManuscriptCitations(textarea: HTMLTextAreaElement, insert: (key: string) => void) {
  const form = textarea.form!;
  const list = form.querySelector<HTMLOListElement>('.paper-source-list')!;
  const editor = form.querySelector<HTMLElement>('.paper-body-editor')!;
  const rows = () => Array.from(list.children);
  const warning = form.querySelector<HTMLElement>('[data-unmatched-citations]')!;
  const template = editor.querySelector<HTMLTemplateElement>('[data-citation-picker]')!;
  const keys = new Map<string, string>();
  function refresh() {
    keys.clear();
    for (const [index, row] of rows().entries()) {
      const key = field(row, 'cite_key').value.trim();
      if (key) keys.set(key, `[${index + 1}]`);
    }
    for (const marker of editor.querySelectorAll<HTMLElement>('[data-cite]')) updateMarker(marker);
    checkKeys();
  }
  function updateMarker(marker: HTMLElement) {
    const key = marker.getAttribute('data-cite')!.split('+')[0];
    marker.textContent = keys.get(key) || `[@${key}]`;
    marker.classList.toggle('unmatched', !keys.has(key));
  }
  function checkKeys() {
    const latex = field(form, 'paper_body_format').value === 'latex';
    const pattern = latex ? /\\(?:cite[tp]?|parencite|textcite)\*?(?:\[[^\]]*\]){0,2}\{([^{}]+)\}/g : /\[@([\w.:-]+(?:\+p\d+)?)\](?!\()/g;
    const missing = new Set<string>();
    for (const match of textarea.value.matchAll(pattern)) {
      for (const item of match[1].split(',')) {
        const key = item.trim().split('+')[0];
        if (!keys.has(key)) missing.add(key);
      }
    }
    warning.querySelector('strong')!.textContent = [...missing].join(', ');
    toggleElem(warning, missing.size > 0);
    return missing;
  }
  refresh();
  list.addEventListener('ce-references-changed', refresh);
  textarea.addEventListener('input', debounce(checkKeys, 200));

  editor.querySelector('[data-insert-citation]')!.addEventListener('click', () => {
    const dialog = template.content.firstElementChild!.cloneNode(true) as HTMLDialogElement;
    const search = dialog.querySelector('input')!;
    const results = dialog.querySelector<HTMLElement>('[data-citation-results]')!;
    const status = dialog.querySelector<HTMLElement>('[data-citation-status]')!;
    const hint = status.textContent;
    const passage = dialog.querySelector('select')!;
    const preview = dialog.querySelector<HTMLElement>('[data-passage-preview]')!;
    const ok = dialog.querySelector<HTMLButtonElement>('.ok')!;
    const existing = rows().filter((row) => field(row, 'cite').value.trim());
    let selected: Element | undefined;
    let target = '';
    let version = '';
    let request: AbortController | undefined;

    function reset() {
      request?.abort();
      results.replaceChildren();
      selected = undefined;
      target = '';
      version = '';
      ok.disabled = true;
      passage.length = 1;
      preview.textContent = '';
      toggleElem(passage.parentElement!, false);
      status.textContent = hint;
    }

    async function choose(value: string, row?: Element) {
      reset();
      selected = row;
      search.value = value;
      const paper = paperURL(value);
      if (!paper) {
        target = value;
        ok.disabled = false;
        return;
      }
      const url = new URL(`${window.config.appSubUrl}/${paper.name}/citations/passages`, location.origin);
      if (paper.revision) url.searchParams.set('revision', paper.revision);
      else if (row) url.searchParams.set('version', field(row, 'cite_version').value);
      const {signal} = request = new AbortController();
      status.classList.add('is-loading');
      try {
        const response = await GET(url.pathname + url.search, {signal});
        if (!response.ok || response.redirected) throw new Error(response.statusText);
        const data: {version: string; title: string; published: string; paragraphs: string[] | null} = await response.json();
        if (signal.aborted) return;
        target = paper.name;
        version = data.version;
        search.value = data.title || target;
        status.textContent = [target, data.published].join(' · ');
        const paragraphs = data.paragraphs || [];
        const previewLength = 20;
        for (const [i, text] of paragraphs.entries()) {
          passage.add(new Option(`${i + 1}. ${text.length > previewLength ? `${text.slice(0, previewLength)}…` : text}`, String(i + 1)));
        }
        passage.addEventListener('change', () => {
          const text = paragraphs[passage.selectedIndex - 1] || '';
          preview.textContent = text.length > previewLength ? text : '';
        }, {signal});
        if (paper.paragraph && paragraphs[Number(paper.paragraph) - 1]) {
          passage.value = paper.paragraph;
          passage.dispatchEvent(new Event('change'));
        }
        toggleElem(passage.parentElement!, paragraphs.length > 0);
        ok.disabled = false;
      } catch {
        if (!signal.aborted) status.textContent = status.getAttribute('data-error');
      } finally {
        if (!signal.aborted) status.classList.remove('is-loading');
      }
    }

    function showExisting() {
      for (const row of existing) {
        const value = field(row, 'cite').value;
        const button = document.createElement('button');
        button.type = 'button';
        button.className = 'paper-suggest-item';
        button.textContent = `[${rows().indexOf(row) + 1}] ${value}`;
        button.addEventListener('click', () => choose(value, row));
        results.append(button);
      }
    }
    const find = debounce(async () => {
      const value = search.value.trim();
      if (!dialog.open || !value || target) return;
      const row = existing.find((item) => field(item, 'cite').value.toLowerCase() === value.toLowerCase());
      if (row || paperURL(value) || /^(?:10\.\d+\/|doi:|arxiv:|\d{4}\.\d+|https?:\/\/)/i.test(value)) {
        await choose(value, row);
        return;
      }
      const {signal} = request = new AbortController();
      try {
        const response = await GET(`${window.config.appSubUrl}/explore/suggestions?papers_only=1&q=${encodeURIComponent(value)}`, {signal});
        if (!response.ok || response.redirected) throw new Error(response.statusText);
        const content = await response.text();
        if (signal.aborted) return;
        results.innerHTML = content;
        if (!results.firstElementChild) status.textContent = status.getAttribute('data-empty');
      } catch {
        if (!signal.aborted) status.textContent = status.getAttribute('data-error');
      }
    }, 180);
    search.addEventListener('input', () => {
      reset();
      status.classList.remove('is-loading');
      if (!search.value.trim()) showExisting();
      else find();
    });
    results.addEventListener('click', (event) => {
      const value = (event.target as Element).closest('[data-paper]')?.getAttribute('data-paper');
      if (value) choose(value);
    });
    showExisting();
    let citation = '';
    showModal(dialog, {
      onShow: () => {search.focus()},
      onApprove() {
        if (!target) return false;
        const row = selected || existing.find((item) => field(item, 'cite').value === target && (!field(item, 'cite_version').value || field(item, 'cite_version').value === version)) || appendReference(list);
        const input = field(row, 'cite');
        if (input.value !== target) {
          input.value = target;
          input.dispatchEvent(new Event('input', {bubbles: true}));
        }
        const pinned = field(row, 'cite_version');
        if (pinned.value !== version) {
          pinned.value = version;
          pinned.dispatchEvent(new Event('input', {bubbles: true}));
        }
        const key = field(row, 'cite_key');
        if (!key.value.trim()) {
          const missing = checkKeys();
          let n = 1;
          while (keys.has(`ref${n}`) || missing.has(`ref${n}`)) n++;
          key.value = `ref${n}`;
          key.dispatchEvent(new Event('input', {bubbles: true}));
        }
        citation = key.value.trim() + (passage.value ? `+p${passage.value}` : '');
        return true;
      },
      onHidden() {
        request?.abort();
        if (citation) insert(citation);
      },
    });
  });
  return updateMarker;
}
