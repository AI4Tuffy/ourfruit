import {initRepositorySearch} from './repo-search.ts';
import {initGlobalSelectorObserver} from '../modules/observer.ts';

test('clearing search filters keeps sort selection intact', () => {
  document.body.innerHTML = `
    <form data-global-init="initRepositorySearch">
      <div class="dropdown">
        <div class="menu">
          <label class="repo-search-filter-reset">Clear</label>
          <label class="item"><input type="radio" name="archived" value="1" checked></label>
          <label class="item"><input type="radio" name="published" value="1" checked></label>
        </div>
      </div>
      <div class="dropdown">
        <div class="menu">
          <label class="item"><input type="radio" name="sort" value="moststars" checked></label>
        </div>
      </div>
    </form>
  `;
  const form = document.querySelector('form')!;
  const submitSpy = vi.fn();
  form.submit = submitSpy;

  initRepositorySearch();
  initGlobalSelectorObserver(null);

  form.querySelector<HTMLElement>('.repo-search-filter-reset')!.click();

  expect(form.querySelector<HTMLInputElement>('input[name="archived"]')!.checked).toBe(false);
  expect(form.querySelector<HTMLInputElement>('input[name="published"]')!.checked).toBe(false);
  expect(form.querySelector<HTMLInputElement>('input[name="sort"]')!.checked).toBe(true);
  expect(submitSpy).toHaveBeenCalledTimes(1);
});
