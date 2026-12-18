import {hideElem, showElem, toggleElem} from '../utils/dom.ts';
import {initDropdown} from '../modules/dropdown.ts';
import {POST} from '../modules/fetch.ts';
import {sanitizeRepoName} from './repo-common.ts';

function initPaperDestination(form: HTMLFormElement) {
  const submit = form.querySelector<HTMLButtonElement>('button[type="submit"]')!;
  const error = form.querySelector('#create-repo-error-message')!;
  const owner = initDropdown(form.querySelector('#repo_owner_dropdown')!);
  function checkOwner() {
    const item = owner.getItem(owner.getValue());
    error.textContent = item?.getAttribute('data-create-repo-disallowed-prompt') ?? '';
    submit.disabled = Boolean(error.textContent);
    toggleElem(error, submit.disabled);
  }
  owner.setOptions({onChange: checkOwner});
  checkOwner();

  const visibility = form.querySelector<HTMLInputElement>('input[name="private"]')!;
  function showVisibility() {
    toggleElem(form.querySelector('[data-private]')!, visibility.checked);
    toggleElem(form.querySelector('[data-public]')!, !visibility.checked);
  }
  visibility.addEventListener('change', showVisibility);
  showVisibility();

  const title = form.querySelector<HTMLInputElement>('#paper-title')!;
  const address = form.querySelector<HTMLInputElement>('#repo_name')!;
  const fallback = `paper-${crypto.getRandomValues(new Uint32Array(1))[0].toString(36)}`;
  let manualAddress = Boolean(address.value);
  function suggestAddress() {
    if (manualAddress) return;
    const slug = title.value.toLowerCase().match(/[a-z0-9]+/g)?.join('-').slice(0, 100);
    address.value = slug && /[a-z]/.test(slug) ? slug : fallback;
  }
  address.addEventListener('input', () => manualAddress = true);
  address.addEventListener('change', () => {
    address.value = sanitizeRepoName(address.value);
    if (address.value === '.profile-private') {
      visibility.checked = true;
      showVisibility();
    }
  });
  return suggestAddress;
}

export function initRepoNew(form: HTMLFormElement) {
  const suggestAddress = initPaperDestination(form);
  const steps = Array.from(form.querySelectorAll<HTMLElement>('[data-paper-step]'));
  const tabs = Array.from(form.querySelectorAll<HTMLButtonElement>('.paper-steps button'));
  const prev = form.querySelector<HTMLButtonElement>('[data-back]')!;
  const next = form.querySelector<HTMLButtonElement>('[data-next]')!;
  const submit = form.querySelector<HTMLButtonElement>('button[type="submit"]')!;
  const error = form.querySelector<HTMLElement>('[data-step-error]')!;
  const preview = form.querySelector<HTMLElement>('[data-preview]')!;
  const last = steps.length - 1;
  let current = 0;
  let reached = 0;

  function showStep(index: number, focus = true) {
    hideElem(error);
    if (current === last && index !== last) preview.replaceChildren();
    current = index;
    reached = Math.max(index, reached);
    for (const [i, tab] of tabs.entries()) {
      tab.disabled = i > reached;
      tab.classList.toggle('is-complete', i < index);
      tab.ariaCurrent = i === index ? 'step' : null;
      toggleElem(steps[i], i === index);
    }
    toggleElem(prev, index > 0);
    toggleElem(next, index !== last);
    toggleElem(submit, index === last);
    if (focus) {
      tabs[index].focus({preventScroll: true});
      form.scrollIntoView({block: 'start'});
    }
  }

  async function checkDraft(focus = true) {
    const data = new FormData(form);
    form.inert = true;
    next.classList.add('is-loading');
    try {
      const response = await POST(`${window.config.appSubUrl}/repo/create/preview`, {data, signal: AbortSignal.timeout(30000)});
      if (response.ok && !response.redirected) {
        preview.innerHTML = await response.text();
        toggleElem(form.querySelector('[data-empty-body]')!, !(data.get('paper_body') as string).trim());
        suggestAddress();
        form.inert = false;
        showStep(last, focus);
        return;
      }
      const {step, errorMessage} = await response.json();
      if (step) showStep(step - 1);
      error.textContent = errorMessage || form.getAttribute('data-preview-error');
    } catch {
      error.textContent = form.getAttribute('data-preview-error');
    } finally {
      form.inert = false;
      next.classList.remove('is-loading');
    }
    showElem(error);
    error.scrollIntoView({block: 'center'});
  }

  function goTo(index: number) {
    if (index > current) {
      for (let i = 0; i < index; i++) {
        const invalid = steps[i].querySelector<HTMLInputElement>(':invalid');
        if (invalid) {
          if (i !== current) showStep(i);
          invalid.reportValidity();
          return;
        }
      }
      if (index === last) {
        checkDraft();
        return;
      }
    }
    showStep(index);
  }

  for (const [i, tab] of tabs.entries()) tab.addEventListener('click', () => goTo(i));
  prev.addEventListener('click', () => goTo(current - 1));
  next.addEventListener('click', () => goTo(current + 1));
  form.addEventListener('keydown', (e) => {
    if (current !== last && e.key === 'Enter' && !e.isComposing && e.target instanceof HTMLInputElement) {
      e.preventDefault();
      goTo(current + 1);
    }
  });
  form.addEventListener('submit', (e) => {
    if (current !== last || form.inert || submit.disabled) e.preventDefault();
  });
  const initial = Number(form.getAttribute('data-start-step')) - 1;
  showStep(Math.min(initial, last - 1), false);
  if (initial === last) checkDraft(false);
}
