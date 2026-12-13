// Small SVG charts: columns and lines sharing the same frame, tooltip and
// keyboard navigation. Every chart comes with a table of its values.

import { element } from './dom.js';

const MARGIN = { top: 20, right: 12, bottom: 24, left: 36 };
const MAX_BAR = 24;
const GAP = 2;
const RADIUS = 4;
const LABEL_WIDTH = 52;

function svg(tag, attributes = {}, ...children) {
  const node = document.createElementNS('http://www.w3.org/2000/svg', tag);
  for (const [name, value] of Object.entries(attributes)) node.setAttribute(name, value);
  node.append(...children);
  return node;
}

/** Round axis ticks covering 0 to max, whole numbers only. */
export function ticks(max, count = 4) {
  const raw = Math.max(max, 1) / count;
  const power = 10 ** Math.floor(Math.log10(raw));
  const step = Math.max(1, [1, 2, 5, 10].map((m) => m * power).find((s) => s >= raw));
  return Array.from({ length: Math.ceil(Math.max(max, 1) / step) + 1 }, (_, i) => i * step);
}

// Bar from the baseline to y, rounded at the far end only.
function bar(x, width, base, y, className) {
  const height = Math.abs(base - y);
  const r = Math.min(RADIUS, width / 2, height);
  const s = y < base ? 1 : -1;
  return svg('path', {
    class: className,
    d: `M${x},${base}V${y + s * r}Q${x},${y} ${x + r},${y}H${x + width - r}Q${x + width},${y} ${x + width},${y + s * r}V${base}Z`,
  });
}

function tooltip(title, rows) {
  return [
    element('strong', { textContent: title }),
    ...rows.map(({ value, label, className }) => element('span', {},
      element('i', { className: `key ${className ?? ''}` }), element('b', { textContent: value }), ` ${label}`)),
  ];
}

export function placeTip(tip, box, x, y) {
  tip.hidden = false;
  tip.style.left = `${Math.max(0, Math.min(x - tip.offsetWidth / 2, box.clientWidth - tip.offsetWidth))}px`;
  tip.style.top = `${y}px`;
}

/**
 * Draws a chart in box and redraws it when the width changes.
 * spec.type is 'line' or 'columns', spec.describe(i) returns the title and the
 * rows of the tooltip.
 */
export function draw(box, spec) {
  box.observer?.disconnect();
  let width = 0;
  box.observer = new ResizeObserver(() => {
    if (box.clientWidth === width || box.clientWidth === 0) return;
    width = box.clientWidth;
    render(box, spec, width);
  });
  box.observer.observe(box);
}

function render(box, spec, width) {
  const { count, series, labels, height = 200, margin = MARGIN, format = String } = spec;
  const positive = ticks(spec.max, spec.ticks);
  const negative = spec.min ? ticks(-spec.min).filter((t) => t > 0).map((t) => -t) : [];
  const step = Math.max(positive[1], negative.length ? -negative[0] : 0);
  const top = Math.ceil(spec.max / step || 1) * step;
  const bottom = spec.min ? Math.floor(spec.min / step) * step : 0;
  const inner = { width: width - margin.left - margin.right, height: height - margin.top - margin.bottom };
  const band = inner.width / (spec.type === 'line' ? Math.max(count - 1, 1) : count);
  const xOf = (i) => margin.left + (spec.type === 'line' ? i * band : (i + 0.5) * band);
  const yOf = (v) => margin.top + ((top - v) / (top - bottom)) * inner.height;

  const root = svg('svg', { width, height, viewBox: `0 0 ${width} ${height}`, role: 'img', tabindex: 0, 'aria-label': spec.summary });
  for (let v = bottom; v <= top; v += step) {
    const y = Math.round(yOf(v)) + 0.5;
    root.append(
      svg('line', { class: v === 0 ? 'axis' : 'grid', x1: margin.left, x2: width - margin.right, y1: y, y2: y }),
      svg('text', { class: 'tick', x: margin.left - 6, y: y + 4, 'text-anchor': 'end' }, format(Math.abs(v))),
    );
  }
  const every = Math.max(1, Math.ceil((spec.labelWidth ?? LABEL_WIDTH) / band));
  labels.forEach((text, i) => {
    // Counted from the end so that the latest date is always written.
    if ((count - 1 - i) % every !== 0) return;
    const x = xOf(i);
    // The last label of a line is aligned on its end and needs more room.
    if (spec.type === 'line' && i < count - 1 && xOf(count - 1) - x < (spec.labelWidth ?? LABEL_WIDTH) * 1.5) return;
    const anchor = spec.type !== 'line' ? 'middle' : i === count - 1 && count > 1 ? 'end' : x < margin.left + 20 ? 'start' : 'middle';
    root.append(svg('text', { class: 'tick', x, y: height - 6, 'text-anchor': anchor }, text));
  });

  const cursor = svg(spec.type === 'line' ? 'line' : 'rect', { class: spec.type === 'line' ? 'cursor' : 'hover', visibility: 'hidden', y1: margin.top, y2: margin.top + inner.height });
  root.append(cursor);
  if (spec.type === 'line') lines(root, series, xOf, yOf);
  else columns(root, spec, band, xOf, yOf, format);

  const tip = element('div', { className: 'tip', hidden: true });
  let active = -1;
  const show = (i) => {
    active = Math.max(0, Math.min(count - 1, i));
    const x = xOf(active);
    if (spec.type === 'line') {
      cursor.setAttribute('x1', x);
      cursor.setAttribute('x2', x);
    } else {
      for (const [name, value] of Object.entries({ x: x - band / 2, y: margin.top, width: band, height: inner.height })) cursor.setAttribute(name, value);
    }
    cursor.setAttribute('visibility', 'visible');
    const { title, rows } = spec.describe(active);
    tip.replaceChildren(...tooltip(title, rows));
    placeTip(tip, box, x, height);
  };
  const hide = () => {
    active = -1;
    tip.hidden = true;
    cursor.setAttribute('visibility', 'hidden');
  };
  const follow = (event) => {
    const x = event.clientX - root.getBoundingClientRect().left - margin.left;
    show(spec.type === 'line' ? Math.round(x / band) : Math.floor(x / band));
  };
  root.addEventListener('pointermove', follow);
  root.addEventListener('pointerdown', follow);
  root.addEventListener('pointerleave', hide);
  root.addEventListener('blur', hide);
  root.addEventListener('focus', () => { if (active < 0) show(count - 1); });
  root.addEventListener('keydown', (event) => {
    const move = { ArrowLeft: -1, ArrowRight: 1 }[event.key];
    if (event.key === 'Escape') hide();
    if (!move) return;
    event.preventDefault();
    show(active + move);
  });
  box.replaceChildren(root, tip);
}

function columns(root, spec, band, xOf, yOf, format) {
  const { series, stacked } = spec;
  const slots = stacked ? 1 : series.length;
  const thickness = Math.max(1, Math.min(MAX_BAR, (band * 0.8 - GAP * (slots - 1)) / slots));
  const full = slots * thickness + (slots - 1) * GAP;
  series.forEach(({ values, className, labelled }, s) => {
    values.forEach((value, i) => {
      if (!value) return;
      const x = xOf(i) - full / 2 + (stacked ? 0 : s * (thickness + GAP));
      root.append(bar(x, thickness, yOf(0), yOf(value), `fill ${className}`));
      if (labelled && band >= 36) {
        root.append(svg('text', { class: 'value', x: x + thickness / 2, y: yOf(value) - 5, 'text-anchor': 'middle' }, format(value)));
      }
    });
  });
}

function lines(root, series, xOf, yOf) {
  for (const { values, className, step, area } of series) {
    let path = '';
    let previous = null;
    values.forEach((value, i) => {
      if (value !== null) {
        if (previous === null) path += `M${xOf(i)},${yOf(value)}`;
        else path += step ? `H${xOf(i)}V${yOf(value)}` : `L${xOf(i)},${yOf(value)}`;
      }
      previous = value;
    });
    if (area) {
      root.append(svg('path', { class: `area ${className}`, d: `${path}V${yOf(0)}H${xOf(0)}Z` }));
    }
    root.append(svg('path', { class: `line ${className}`, d: path }));
    const last = values.findLastIndex((v) => v !== null);
    if (last >= 0) root.append(svg('circle', { class: `dot-end ${className}`, cx: xOf(last), cy: yOf(values[last]), r: 4 }));
  }
}

/** Collapsed table with the values of a chart, built when opened. */
export function dataTable(headers, rows) {
  const details = element('details', { className: 'data' }, element('summary', { textContent: 'Voir les données' }));
  details.addEventListener('toggle', () => {
    if (details.childElementCount > 1) return;
    const head = element('tr', {}, ...headers.map((h) => element('th', { scope: 'col', textContent: h })));
    const body = rows().map(([first, ...cells]) => element('tr', {},
      element('th', { scope: 'row', textContent: first }), ...cells.map((c) => element('td', { textContent: c }))));
    details.append(element('div', { className: 'scroll' },
      element('table', {}, element('thead', {}, head), element('tbody', {}, ...body))));
  });
  return details;
}
