import {GET} from '../modules/fetch.ts';
import {registerGlobalInitFunc} from '../modules/observer.ts';
import {createElementFromAttrs, generateElemId} from '../utils/dom.ts';
import {debounce} from '../utils/func.ts';

const {appSubUrl} = window.config;

export function attachPaperSuggestions(input: HTMLInputElement) {
  const panel = createElementFromAttrs('div', {
    id: generateElemId('paper-suggest-'), class: 'paper-suggest', role: 'listbox', 'aria-label': input.getAttribute('data-suggest-label'), hidden: true,
  });
  input.after(panel);
  for (const [name, value] of Object.entries({role: 'combobox', 'aria-autocomplete': 'list', 'aria-controls': panel.id, 'aria-expanded': 'false'})) {
    input.setAttribute(name, value);
  }

  const loaded = new Map<string, string>(); // by keyword
  let active: HTMLElement | null = null;

  const setActive = (option: HTMLElement | null) => {
    active?.setAttribute('aria-selected', 'false');
    active = option;
    active?.setAttribute('aria-selected', 'true');
    active?.scrollIntoView({block: 'nearest'});
    input.setAttribute('aria-activedescendant', active?.id ?? '');
  };
  const toggle = (open: boolean) => {
    setActive(null);
    panel.hidden = !open;
    input.setAttribute('aria-expanded', String(open));
  };

  const show = async () => {
    const keyword = input.value.trim();
    if (!loaded.has(keyword)) {
      try {
        const resp = await GET(`${appSubUrl}/explore/suggestions?q=${encodeURIComponent(keyword)}`);
        if (!resp.ok || resp.redirected) return; // suggestions are optional, the search itself keeps working
        loaded.set(keyword, (await resp.text()).trim());
      } catch {
        return;
      }
    }
    if (document.activeElement !== input || input.value.trim() !== keyword) return; // a newer request answers
    panel.innerHTML = loaded.get(keyword)!; // rendered and escaped by the server
    for (const option of panel.querySelectorAll<HTMLElement>('[role=option]')) {
      option.id = generateElemId('paper-suggest-option-');
      option.tabIndex = -1;
    }
    toggle(Boolean(panel.firstElementChild));
  };
  const showDebounced = debounce(show, 150);

  input.addEventListener('focus', show);
  input.addEventListener('click', () => { if (panel.hidden) show(); });
  input.addEventListener('input', (e) => { if (!(e).isComposing) showDebounced(); });
  input.addEventListener('compositionend', showDebounced);
  input.addEventListener('blur', () => toggle(false));
  panel.addEventListener('mousedown', (e) => e.preventDefault()); // keeps the focus, so the click still finds the panel open

  input.addEventListener('keydown', (e) => {
    if (e.isComposing || panel.hidden) return;
    if (e.key === 'ArrowDown' || e.key === 'ArrowUp') {
      e.preventDefault();
      const stops = [null, ...panel.querySelectorAll<HTMLElement>('[role=option]')]; // null is the input itself
      const step = e.key === 'ArrowDown' ? 1 : -1;
      setActive(stops[(stops.indexOf(active) + step + stops.length) % stops.length]);
    } else if (e.key === 'Enter' && active) {
      e.preventDefault();
      active.click();
    } else if (e.key === 'Escape') {
      e.preventDefault(); // the first press only closes the panel, the browser would clear the text
      toggle(false);
    }
  });
}

export function initPaperSearch() {
  registerGlobalInitFunc('initPaperSearch', attachPaperSuggestions);
}
