import isNetworkError from 'is-network-error';
import {GET} from './fetch.ts';
import {trString} from './i18n.ts';
import {svg} from '../svg.ts';
import {createElementFromHTML, generateElemId, queryElems, toggleElem} from '../utils/dom.ts';
import {debounce} from '../utils/func.ts';
import {html} from '../utils/html.ts';

export type DropdownItemData =
  {type: 'html', html: string} |
  {name: string, value: string | number, text?: string, class?: string, selected?: boolean};

export type DropdownFetchOptions = {
  url: string,
  throttle?: number,
  onResponse?: (response: any, query: string) => DropdownItemData[],
};

export type DropdownOptions = {
  action?: 'activate' | 'hide' | 'nothing' | ((text: string, value: string, item: HTMLElement) => void),
  direction?: 'auto' | 'upward' | 'downward',
  fullTextSearch?: boolean | 'exact',
  hideDividers?: 'empty' | false,
  clearable?: boolean,
  allowAdditions?: boolean,
  allowReselection?: boolean,
  forceSelection?: boolean,
  showOnFocus?: boolean,
  selectOnKeydown?: boolean,
  fetch?: DropdownFetchOptions,
  onShow?: () => void,
  onHide?: () => void,
  onChange?: (value: string, text: string, item: HTMLElement | null) => void,
  onAdd?: (value: string, text: string, item: HTMLElement) => void,
  onRemove?: (value: string, text: string, label: HTMLElement) => void,
  onLabelCreate?: (label: HTMLElement, value: string, text: string) => void,
  onMenuUpdated?: () => void,
};

const dropdownInstances = new WeakMap<Element, Dropdown>();
let activeDropdown: Dropdown | null = null;
let globalListenersAttached = false;

function setActiveDropdown(dropdown: Dropdown | null) {
  activeDropdown = dropdown;
}

function ensureGlobalListeners() {
  if (globalListenersAttached) return;
  globalListenersAttached = true;

  document.addEventListener('pointerdown', (e) => {
    if (!activeDropdown) return;
    if (!activeDropdown.root.contains(e.target as Node)) {
      activeDropdown.hide();
    }
  });

  document.addEventListener('keydown', (e) => {
    if (e.key === 'Escape' && activeDropdown) {
      e.preventDefault();
      const {focusable} = activeDropdown;
      activeDropdown.hide();
      focusable.focus();
    }
  });
}

function getItemValue(item: Element): string {
  const dataVal = item.getAttribute('data-value');
  if (dataVal !== null) return dataVal;
  return (item.getAttribute('data-text') ?? item.textContent ?? '').trim();
}

function getItemText(item: Element): string {
  const dataText = item.getAttribute('data-text');
  if (dataText !== null) return dataText;
  return (item.textContent ?? '').trim();
}

function matchesSearch(item: Element, query: string, mode: boolean | 'exact'): boolean {
  const q = query.trim().toLowerCase();
  if (!q) return true;
  const hay = `${getItemText(item)} ${getItemValue(item)}`.toLowerCase();
  if (mode === 'exact') return hay.includes(q);
  // Token match checks every whitespace-separated word appears somewhere in label or value.
  return q.split(/\s+/).every((part) => hay.includes(part));
}

function wrapSelectElement(selectEl: HTMLSelectElement): HTMLElement {
  const wrapper = document.createElement('div');
  const cls = new Set(selectEl.className.split(/\s+/).filter(Boolean));
  cls.add('ui');
  cls.add('selection');
  cls.add('dropdown');
  if (selectEl.multiple) cls.add('multiple');
  if (selectEl.disabled) cls.add('disabled');
  wrapper.className = Array.from(cls).join(' ');

  selectEl.classList.remove('ui', 'dropdown', 'selection', 'multiple', 'search', 'clearable');
  selectEl.tabIndex = -1;

  selectEl.parentNode!.insertBefore(wrapper, selectEl);
  wrapper.append(selectEl);

  if (cls.has('clearable')) {
    wrapper.append(createElementFromHTML(svg('octicon-x', 14, 'remove icon')));
  }
  const textEl = document.createElement('span');
  textEl.className = 'text';
  wrapper.append(textEl);
  wrapper.append(createElementFromHTML(svg('octicon-triangle-down', 14, 'dropdown icon')));

  const menuEl = document.createElement('div');
  menuEl.className = 'menu';
  for (const opt of selectEl.options) {
    const item = document.createElement('div');
    item.className = opt.disabled ? 'item disabled' : 'item';
    item.setAttribute('data-value', opt.value);
    const label = opt.textContent ?? '';
    item.setAttribute('data-text', label);
    item.textContent = label;
    if (opt.selected) item.classList.add('active', 'selected');
    menuEl.append(item);
  }
  wrapper.append(menuEl);

  return wrapper;
}

export class Dropdown {
  public readonly root: HTMLElement;
  public readonly focusable: HTMLElement;

  private opts: DropdownOptions;
  private menu: HTMLElement;
  private itemsContainer: HTMLElement;
  private hiddenInput: HTMLInputElement | null;
  private selectEl: HTMLSelectElement | null;
  private textEl: HTMLElement | null;
  private searchInput: HTMLInputElement | null;
  private inlineSearchInput: HTMLInputElement | null = null;
  private sizerEl: HTMLElement | null = null;
  private defaultPlaceholderHTML = '';
  private hasDefaultPlaceholder = false;
  private isMultiple: boolean;
  private isComboBox: boolean;
  private isStaticUpward: boolean;
  private abortController: AbortController | null = null;
  private debouncedFetch: ((query: string) => Promise<void>) | null = null;
  private lastFetchQuery: string | null = null;

  constructor(el: Element, opts: DropdownOptions = {}) {
    ensureGlobalListeners();

    if (el instanceof HTMLSelectElement) {
      this.selectEl = el;
      this.root = wrapSelectElement(el);
      dropdownInstances.set(el, this);
    } else {
      this.root = el as HTMLElement;
      this.selectEl = this.root.querySelector<HTMLSelectElement>(':scope > select');
    }
    dropdownInstances.set(this.root, this);

    this.opts = {
      action: 'activate',
      direction: 'auto',
      fullTextSearch: 'exact',
      hideDividers: 'empty',
      selectOnKeydown: true,
      ...opts,
    };

    this.isMultiple = this.root.classList.contains('multiple');
    this.isStaticUpward = this.root.classList.contains('upward');
    this.hiddenInput = this.root.querySelector<HTMLInputElement>(':scope > input:not(.search)');
    this.textEl = this.root.querySelector<HTMLElement>(':scope > .text');
    if (this.textEl?.classList.contains('default')) {
      this.hasDefaultPlaceholder = true;
      this.defaultPlaceholderHTML = this.textEl.innerHTML;
    }

    let menu = this.root.querySelector<HTMLElement>(':scope > .menu');
    if (!menu) {
      menu = document.createElement('div');
      menu.className = 'menu';
      this.root.append(menu);
    }
    this.menu = menu;
    this.itemsContainer = this.menu.querySelector<HTMLElement>(':scope > .scrolling.menu') ?? this.menu;

    if (!this.root.querySelector(':scope > .remove.icon') && (this.root.classList.contains('clearable') || this.opts.clearable)) {
      this.root.classList.add('clearable');
      const removeIcon = createElementFromHTML(svg('octicon-x', 14, 'remove icon'));
      this.root.insertBefore(removeIcon, this.menu);
    }

    this.inlineSearchInput = this.root.querySelector<HTMLInputElement>(':scope > input.search');
    const menuSearchInput = this.menu.querySelector<HTMLInputElement>('.ui.search input');
    if (this.root.classList.contains('search') && !this.inlineSearchInput && !menuSearchInput) {
      const input = document.createElement('input');
      input.className = 'search';
      input.setAttribute('autocomplete', 'off');
      input.tabIndex = 0;
      const insertBeforeEl = this.textEl ?? this.menu;
      this.root.insertBefore(input, insertBeforeEl);
      if (this.isMultiple) {
        const sizer = document.createElement('span');
        sizer.className = 'sizer';
        this.root.insertBefore(sizer, insertBeforeEl);
        this.sizerEl = sizer;
      }
      this.inlineSearchInput = input;
    } else if (this.inlineSearchInput) {
      if (!this.inlineSearchInput.getAttribute('autocomplete')) {
        this.inlineSearchInput.setAttribute('autocomplete', 'off');
      }
      if (this.isMultiple) {
        this.sizerEl = this.root.querySelector<HTMLElement>(':scope > span.sizer');
        if (!this.sizerEl) {
          const sizer = document.createElement('span');
          sizer.className = 'sizer';
          this.inlineSearchInput.after(sizer);
          this.sizerEl = sizer;
        }
      }
    }

    this.searchInput = this.inlineSearchInput ?? menuSearchInput;
    this.focusable = this.inlineSearchInput ?? this.root;
    if (this.focusable === this.root && !this.root.hasAttribute('tabindex') && !this.root.matches('button, a, input, select')) {
      this.root.tabIndex = 0;
    }

    this.isComboBox = this.root.querySelectorAll('input').length > 0;
    this.initAria();
    this.initInitialSelection();
    this.bindEvents();
    this.rebuildDebouncedFetch();
  }

  public setOptions(opts: DropdownOptions) {
    Object.assign(this.opts, opts);
    if (opts.clearable && !this.root.querySelector(':scope > .remove.icon')) {
      this.root.classList.add('clearable');
      const removeIcon = createElementFromHTML(svg('octicon-x', 14, 'remove icon'));
      this.root.insertBefore(removeIcon, this.menu);
    }
    if ('fetch' in opts) {
      this.lastFetchQuery = null;
      this.rebuildDebouncedFetch();
    }
  }

  public isHidden(): boolean {
    return !this.root.classList.contains('visible') && !this.menu.classList.contains('visible');
  }

  public show() {
    if (!this.isHidden() || this.root.classList.contains('disabled')) return;
    if (activeDropdown && activeDropdown !== this) activeDropdown.hide();

    setActiveDropdown(this);
    this.root.classList.add('active', 'visible');
    this.menu.classList.remove('hidden', 'out');
    this.menu.classList.add('visible', 'transition');

    this.applyDirection();
    this.focusable.setAttribute('aria-expanded', 'true');
    this.syncAriaActiveDescendant();
    this.opts.onShow?.();

    const menuSearch = this.menu.querySelector<HTMLInputElement>('.ui.search input');
    if (menuSearch) menuSearch.focus();

    if (this.opts.fetch) {
      const query = this.searchInput?.value ?? '';
      if (!this.opts.fetch.url.includes('{query}') || query !== this.lastFetchQuery) {
        this.performFetch(query);
      }
    }
  }

  public hide() {
    if (this.isHidden()) return;
    if (activeDropdown === this) setActiveDropdown(null);

    this.root.classList.remove('active', 'visible', 'keyboard-nav');
    if (!this.isStaticUpward) this.root.classList.remove('upward');
    this.menu.classList.remove('visible', 'left');
    this.menu.classList.add('hidden');

    if (this.inlineSearchInput) {
      this.inlineSearchInput.value = '';
      this.updateSizer('');
      this.removeAdditionItem();
      this.filterLocal('');
    } else if (!this.opts.fetch && this.searchInput) {
      this.searchInput.value = '';
      this.filterLocal('');
    }

    this.focusable.setAttribute('aria-expanded', 'false');
    if (!this.isComboBox) {
      this.focusable.removeAttribute('aria-activedescendant');
      for (const active of this.itemsContainer.querySelectorAll(':scope > .item.active, :scope > .item.selected')) {
        active.classList.remove('active', 'selected');
      }
    }
    this.opts.onHide?.();
  }

  public getValue(): string {
    if (this.isMultiple) {
      if (this.hiddenInput) return this.hiddenInput.value;
      if (this.selectEl) return Array.from(this.selectEl.selectedOptions, (opt) => opt.value).join(',');
      return Array.from(this.root.querySelectorAll(':scope > .ui.label'), (el) => el.getAttribute('data-value')!).join(',');
    }
    if (this.selectEl) return this.selectEl.value;
    if (this.hiddenInput) return this.hiddenInput.value;
    const selected = this.itemsContainer.querySelector(':scope > .item.active, :scope > .item.selected');
    return selected ? getItemValue(selected) : '';
  }

  public getText(): string {
    if (!this.textEl) return '';
    if (this.textEl.classList.contains('default')) return '';
    return this.textEl.textContent ?? '';
  }

  public getItem(value: string): HTMLElement | null {
    return this.itemsContainer.querySelector<HTMLElement>(`:scope > .item[data-value="${CSS.escape(value)}"]`);
  }

  public setSelected(valueOrValues: string | string[], silent = false) {
    if (this.isMultiple) {
      const values = Array.isArray(valueOrValues) ? valueOrValues : valueOrValues.split(',').filter(Boolean);
      for (const val of values) {
        const item = this.getItem(val);
        this.addMultipleValue(val, item ? getItemText(item) : val, item, silent);
      }
      this.syncMultipleInput(silent);
      return;
    }

    const value = Array.isArray(valueOrValues) ? (valueOrValues[0] ?? '') : valueOrValues;
    const item = this.getItem(value);
    if (!item) return;
    this.applySingleSelection(item, value, getItemText(item), silent);
  }

  public clear(silent = false) {
    if (this.isMultiple) {
      for (const label of this.root.querySelectorAll(':scope > .ui.label')) label.remove();
      for (const item of this.itemsContainer.querySelectorAll(':scope > .item')) {
        item.classList.remove('active', 'selected', 'filtered');
      }
      this.syncMultipleInput(silent);
      this.updateMultiplePlaceholder();
      return;
    }

    for (const item of this.itemsContainer.querySelectorAll(':scope > .item')) {
      item.classList.remove('active', 'selected');
    }
    this.setBackingValue('', silent);
    if (this.textEl) {
      if (this.hasDefaultPlaceholder) {
        this.textEl.innerHTML = this.defaultPlaceholderHTML;
        this.textEl.classList.add('default');
      } else {
        this.textEl.textContent = '';
      }
    }
    if (!silent) this.opts.onChange?.('', '', null);
  }

  public changeValues(values: DropdownItemData[] | null) {
    if (this.selectEl) {
      this.selectEl.replaceChildren();
      for (const v of values || []) {
        if ('type' in v) continue;
        const opt = document.createElement('option');
        opt.value = String(v.value);
        opt.textContent = v.text ?? String(v.value);
        if (v.selected) opt.selected = true;
        this.selectEl.append(opt);
      }
    }
    this.renderDynamicItems(values ?? []);
  }

  private initAria() {
    if (!this.menu.id) this.menu.id = generateElemId('_aria_dropdown_menu_');
    const popupRole = this.isComboBox ? 'listbox' : '';
    const focusableRole = this.isComboBox ? 'combobox' : 'menu';

    this.menu.setAttribute('role', popupRole);
    this.focusable.setAttribute('role', this.focusable.getAttribute('role') ?? focusableRole);
    this.focusable.setAttribute('aria-haspopup', popupRole);
    this.focusable.setAttribute('aria-controls', this.menu.id);
    this.focusable.setAttribute('aria-expanded', 'false');

    const tooltipContent = this.root.getAttribute('data-tooltip-content');
    if (tooltipContent && !this.root.getAttribute('aria-label')) {
      this.root.setAttribute('aria-label', tooltipContent);
    }
    if (!this.root.classList.contains('selection') && !this.focusable.getAttribute('aria-label') && !this.focusable.getAttribute('aria-labelledby')) {
      const labelSource = this.root.querySelector<HTMLElement>(':scope > .text, :scope > span');
      if (labelSource) {
        if (!labelSource.id) labelSource.id = generateElemId('_aria_dropdown_text_');
        this.focusable.setAttribute('aria-labelledby', labelSource.id);
      }
    }

    for (const item of this.itemsContainer.querySelectorAll<HTMLElement>(':scope > .item')) {
      this.prepareMenuItemAria(item);
    }
    for (const label of this.root.querySelectorAll<HTMLElement>(':scope > .ui.label')) {
      this.prepareLabelAria(label);
    }
  }

  private prepareMenuItemAria(item: HTMLElement) {
    if (!item.id) item.id = generateElemId('_aria_dropdown_item_');
    item.setAttribute('role', this.isComboBox ? 'option' : 'menuitem');
    item.setAttribute('tabindex', '-1');
    for (const child of item.querySelectorAll('a, input, button')) {
      child.setAttribute('tabindex', '-1');
    }
  }

  private prepareLabelAria(label: HTMLElement) {
    if (!label.id) label.id = generateElemId('_aria_dropdown_label_');
    label.tabIndex = -1;
    const deleteIcon = label.querySelector('.delete.icon');
    if (deleteIcon) {
      deleteIcon.setAttribute('aria-hidden', 'false');
      const val = label.getAttribute('data-value') ?? '';
      const tmpl = window.config.i18n.remove_label_str;
      deleteIcon.setAttribute('aria-label', tmpl ? trString(tmpl, val) : `Remove ${val}`);
      deleteIcon.setAttribute('role', 'button');
    }
  }

  private initInitialSelection() {
    if (this.isMultiple) {
      const existingValues = new Set<string>();
      for (const label of this.root.querySelectorAll(':scope > .ui.label')) {
        const val = label.getAttribute('data-value') ?? '';
        if (val) existingValues.add(val);
      }
      const rawVal = this.hiddenInput?.value ?? (this.selectEl ? Array.from(this.selectEl.selectedOptions, (o) => o.value).join(',') : '');
      for (const val of rawVal.split(',').filter(Boolean)) {
        if (existingValues.has(val)) continue;
        const item = this.getItem(val);
        this.createLabel(val, item ? getItemText(item) : val);
      }
      for (const label of this.root.querySelectorAll(':scope > .ui.label')) {
        const item = this.getItem(label.getAttribute('data-value') ?? '');
        item?.classList.add('active', 'filtered');
      }
      this.updateMultiplePlaceholder();
      return;
    }

    if (this.selectEl) {
      const item = this.getItem(this.selectEl.value);
      if (item) this.applySingleSelection(item, this.selectEl.value, getItemText(item), true);
      return;
    }
    const hiddenValue = this.hiddenInput?.value;
    if (hiddenValue) {
      const item = this.getItem(hiddenValue);
      if (item) this.applySingleSelection(item, hiddenValue, getItemText(item), true);
    }
  }

  private bindEvents() {
    this.root.addEventListener('mousedown', () => this.root.classList.remove('keyboard-nav'));

    this.root.addEventListener('click', (e) => {
      const target = e.target as HTMLElement;

      const deleteIcon = target.closest('.ui.label > .delete.icon');
      if (deleteIcon) {
        e.preventDefault();
        e.stopPropagation();
        const label = deleteIcon.closest<HTMLElement>('.ui.label')!;
        this.removeLabel(label);
        return;
      }

      if (target.closest('.remove.icon')) {
        e.preventDefault();
        e.stopPropagation();
        this.clear(false);
        return;
      }

      const item = target.closest<HTMLElement>('.menu > .item');
      if (item && this.menu.contains(item)) {
        if (item.classList.contains('disabled')) return;
        this.selectItem(item);
        return;
      }

      if (target.closest('.menu')) return;
      if (target.closest('.ui.label')) return;

      if (this.inlineSearchInput && target === this.inlineSearchInput) {
        if (this.isHidden() && this.opts.showOnFocus !== false) this.show();
        return;
      }

      if (this.isHidden()) {
        this.show();
        this.inlineSearchInput?.focus();
      } else {
        this.hide();
      }
    });

    if (this.inlineSearchInput && this.opts.showOnFocus !== false) {
      this.inlineSearchInput.addEventListener('focus', () => {
        if (this.isHidden()) this.show();
      });
    }

    if (this.searchInput) {
      this.searchInput.addEventListener('input', () => {
        const query = this.searchInput!.value;
        this.updateSizer(query);
        if (this.isHidden()) this.show();
        if (this.opts.fetch?.url.includes('{query}')) {
          this.debouncedFetch?.(query);
        } else {
          this.filterLocal(query);
        }
      });
    }

    this.root.addEventListener('keydown', (e) => this.handleKeydown(e));
  }

  private handleKeydown(e: KeyboardEvent) {
    if (e.isComposing) return;

    if (e.key === 'ArrowDown' || e.key === 'ArrowUp') {
      e.preventDefault();
      this.root.classList.add('keyboard-nav');
      if (this.isHidden()) {
        this.show();
        return;
      }
      this.moveHighlight(e.key === 'ArrowDown' ? 1 : -1);
      return;
    }

    if (e.key === 'Enter') {
      if (this.isHidden()) {
        if (!this.inlineSearchInput) {
          e.preventDefault();
          this.show();
        }
        return;
      }
      const selected = this.itemsContainer.querySelector<HTMLElement>(':scope > .item.selected');
      if (selected && !selected.matches('.filtered, .tw-hidden, .hidden, .disabled')) {
        e.preventDefault();
        if (selected.matches('a[href], button, .js-aria-clickable') && !selected.hasAttribute('data-value')) {
          selected.click();
        } else {
          this.selectItem(selected);
        }
      } else if (this.opts.allowAdditions && this.searchInput?.value.trim()) {
        const query = this.searchInput.value.trim();
        e.preventDefault();
        this.addAdditionValue(query);
      }
      return;
    }

    if (e.key === ' ' && this.focusable === this.root) {
      e.preventDefault();
      if (this.isHidden()) this.show();
      else this.hide();
      return;
    }

    if (e.key === 'Backspace' && this.isMultiple && this.inlineSearchInput?.value === '') {
      const labels = this.root.querySelectorAll<HTMLElement>(':scope > .ui.label');
      const last = labels[labels.length - 1];
      if (last) this.removeLabel(last);
    }
  }

  private moveHighlight(delta: 1 | -1) {
    const visible = Array.from(this.itemsContainer.querySelectorAll<HTMLElement>(':scope > .item'))
      .filter((el) => !el.matches('.filtered, .tw-hidden, .hidden, .disabled'));
    if (!visible.length) return;
    const currentIdx = visible.findIndex((el) => el.classList.contains('selected'));
    let nextIdx: number;
    if (currentIdx === -1) {
      nextIdx = delta === 1 ? 0 : visible.length - 1;
    } else {
      nextIdx = (currentIdx + delta + visible.length) % visible.length;
    }
    for (const el of visible) el.classList.remove('selected');
    const nextEl = visible[nextIdx];
    nextEl.classList.add('selected');
    nextEl.scrollIntoView({block: 'nearest'});
    this.syncAriaActiveDescendant();
  }

  private syncAriaActiveDescendant() {
    const active = this.itemsContainer.querySelector<HTMLElement>(':scope > .item.selected') ??
      this.itemsContainer.querySelector<HTMLElement>(':scope > .item.active');
    if (active && !this.isHidden()) {
      this.focusable.setAttribute('aria-activedescendant', active.id);
    } else if (!this.isComboBox && this.isHidden()) {
      this.focusable.removeAttribute('aria-activedescendant');
    }
  }

  private selectItem(item: HTMLElement) {
    const value = getItemValue(item);
    const text = getItemText(item);

    if (typeof this.opts.action === 'function') {
      this.opts.action(text, value, item);
      return;
    }
    if (this.opts.action === 'nothing') return;
    if (this.opts.action === 'hide') {
      this.opts.onChange?.(value, text, item);
      this.hide();
      return;
    }

    if (this.isMultiple) {
      if (item.classList.contains('addition')) {
        this.addAdditionValue(value);
      } else {
        this.addMultipleValue(value, text, item, false);
        this.syncMultipleInput(false);
        this.opts.onChange?.(this.getValue(), text, item);
      }
      if (this.inlineSearchInput) {
        this.inlineSearchInput.value = '';
        this.updateSizer('');
        this.removeAdditionItem();
        this.filterLocal('');
        this.inlineSearchInput.focus();
      }
      return;
    }

    const currentValue = this.getValue();
    if (!this.opts.allowReselection && currentValue === value && !this.textEl?.classList.contains('default')) {
      this.hide();
      return;
    }
    this.applySingleSelection(item, value, text, false);
    this.hide();
  }

  private applySingleSelection(item: HTMLElement, value: string, text: string, silent: boolean) {
    for (const existing of this.itemsContainer.querySelectorAll(':scope > .item')) {
      existing.classList.remove('active', 'selected');
    }
    item.classList.add('active', 'selected');
    this.setBackingValue(value, silent);

    if (this.textEl) {
      if (item.querySelector('img, svg') || item.children.length > 0) {
        this.textEl.innerHTML = item.innerHTML;
      } else {
        this.textEl.textContent = text;
      }
      this.textEl.classList.remove('default', 'filtered');
    }
    if (!silent) this.opts.onChange?.(value, text, item);
  }

  private addMultipleValue(value: string, text: string, item: HTMLElement | null, silent: boolean) {
    if (!value) return;
    if (this.root.querySelector(`:scope > .ui.label[data-value="${CSS.escape(value)}"]`)) return;
    const label = this.createLabel(value, text);
    item?.classList.add('active', 'filtered');
    this.updateMultiplePlaceholder();
    if (!silent) this.opts.onAdd?.(value, text, item ?? label);
  }

  private addAdditionValue(value: string) {
    const trimmed = value.trim();
    if (!trimmed) return;
    this.addMultipleValue(trimmed, trimmed, null, false);
    this.syncMultipleInput(false);
    this.opts.onChange?.(this.getValue(), trimmed, null);
  }

  private createLabel(value: string, text: string): HTMLElement {
    const label = document.createElement('a');
    label.className = 'ui label transition visible tw-cursor-default';
    label.setAttribute('data-value', value);
    label.append(document.createTextNode(text));
    label.append(createElementFromHTML(svg('octicon-x', 16, 'delete icon')));

    const insertBeforeEl = this.inlineSearchInput ?? this.textEl ?? this.menu;
    this.root.insertBefore(label, insertBeforeEl);
    this.opts.onLabelCreate?.(label, value, text);
    this.prepareLabelAria(label);
    return label;
  }

  private removeLabel(label: HTMLElement) {
    const value = label.getAttribute('data-value') ?? '';
    const text = label.textContent ?? '';
    label.remove();
    const item = this.getItem(value);
    item?.classList.remove('active', 'selected', 'filtered');
    this.syncMultipleInput(false);
    this.updateMultiplePlaceholder();
    this.opts.onRemove?.(value, text, label);
    this.opts.onChange?.(this.getValue(), '', item);
  }

  private syncMultipleInput(silent: boolean) {
    const values = Array.from(this.root.querySelectorAll(':scope > .ui.label'), (el) => el.getAttribute('data-value') ?? '').filter(Boolean);
    const joined = values.join(',');
    this.setBackingValue(joined, silent, values);
  }

  private setBackingValue(value: string, silent: boolean, multiValues?: string[]) {
    let changed = false;
    if (this.hiddenInput) {
      changed = this.hiddenInput.value !== value;
      this.hiddenInput.value = value;
      this.hiddenInput.setAttribute('value', value);
      if (changed && !silent) this.hiddenInput.dispatchEvent(new Event('change', {bubbles: true}));
    }
    if (this.selectEl) {
      if (this.selectEl.multiple && multiValues) {
        const set = new Set(multiValues);
        for (const opt of this.selectEl.options) {
          const next = set.has(opt.value);
          if (opt.selected !== next) {
            opt.selected = next;
            changed = true;
          }
        }
      } else {
        changed = this.selectEl.value !== value;
        this.selectEl.value = value;
      }
      if (changed && !silent) this.selectEl.dispatchEvent(new Event('change', {bubbles: true}));
    }
  }

  private updateMultiplePlaceholder() {
    if (!this.textEl || !this.hasDefaultPlaceholder) return;
    const hasLabels = this.root.querySelector(':scope > .ui.label') !== null;
    this.textEl.classList.toggle('filtered', hasLabels);
  }

  private updateSizer(query: string) {
    if (!this.sizerEl || !this.inlineSearchInput) return;
    this.sizerEl.textContent = query;
    this.inlineSearchInput.style.width = query ? `${this.sizerEl.getBoundingClientRect().width + 8}px` : '';
  }

  private filterLocal(query: string) {
    const mode = this.opts.fullTextSearch ?? 'exact';
    let visibleCount = 0;
    let hasExactMatch = false;
    const trimmed = query.trim().toLowerCase();

    for (const item of this.itemsContainer.querySelectorAll<HTMLElement>(':scope > .item')) {
      if (item.classList.contains('addition')) continue;
      if (item.classList.contains('item-from-input')) {
        if (trimmed) visibleCount++;
        continue;
      }
      if (this.isMultiple && item.classList.contains('active')) continue;
      const matches = matchesSearch(item, query, mode);
      item.classList.toggle('filtered', !matches);
      if (matches) {
        visibleCount++;
        if (trimmed && getItemValue(item).toLowerCase() === trimmed) hasExactMatch = true;
      }
    }

    if (this.opts.allowAdditions && trimmed && !hasExactMatch) {
      this.ensureAdditionItem(query.trim());
      visibleCount++;
    } else {
      this.removeAdditionItem();
    }

    if (this.opts.hideDividers === 'empty') {
      hideScopedEmptyDividers(this.itemsContainer);
    }
    this.toggleEmptyMessage(visibleCount === 0);
  }

  private ensureAdditionItem(text: string) {
    let addition = this.itemsContainer.querySelector<HTMLElement>(':scope > .item.addition');
    if (!addition) {
      addition = document.createElement('div');
      addition.className = 'item addition';
      this.prepareMenuItemAria(addition);
      this.itemsContainer.prepend(addition);
    }
    addition.setAttribute('data-value', text);
    addition.innerHTML = html`Add <b>${text}</b>`;
  }

  private removeAdditionItem() {
    this.itemsContainer.querySelector(':scope > .item.addition')?.remove();
  }

  private toggleEmptyMessage(showEmpty: boolean) {
    let msg = this.itemsContainer.querySelector<HTMLElement>(':scope > .message');
    if (showEmpty) {
      if (!msg) {
        msg = document.createElement('div');
        msg.className = 'message';
        msg.textContent = this.root.getAttribute('data-no-results') ?? 'No results found.';
        this.itemsContainer.append(msg);
      }
      toggleElem(msg, true);
    } else if (msg) {
      toggleElem(msg, false);
    }
  }

  private applyDirection() {
    this.menu.classList.remove('left');
    if (this.opts.direction === 'upward') {
      this.root.classList.add('upward');
    } else if (this.opts.direction === 'downward') {
      this.root.classList.remove('upward');
    } else if (!this.isStaticUpward) {
      this.root.classList.remove('upward');
      const rootRect = this.root.getBoundingClientRect();
      const menuHeight = this.menu.offsetHeight;
      const spaceBelow = document.documentElement.clientHeight - rootRect.bottom;
      if (spaceBelow < menuHeight && rootRect.top > spaceBelow) {
        this.root.classList.add('upward');
      }
    }
    if (this.menu.getBoundingClientRect().right > document.documentElement.clientWidth) {
      this.menu.classList.add('left');
    }
  }

  private rebuildDebouncedFetch() {
    if (!this.opts.fetch) {
      this.debouncedFetch = null;
      return;
    }
    const wait = this.opts.fetch.throttle ?? 250;
    this.debouncedFetch = debounce((q: string) => this.performFetch(q), wait);
  }

  private async performFetch(query: string) {
    const fetchOpts = this.opts.fetch;
    if (!fetchOpts) return;

    this.abortController?.abort();
    const controller = new AbortController();
    this.abortController = controller;
    this.lastFetchQuery = query;

    const url = fetchOpts.url.replace('{query}', () => encodeURIComponent(query));
    this.root.classList.add('loading');
    try {
      const resp = await GET(url, {signal: controller.signal});
      if (controller.signal.aborted || !resp.ok) return;
      const data = await resp.json();
      if (controller.signal.aborted) return;
      const items = fetchOpts.onResponse ? fetchOpts.onResponse(data, query) : (data.results ?? []);
      this.renderDynamicItems(items);
      if (this.opts.hideDividers === 'empty') {
        hideScopedEmptyDividers(this.itemsContainer);
      }
      this.opts.onMenuUpdated?.();
    } catch (err) {
      if (controller.signal.aborted || isNetworkError(err)) return;
      throw err;
    } finally {
      if (this.abortController === controller) {
        this.abortController = null;
        this.root.classList.remove('loading');
      }
    }
  }

  private renderDynamicItems(items: DropdownItemData[]) {
    for (const existing of this.itemsContainer.querySelectorAll('[data-item-dynamic="true"]')) {
      existing.remove();
    }
    const frag = document.createDocumentFragment();
    for (const entry of items) {
      let el: HTMLElement;
      if ('type' in entry) {
        el = createElementFromHTML(entry.html);
      } else {
        el = document.createElement('div');
        el.className = entry.class ? (entry.class.includes('item') ? entry.class : `item ${entry.class}`) : 'item';
        el.setAttribute('data-value', String(entry.value));
        if (entry.text !== undefined) el.setAttribute('data-text', entry.text);
        el.innerHTML = entry.name;
        if (entry.selected) el.classList.add('selected', 'active');
      }
      el.setAttribute('data-item-dynamic', 'true');
      this.prepareMenuItemAria(el);
      frag.append(el);
    }
    this.itemsContainer.append(frag);
    this.syncAriaActiveDescendant();
  }
}

export function initDropdown(el: Element, opts?: DropdownOptions): Dropdown {
  const existing = dropdownInstances.get(el);
  if (existing) {
    if (opts) existing.setOptions(opts);
    return existing;
  }
  return new Dropdown(el, opts);
}

export function getDropdown(el: Element): Dropdown | null {
  return dropdownInstances.get(el) ?? null;
}

export function hideScopedEmptyDividers(container: Element) {
  const visibleItems: Element[] = [];
  const curScopeVisibleItems: Element[] = [];
  let curScope: string = '', lastVisibleScope: string = '';
  const isDivider = (item: Element) => item.classList.contains('divider');
  const isScopedDivider = (item: Element) => isDivider(item) && item.hasAttribute('data-scope');
  const hideDivider = (item: Element) => item.classList.add('hidden');
  const showDivider = (item: Element) => item.classList.remove('hidden');
  const isHidden = (item: Element) => item.classList.contains('hidden') || item.classList.contains('filtered') || item.classList.contains('tw-hidden');
  const handleScopeSwitch = (itemScope: string) => {
    if (curScopeVisibleItems.length === 1 && isScopedDivider(curScopeVisibleItems[0])) {
      hideDivider(curScopeVisibleItems[0]);
    } else if (curScopeVisibleItems.length) {
      if (isScopedDivider(curScopeVisibleItems[0]) && lastVisibleScope === curScope) {
        hideDivider(curScopeVisibleItems[0]);
        curScopeVisibleItems.shift();
      }
      visibleItems.push(...curScopeVisibleItems);
      lastVisibleScope = curScope;
    }
    curScope = itemScope;
    curScopeVisibleItems.length = 0;
  };

  queryElems(container, '.divider', showDivider);

  for (const item of container.children) {
    const itemScope = item.getAttribute('data-scope') || '';
    if (itemScope !== curScope) {
      handleScopeSwitch(itemScope);
    }
    if (!isHidden(item)) {
      curScopeVisibleItems.push(item);
    }
  }
  handleScopeSwitch('');

  while (visibleItems.length) {
    if (!isDivider(visibleItems[0])) break;
    hideDivider(visibleItems[0]);
    visibleItems.shift();
  }
  while (visibleItems.length) {
    if (!isDivider(visibleItems[visibleItems.length - 1])) break;
    hideDivider(visibleItems[visibleItems.length - 1]);
    visibleItems.pop();
  }
  for (let i = 0; i < visibleItems.length - 1; i++) {
    if (!visibleItems[i].matches('.divider')) continue;
    if (visibleItems[i + 1].matches('.divider')) hideDivider(visibleItems[i]);
  }
}
