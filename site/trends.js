import { LEADS, byMonth, dateOf, flows, fullByLead, daily, moves, openSeats, prepare, reopenings, select } from './analysis.js';
import { dataTable, draw, placeTip } from './charts.js';
import { $, element, formatDate, plural } from './dom.js';

const HORIZON = 90;
const ROWS = 12;
const PANELS = 12;
const LEVELS = [1, 4, 8, 13, 21];
const WATCHED = 'watched';
const FRANCE = 'all';

const shortDate = new Intl.DateTimeFormat('fr-FR', { day: 'numeric', month: 'short', timeZone: 'UTC' });
const shortMonth = new Intl.DateTimeFormat('fr-FR', { month: 'short', timeZone: 'UTC' });
const shortDay = (day) => shortDate.format(new Date(dateOf(day)));
const percent = (value) => `${Math.round(value)} %`;
const decimal = (value) => value.toLocaleString('fr-FR', { maximumFractionDigits: 1 });

let data;
let centres;
let isWatched;
let showAll = {};

export function initTrends(history, list, watched) {
  data = prepare(history);
  centres = list;
  isWatched = watched;
  const located = centres.filter((c) => c.sessions.length > 0).sort((a, b) => (a.km ?? Infinity) - (b.km ?? Infinity));
  $('scope').append(
    element('option', { value: WATCHED, textContent: 'Centres surveillés' }),
    element('option', { value: FRANCE, textContent: 'Toute la France' }),
    element('optgroup', { label: 'Un centre' }, ...located.map((c) => element('option', { value: c.id, textContent: placeName(c) }))),
  );
  for (const id of ['scope', 'period']) {
    $(id).addEventListener('change', () => {
      showAll = {};
      renderTrends();
    });
  }
}

// Clubs are better known by their city, unless several share it.
function placeName(centre) {
  const shared = centres.filter((c) => c.city === centre.city).length > 1;
  return centre.city && !shared ? centre.city : [centre.city, centre.name].filter(Boolean).join(', ');
}

export function renderTrends() {
  const scope = $('scope').value;
  const days = Number($('period').value);
  const since = days ? data.last - days : -Infinity;
  const kept = centres.filter((c) => scope === FRANCE || (scope === WATCHED ? isWatched(c) : c.id === scope));
  const ids = new Set(kept.map((c) => c.id));
  const view = select(data, (id) => scope === FRANCE || ids.has(id), since);
  const list = moves(view);
  const open = reopenings(view, list);

  $('trends-note').textContent = `${plural(data.days.length, 'jour')} de relevés depuis le ${formatDate(dateOf(data.first))}.`;
  renderTiles(view, kept, list, open);
  renderLead(view, scope === FRANCE ? null : select(data, () => true, since));
  renderMonths(kept);
  renderOpen(view);
  renderFlows(view, list);
  renderReopenings(open);
  renderSessions(view, kept);
}

/** Replaces the content of a figure: subtitle, legend, body, table. */
function fill(id, { note, legend = [], table, empty }, paint) {
  const figure = $(id);
  const body = element('div', { className: 'plot' });
  figure.querySelector('.note').textContent = note ?? '';
  figure.querySelector('.body').replaceChildren(
    ...(legend.length > 0 && !empty ? [element('ul', { className: 'keys' }, ...legend.map(([className, text]) => element('li', {}, element('i', { className: `key ${className}` }), text)))] : []),
    empty ? element('p', { className: 'empty', textContent: empty }) : body,
    ...(table && !empty ? [table] : []),
  );
  if (!empty) paint(body);
}

const NEED_TWO_DAYS = 'Le graphique apparaîtra après deux jours de relevés.';

function renderTiles(view, kept, list, open) {
  const sessions = kept.flatMap((c) => c.sessions.map((s) => ({ ...s, place: placeName(c) })));
  const free = sessions.filter((s) => s.places > 0).sort((a, b) => a.date.localeCompare(b.date));
  const seats = free.reduce((sum, s) => sum + s.places, 0);
  const weeks = (view.last - view.since) / 7;
  const taken = list.reduce((sum, { from, to }) => sum + Math.max((from ?? to) - to, 0), 0);
  const tiles = [
    ['Places restantes', seats.toLocaleString('fr-FR'), `${free.length} sessions ouvertes sur ${sessions.length}`],
    ['Prochaine place', free.length ? shortDate.format(new Date(free[0].date)) : 'Aucune', free.length ? `${free[0].place}, ${plural(free[0].places, 'place')}` : 'Toutes les sessions sont complètes'],
    ['Réouvertures', String(open.count), open.median === null ? 'sessions complètes redevenues libres' : `reprises en ${decimal(open.median)} j (médiane)`],
    ['Places prises', weeks >= 1 ? decimal(taken / weeks) : String(taken), weeks >= 1 ? 'par semaine en moyenne' : 'depuis le début des relevés'],
  ];
  $('tiles').replaceChildren(...tiles.map(([label, value, note]) => element('li', {},
    element('span', { textContent: label }), element('strong', { textContent: value }), element('small', { textContent: note }))));
}

function renderLead(view, reference) {
  const here = fullByLead(view);
  const france = reference && fullByLead(reference);
  const share = ({ full, total }) => (total ? (100 * full) / total : null);
  const half = here.findIndex((r, i) => r.total >= 3 && here.slice(i).every((next) => !next.total || share(next) >= 50));
  const text = ({ full, total }) => (total ? `${full} sur ${total}` : 'aucune session');
  fill('lead', {
    note: half >= 0 ? `Au moins une session sur deux est complète ${LEADS[half].text}.` : 'Part des sessions complètes selon le temps restant.',
    legend: france ? [['s1', 'Sélection'], ['context', 'Toute la France']] : [],
    table: dataTable(['Délai', 'Complètes', 'Part', ...(france ? ['France'] : [])], () => LEADS.map((l, i) => [
      l.text, text(here[i]), here[i].total ? percent(share(here[i])) : '', ...(france ? [france[i].total ? percent(share(france[i])) : ''] : []),
    ])),
  }, (box) => draw(box, {
    type: 'columns',
    count: LEADS.length,
    labels: LEADS.map((l) => l.label),
    labelWidth: 36,
    max: 100,
    format: percent,
    margin: { top: 20, right: 4, bottom: 24, left: 44 },
    series: [
      { values: here.map(share), className: 's1', labelled: true },
      ...(france ? [{ values: france.map(share), className: 'context' }] : []),
    ],
    summary: 'Part des sessions complètes selon le nombre de semaines avant l\'examen',
    describe: (i) => ({
      title: LEADS[i].text,
      rows: [
        { className: 's1', value: here[i].total ? percent(share(here[i])) : '–', label: `complètes (${text(here[i])})` },
        ...(france ? [{ className: 'context', value: france[i].total ? percent(share(france[i])) : '–', label: 'en France' }] : []),
      ],
    }),
  }));
}

function renderMonths(kept) {
  const byId = new Map(kept.map((c) => [c.id, c]));
  const { centres: rows, months } = byMonth(kept.flatMap((c) => c.sessions));
  const ids = [...rows.keys()].sort((a, b) => (byId.get(a).km ?? Infinity) - (byId.get(b).km ?? Infinity));
  const visible = showAll.months ? ids : ids.slice(0, ROWS);
  fill('months', { empty: ids.length === 0 && 'Aucune session à venir pour cette sélection.' }, (box) => {
    const tip = element('div', { className: 'tip', hidden: true });
    const place = (button) => {
      const [outer, inner] = [box.getBoundingClientRect(), button.getBoundingClientRect()];
      placeTip(tip, box, inner.left - outer.left + inner.width / 2, inner.bottom - outer.top + 4);
    };
    let current = null;
    const cell = (centre, month) => {
      const sessions = rows.get(centre.id).get(month);
      if (!sessions) return element('td');
      const places = sessions.reduce((sum, s) => sum + s.places, 0);
      const button = element('button', { type: 'button', className: `cell l${LEVELS.filter((min) => places >= min).length}`, textContent: places });
      const label = `${placeName(centre)}, ${monthName(month, true)}`;
      button.setAttribute('aria-label', `${label} : ${places ? plural(places, 'place') : 'complet'}`);
      const show = () => {
        tip.replaceChildren(element('strong', { textContent: label }),
          ...sessions.map((s) => element('span', {}, element('b', { textContent: s.places ? plural(s.places, 'place') : 'Complet' }), ` ${formatDate(s.date)} ${s.time}`)));
        current = button;
        place(button);
      };
      const hide = () => {
        current = null;
        tip.hidden = true;
      };
      for (const type of ['pointerenter', 'focus', 'click']) button.addEventListener(type, show);
      for (const type of ['pointerleave', 'blur']) button.addEventListener(type, hide);
      return element('td', {}, button);
    };
    const head = element('tr', {}, element('th', { scope: 'col', textContent: 'Centre' }),
      ...months.map((m) => element('th', { scope: 'col', textContent: monthName(m) })));
    const body = visible.map((id) => element('tr', {},
      element('th', { scope: 'row', textContent: placeName(byId.get(id)), title: byId.get(id).name }), ...months.map((m) => cell(byId.get(id), m))));
    const scroll = element('div', { className: 'scroll' }, element('table', { className: 'heat' }, element('thead', {}, head), element('tbody', {}, ...body)));
    scroll.addEventListener('scroll', () => { if (current) place(current); });
    box.append(scroll, tip);
    if (visible.length < ids.length) box.after(moreButton(`Afficher les ${ids.length} centres`, 'months', () => renderMonths(kept)));
  });
}

function monthName(month, long = false) {
  const date = new Date(`${month}-01`);
  if (long) return date.toLocaleDateString('fr-FR', { month: 'long', year: 'numeric', timeZone: 'UTC' });
  return month.endsWith('-01') ? `${shortMonth.format(date)} ${month.slice(2, 4)}` : shortMonth.format(date);
}

function moreButton(textContent, name, render) {
  const button = element('button', { type: 'button', className: 'more', textContent });
  button.addEventListener('click', () => {
    showAll[name] = true;
    render();
  });
  return button;
}

function renderOpen(view) {
  const values = openSeats(view, HORIZON);
  const change = values.length > 1 ? values.at(-1).places - values[0].places : 0;
  fill('open', {
    note: `Examens des ${HORIZON} jours suivants${change ? `, ${change > 0 ? '+' : '−'}${plural(Math.abs(change), 'place')} sur la période` : ''}.`,
    empty: values.length < 2 && NEED_TWO_DAYS,
    table: dataTable(['Relevé', 'Places', 'Sessions ouvertes', 'Sessions'], () => values.toReversed().map((v) => [formatDate(dateOf(v.day)), v.places, v.open, v.total])),
  }, (box) => draw(box, {
    type: 'line',
    count: values.length,
    labels: values.map((v) => shortDay(v.day)),
    max: Math.max(...values.map((v) => v.places)),
    series: [{ values: values.map((v) => v.places), className: 's1', area: true }],
    summary: 'Places restantes au fil des relevés',
    describe: (i) => ({
      title: formatDate(dateOf(values[i].day)),
      rows: [{ className: 's1', value: values[i].places, label: `places, ${values[i].open} sessions ouvertes sur ${values[i].total}` }],
    }),
  }));
}

function renderFlows(view, list) {
  const { step, bins } = flows(view, list);
  const unit = { 1: 'jour', 7: 'semaine' }[step] ?? '30 jours';
  const title = (b) => (b.start === b.end ? formatDate(dateOf(b.start)) : `Du ${shortDay(b.start)} au ${shortDay(b.end)}`);
  const quiet = list.every(({ from }) => from === null);
  fill('flows', {
    note: `Par ${unit}. Les places des nouvelles sessions sont dans le détail.`,
    legend: [['s1', 'Libérées'], ['s2', 'Prises']],
    empty: data.days.length < 2 ? NEED_TWO_DAYS : quiet && 'Aucun mouvement sur cette période.',
    table: dataTable(['Période', 'Libérées', 'Prises', 'Nouvelles sessions'], () => bins.toReversed().map((b) => [title(b), b.freed, b.taken, b.added])),
  }, (box) => draw(box, {
    type: 'columns',
    stacked: true,
    count: bins.length,
    labels: bins.map((b) => shortDay(b.end)),
    max: Math.max(...bins.map((b) => b.freed)),
    min: -Math.max(...bins.map((b) => b.taken)),
    series: [
      { values: bins.map((b) => b.freed), className: 's1' },
      { values: bins.map((b) => -b.taken), className: 's2' },
    ],
    summary: `Places libérées et prises par ${unit}`,
    describe: (i) => ({
      title: title(bins[i]),
      rows: [
        { className: 's1', value: bins[i].freed, label: 'libérées' },
        { className: 's2', value: bins[i].taken, label: 'prises' },
        { value: bins[i].added, label: 'sur de nouvelles sessions' },
      ],
    }),
  }));
}

function renderReopenings(open) {
  fill('reopen', {
    note: open.median === null
      ? 'Sessions complètes qui ont retrouvé des places.'
      : `Une fois rouverte, une session se remplit à nouveau en ${decimal(open.median)} j (médiane sur ${open.lasted}).`,
    empty: open.count === 0 && 'Aucune réouverture observée sur cette période.',
    table: dataTable(['Délai', 'Réouvertures'], () => LEADS.map((l, i) => [l.text, open.byLead[i]])),
  }, (box) => draw(box, {
    type: 'columns',
    count: LEADS.length,
    labels: LEADS.map((l) => l.label),
    labelWidth: 36,
    max: Math.max(...open.byLead),
    series: [{ values: open.byLead, className: 's1', labelled: true }],
    summary: 'Réouvertures selon le nombre de semaines avant l\'examen',
    describe: (i) => ({ title: LEADS[i].text, rows: [{ className: 's1', value: open.byLead[i], label: open.byLead[i] > 1 ? 'réouvertures' : 'réouverture' }] }),
  }));
}

function renderSessions(view, kept) {
  const byId = new Map(kept.map((c) => [c.id, c]));
  const changedAt = (s) => (s.changes.length > 1 ? s.changes.at(-1)[0] : -1);
  const upcoming = view.sessions
    .filter((s) => s.exam >= data.last && byId.has(s.centre) && s.changes.at(-1)[1] >= 0)
    .sort((a, b) => changedAt(b) - changedAt(a) || a.exam - b.exam || a.time.localeCompare(b.time));
  const visible = showAll.sessions ? upcoming : upcoming.slice(0, PANELS);
  const curves = visible.map((s) => daily(view, s));
  const max = Math.max(1, ...curves.flat().map((v) => v.places ?? 0));
  fill('sessions', {
    note: 'Les sessions qui ont bougé le plus récemment d\'abord, même échelle partout.',
    empty: view.days.length < 2 ? NEED_TWO_DAYS : upcoming.length === 0 && 'Aucune session à venir pour cette sélection.',
  }, (box) => {
    box.className = 'panels';
    visible.forEach((s, n) => {
      const values = curves[n];
      const places = s.changes.at(-1)[1];
      const plot = element('div', { className: 'plot' });
      box.append(element('div', { className: 'panel' },
        element('h3', {}, placeName(byId.get(s.centre))),
        element('p', {}, `${formatDate(s.date)} ${s.time} · `, element('b', { textContent: places ? plural(places, 'place') : 'complet' })),
        plot));
      draw(plot, {
        type: 'line',
        count: values.length,
        labels: values.map((v, i) => (i === 0 || i === values.length - 1 ? shortDay(v.day) : '')),
        labelWidth: 0,
        height: 96,
        margin: { top: 8, right: 8, bottom: 22, left: 24 },
        max,
        ticks: 2,
        series: [{ values: values.map((v) => v.places), className: 's1', step: true }],
        summary: `Places restantes, ${placeName(byId.get(s.centre))}, ${formatDate(s.date)}`,
        describe: (i) => ({ title: formatDate(dateOf(values[i].day)), rows: [{ className: 's1', value: values[i].places ?? '–', label: values[i].places === null ? 'absente de la page' : 'places' }] }),
      });
    });
    if (visible.length < upcoming.length) box.after(moreButton(`Afficher les ${upcoming.length} sessions`, 'sessions', () => renderSessions(view, kept)));
  });
}
