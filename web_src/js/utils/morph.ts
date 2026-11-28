import {Idiomorph} from 'idiomorph';
import {createElementFromHTML, generateElemId} from './dom.ts';

type ProtectedMorphElements = Record<string, string>;

export function protectMorphElements(el: Element): ProtectedMorphElements {
  // Some components like Dropdown manage their internal states and styles.
  // If morph changes any style or layout, then the Dropdown will stop working.
  // So, protect such fragile components ahead, then morph, then recover.
  const ret: ProtectedMorphElements = {};
  for (const it of el.querySelectorAll('.ui.dropdown, [data-morph-protect]')) {
    const id = generateElemId();
    ret[id] = it.outerHTML;
    it.setAttribute('data-morph-protect', id);
  }
  return ret;
}

export function recoverMorphElements(el: Element, protectedElems: ProtectedMorphElements) {
  for (const [id, html] of Object.entries(protectedElems)) {
    const it = el.querySelector(`[data-morph-protect="${CSS.escape(id)}"]`);
    if (!it) continue;
    it.replaceWith(createElementFromHTML(html));
  }
}

export type MorphElementOptions = {
  morphStyle: 'innerHTML' | 'outerHTML';
};

export function morphElementWithProtection(el: Element, newEl: Element, opts: MorphElementOptions): Element {
  const protectedElems = protectMorphElements(newEl);
  const selectorSkipElems = '.ui.dropdown.active';
  const nodes = Idiomorph.morph(el, newEl, {
    morphStyle: opts.morphStyle,
    callbacks: {
      beforeNodeMorphed: (oldNode /* , newNode */) => {
        if (!(oldNode instanceof Element)) return true;

        // If the end user is operating a row, then don't refresh its content.
        // Otherwise, there will be more edge cases and inconsistencies, e.g.: dropdown still shows old items but the icon has changed.
        const oldNodeMorphWholeAndSkipChild = oldNode.matches('[data-morph-whole]') && oldNode.querySelector(selectorSkipElems);

        // If the element should be skipped, don't morph it
        const oldNodeShouldSkip = oldNode.matches(selectorSkipElems);

        const shouldSkip = oldNodeMorphWholeAndSkipChild || oldNodeShouldSkip;
        return !shouldSkip;
      },
    },
  });
  const morphedElem = nodes[0] as Element;
  recoverMorphElements(morphedElem, protectedElems);
  return morphedElem;
}
