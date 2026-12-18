import {addDelegatedEventListener} from '../utils/dom.ts';

const maxScale = 2;
const fitMargin = 24;

function initZoomAndPan(graph: HTMLElement) {
  const canvas = graph.querySelector<HTMLElement>('.citation-graph-canvas')!;
  let scale = 1, fitScale = 1, left = 0, top = 0;
  let fitted = true; // the whole graph stays in view until the reader zooms or drags

  const bounds = {left: Infinity, top: Infinity, right: 0, bottom: 0};
  const include = (x: number, y: number, width: number, height: number) => {
    bounds.left = Math.min(bounds.left, x);
    bounds.top = Math.min(bounds.top, y);
    bounds.right = Math.max(bounds.right, x + width);
    bounds.bottom = Math.max(bounds.bottom, y + height);
  };
  for (const node of canvas.querySelectorAll<HTMLElement>('.citation-node')) {
    include(node.offsetLeft - node.offsetWidth / 2, node.offsetTop - node.offsetHeight / 2, node.offsetWidth, node.offsetHeight);
  }
  for (const edge of canvas.querySelectorAll<SVGPathElement>('.citation-edge')) {
    const box = edge.getBBox();
    include(box.x, box.y, box.width, box.height);
  }

  const apply = () => {
    // the middle of the view always shows some part of the graph
    left = Math.min(Math.max(left, graph.clientWidth / 2 - bounds.right * scale), graph.clientWidth / 2 - bounds.left * scale);
    top = Math.min(Math.max(top, graph.clientHeight / 2 - bounds.bottom * scale), graph.clientHeight / 2 - bounds.top * scale);
    canvas.style.transform = `translate(${left}px, ${top}px) scale(${scale})`;
    graph.style.touchAction = fitted ? 'pan-y' : 'none'; // one finger scrolls the page until zoomed, then pans the graph
  };
  const fit = () => {
    fitted = true;
    fitScale = Math.min(1, (graph.clientWidth - 2 * fitMargin) / (bounds.right - bounds.left), (graph.clientHeight - 2 * fitMargin) / (bounds.bottom - bounds.top));
    scale = fitScale;
    left = (graph.clientWidth - (bounds.left + bounds.right) * scale) / 2;
    top = (graph.clientHeight - (bounds.top + bounds.bottom) * scale) / 2;
    apply();
  };
  const zoom = (factor: number, x = graph.clientWidth / 2, y = graph.clientHeight / 2) => {
    const next = Math.min(Math.max(scale * factor, fitScale), maxScale);
    if (next === scale) return false;
    if (next === fitScale) {
      fit();
      return true;
    }
    fitted = false;
    left = x - (x - left) * next / scale;
    top = y - (y - top) * next / scale;
    scale = next;
    apply();
    return true;
  };

  addDelegatedEventListener(graph, 'click', '[data-zoom]', (button: HTMLElement) => {
    const action = button.getAttribute('data-zoom')!;
    if (action === 'fit') fit();
    else zoom(action === 'in' ? 1.3 : 1 / 1.3);
  });

  graph.addEventListener('wheel', (e) => {
    const rect = graph.getBoundingClientRect();
    const delta = e.deltaY * (e.deltaMode === WheelEvent.DOM_DELTA_LINE ? 16 : 1);
    const zoomed = zoom(Math.exp(-delta * (e.ctrlKey ? 0.01 : 0.0015)), e.clientX - rect.left, e.clientY - rect.top); // touchpads report a pinch as ctrl+wheel with small steps
    if (zoomed || e.ctrlKey) e.preventDefault(); // at the limits the wheel scrolls the page
  }, {passive: false});

  const pointers = new Map<number, {x: number, y: number}>();
  let dragged = false;
  let travelled = 0;
  graph.addEventListener('pointerdown', (e) => {
    if (e.button !== 0 || (e.target as Element).closest('.citation-graph-controls')) return;
    if (!pointers.size) {
      dragged = false;
      travelled = 0;
    }
    pointers.set(e.pointerId, {x: e.clientX, y: e.clientY});
  });
  graph.addEventListener('pointermove', (e) => {
    const last = pointers.get(e.pointerId);
    if (!last) return;
    const dx = e.clientX - last.x, dy = e.clientY - last.y;
    travelled += Math.hypot(dx, dy);
    if (!dragged && pointers.size === 1 && travelled < 5) return; // still a click on a card
    if (!dragged) {
      dragged = true;
      graph.classList.add('dragging');
    }
    graph.setPointerCapture(e.pointerId);
    const other = Array.from(pointers).find(([id]) => id !== e.pointerId)?.[1];
    pointers.set(e.pointerId, {x: e.clientX, y: e.clientY});
    if (other) {
      const rect = graph.getBoundingClientRect();
      const before = Math.hypot(last.x - other.x, last.y - other.y), after = Math.hypot(e.clientX - other.x, e.clientY - other.y);
      if (before) zoom(after / before, (e.clientX + other.x) / 2 - rect.left, (e.clientY + other.y) / 2 - rect.top);
    } else {
      fitted = false;
      left += dx;
      top += dy;
      apply();
    }
  });
  for (const type of ['pointerup', 'pointercancel'] as const) {
    window.addEventListener(type, (e) => {
      if (!pointers.delete(e.pointerId) || pointers.size) return;
      graph.classList.remove('dragging');
      setTimeout(() => dragged = false, 0); // after the click that ends the drag
    });
  }
  graph.addEventListener('click', (e) => {
    if (!dragged || (e.target as Element).closest('.citation-graph-controls')) return;
    e.preventDefault(); // releasing a drag on a card must not open the paper
    e.stopPropagation();
  }, {capture: true});

  addDelegatedEventListener(graph, 'focusin', '.citation-node', (node: HTMLElement) => {
    if (fitted || !node.matches(':focus-visible')) return;
    left = graph.clientWidth / 2 - node.offsetLeft * scale;
    top = graph.clientHeight / 2 - node.offsetTop * scale;
    apply();
  });

  new ResizeObserver(() => fitted ? fit() : apply()).observe(graph);
  fit();
  graph.classList.add('ready');
}

export function initCitationGraph(graph: HTMLElement) {
  initZoomAndPan(graph);

  const highlight = (node: HTMLElement) => {
    const linked = new Set([node.getAttribute('data-id')]);
    for (const edge of graph.querySelectorAll('.citation-edge')) {
      const ends = [edge.getAttribute('data-from'), edge.getAttribute('data-to')];
      const touches = ends.includes(node.getAttribute('data-id'));
      edge.classList.toggle('linked', touches);
      if (touches) for (const id of ends) linked.add(id);
    }
    for (const other of graph.querySelectorAll('.citation-node')) {
      other.classList.toggle('linked', linked.has(other.getAttribute('data-id')));
    }
    graph.classList.add('has-focus');
  };
  for (const type of ['mouseover', 'focusin']) addDelegatedEventListener(graph, type, '.citation-node', highlight);
  for (const type of ['mouseout', 'focusout']) addDelegatedEventListener(graph, type, '.citation-node', () => graph.classList.remove('has-focus'));
}
