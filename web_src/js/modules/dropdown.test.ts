import {createElementFromHTML} from '../utils/dom.ts';
import {getDropdown, hideScopedEmptyDividers, initDropdown} from './dropdown.ts';

test('dropdown-item-literal-text-and-dynamic-values', () => {
  const host = createElementFromHTML(`<div><select class="ui dropdown">
    <option value="1">1</option>
    <option value="0">0</option>
    <option value="true">true</option>
    <option value="false">false</option>
  </select></div>`);
  document.body.append(host);
  try {
    const select = host.querySelector('select')!;
    const dropdown = initDropdown(select);
    expect(getDropdown(select)).toBe(dropdown);
    for (const value of ['1', '0', 'true', 'false']) {
      dropdown.setSelected(value);
      expect(dropdown.getText()).toEqual(value);
      expect(dropdown.getValue()).toEqual(value);
    }
    dropdown.changeValues([{name: 'dynamic', value: 'dynamic'}]);
    const dynItem = dropdown.root.querySelector('[data-item-dynamic]')!;
    expect(dynItem.getAttribute('role')).toEqual('menuitem');
    expect(dropdown.getItem('dynamic')).toBe(dynItem);
  } finally {
    host.remove();
  }
});

test('single-selection-interaction-keyboard-and-outside-click', () => {
  const onChange = vi.fn();
  const root = createElementFromHTML(`<div class="ui selection dropdown">
    <input type="hidden" value="a">
    <span class="default text">Choose</span>
    <div class="menu">
      <div class="item" data-value="a">Alpha</div>
      <div class="item" data-value="b">Beta</div>
    </div>
  </div>`);
  document.body.append(root);
  try {
    const input = root.querySelector('input')!;
    const inputChangeSpy = vi.fn();
    input.addEventListener('change', inputChangeSpy);

    const dropdown = initDropdown(root, {onChange});
    expect(dropdown.getValue()).toEqual('a');
    expect(dropdown.getText()).toEqual('Alpha');
    expect(root.getAttribute('aria-expanded')).toEqual('false');

    root.dispatchEvent(new KeyboardEvent('keydown', {key: 'ArrowDown', bubbles: true}));
    expect(dropdown.isHidden()).toBe(false);
    expect(root.getAttribute('aria-expanded')).toEqual('true');

    root.dispatchEvent(new KeyboardEvent('keydown', {key: 'ArrowDown', bubbles: true}));
    const itemB = dropdown.getItem('b')!;
    expect(itemB.classList.contains('selected')).toBe(true);
    expect(root.getAttribute('aria-activedescendant')).toEqual(itemB.id);

    root.dispatchEvent(new KeyboardEvent('keydown', {key: 'Enter', bubbles: true}));
    expect(dropdown.isHidden()).toBe(true);
    expect(dropdown.getValue()).toEqual('b');
    expect(input.getAttribute('value')).toEqual('b');
    expect(onChange).toHaveBeenCalledWith('b', 'Beta', itemB);
    expect(inputChangeSpy).toHaveBeenCalledTimes(1);

    dropdown.show();
    document.body.dispatchEvent(new KeyboardEvent('keydown', {key: 'Escape', bubbles: true}));
    expect(dropdown.isHidden()).toBe(true);
    expect(document.activeElement).toBe(root);

    dropdown.show();
    expect(dropdown.isHidden()).toBe(false);
    document.body.dispatchEvent(new PointerEvent('pointerdown', {bubbles: true}));
    expect(dropdown.isHidden()).toBe(true);
  } finally {
    root.remove();
  }
});

test('multiple-search-clearable-labels-and-additions', () => {
  const root = createElementFromHTML(`<div class="ui multiple clearable search selection dropdown">
    <input type="hidden" value="alpha">
    <a class="ui label" data-value="alpha">alpha<span class="delete icon">x</span></a>
    <span class="default text">Select...</span>
    <div class="menu">
      <div class="item" data-value="alpha">alpha</div>
      <div class="item" data-value="beta">beta</div>
    </div>
  </div>`);
  document.body.append(root);
  try {
    const dropdown = initDropdown(root, {allowAdditions: true});
    expect(root.querySelectorAll(':scope > .ui.label')).toHaveLength(1);
    expect(dropdown.getValue()).toEqual('alpha');

    dropdown.show();
    dropdown.getItem('beta')!.click();
    expect(dropdown.getValue()).toEqual('alpha,beta');

    const searchInput = root.querySelector<HTMLInputElement>('input.search')!;
    searchInput.value = 'gamma';
    searchInput.dispatchEvent(new Event('input', {bubbles: true}));
    const addition = root.querySelector<HTMLElement>('.menu > .item.addition')!;
    expect(addition.getAttribute('data-value')).toEqual('gamma');
    addition.click();
    expect(dropdown.getValue()).toEqual('alpha,beta,gamma');

    searchInput.value = '';
    root.dispatchEvent(new KeyboardEvent('keydown', {key: 'Backspace', bubbles: true}));
    expect(dropdown.getValue()).toEqual('alpha,beta');

    dropdown.clear();
    expect(dropdown.getValue()).toEqual('');
    expect(root.querySelector('input[type="hidden"]')!.getAttribute('value')).toEqual('');
    expect(root.querySelector('.default.text')!.classList.contains('filtered')).toBe(false);
  } finally {
    root.remove();
  }
});

test('remote-fetch-preserves-static-items', async () => {
  const onMenuUpdated = vi.fn();
  const root = createElementFromHTML(`<div class="item ui dropdown custom">
    <span>Filter</span>
    <div class="menu">
      <div class="ui search"><input type="text"></div>
      <a class="item" data-value="">Any</a>
      <a class="item item-from-input tw-hidden"></a>
    </div>
  </div>`);
  document.body.append(root);
  const fetchSpy = vi.spyOn(window, 'fetch').mockResolvedValue(Response.json({
    items: [{name: 'alice'}],
  }));
  try {
    const dropdown = initDropdown(root, {
      onMenuUpdated,
      fetch: {
        url: '/api/users?q={query}',
        throttle: 0,
        onResponse: (data: {items: Array<{name: string}>}) => data.items.map((u) => ({name: u.name, value: u.name})),
      },
    });
    dropdown.show();
    await vi.waitFor(() => expect(onMenuUpdated).toHaveBeenCalledTimes(1));
    expect(root.querySelector('.menu > a.item[data-value=""]')).not.toBeNull();
    expect(dropdown.getItem('alice')).not.toBeNull();
    expect(fetchSpy).toHaveBeenCalled();
  } finally {
    fetchSpy.mockRestore();
    root.remove();
  }
});

test('hideScopedEmptyDividers-simple', () => {
  const container = createElementFromHTML(`<div>
<div class="divider"></div>
<div class="item">a</div>
<div class="divider"></div>
<div class="divider"></div>
<div class="divider"></div>
<div class="item">b</div>
<div class="divider"></div>
</div>`);
  hideScopedEmptyDividers(container);
  expect(container.innerHTML).toEqual(`
<div class="divider hidden"></div>
<div class="item">a</div>
<div class="divider hidden"></div>
<div class="divider hidden"></div>
<div class="divider"></div>
<div class="item">b</div>
<div class="divider hidden"></div>
`);
});

test('hideScopedEmptyDividers-items-all-filtered', () => {
  const container = createElementFromHTML(`<div>
<div class="any"></div>
<div class="divider"></div>
<div class="item filtered">a</div>
<div class="item filtered">b</div>
<div class="divider"></div>
<div class="any"></div>
</div>`);
  hideScopedEmptyDividers(container);
  expect(container.innerHTML).toEqual(`
<div class="any"></div>
<div class="divider hidden"></div>
<div class="item filtered">a</div>
<div class="item filtered">b</div>
<div class="divider"></div>
<div class="any"></div>
`);
});

test('hideScopedEmptyDividers-hide-last', () => {
  const container = createElementFromHTML(`<div>
<div class="item">a</div>
<div class="divider" data-scope="b"></div>
<div class="item tw-hidden" data-scope="b">b</div>
</div>`);
  hideScopedEmptyDividers(container);
  expect(container.innerHTML).toEqual(`
<div class="item">a</div>
<div class="divider hidden" data-scope="b"></div>
<div class="item tw-hidden" data-scope="b">b</div>
`);
});

test('hideScopedEmptyDividers-scoped-items', () => {
  const container = createElementFromHTML(`<div>
<div class="item" data-scope="">a</div>
<div class="divider" data-scope="b"></div>
<div class="item tw-hidden" data-scope="b">b</div>
<div class="divider" data-scope=""></div>
<div class="item" data-scope="">c</div>
</div>`);
  hideScopedEmptyDividers(container);
  expect(container.innerHTML).toEqual(`
<div class="item" data-scope="">a</div>
<div class="divider hidden" data-scope="b"></div>
<div class="item tw-hidden" data-scope="b">b</div>
<div class="divider hidden" data-scope=""></div>
<div class="item" data-scope="">c</div>
`);
});
