import {registerGlobalInitFunc} from '../modules/observer.ts';
import {addDelegatedEventListener, queryElems} from '../utils/dom.ts';

export function initRepositorySearch() {
  registerGlobalInitFunc('initRepositorySearch', (form: HTMLFormElement) => {
    addDelegatedEventListener(form, 'change', 'input[type="radio"], select', () => form.submit());
    const resetBtn = form.querySelector('.repo-search-filter-reset')!;
    resetBtn.addEventListener('click', () => {
      queryElems(resetBtn.closest('.menu')!, 'input[type="radio"]', (el: HTMLInputElement) => el.checked = false);
      for (const filter of form.querySelectorAll<HTMLInputElement | HTMLSelectElement>('[name="topic"], [name="min_evidence"]')) filter.disabled = true;
      form.submit();
    });
  });
}
