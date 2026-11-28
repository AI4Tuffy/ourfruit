import {registerGlobalInitFunc} from '../modules/observer.ts';
import {addDelegatedEventListener, queryElems} from '../utils/dom.ts';

export function initRepositorySearch() {
  registerGlobalInitFunc('initRepositorySearch', (form: HTMLFormElement) => {
    addDelegatedEventListener(form, 'change', 'input[type="radio"]', () => form.submit());
    const resetBtn = form.querySelector('.repo-search-filter-reset')!;
    resetBtn.addEventListener('click', () => {
      queryElems(resetBtn.closest('.menu')!, 'input[type="radio"]', (el: HTMLInputElement) => el.checked = false);
      form.submit();
    });
  });
}
