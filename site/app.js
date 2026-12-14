import { $, element, formatDate, plural } from './dom.js';
import { ConflictError, isRepository, readConfig, startWatch, writeConfig } from './github.js';
import { diffConfig, distanceFrom, formatConfig, inRange, isWatched, modeOf, withMode } from './lib.js';
import { initTrends, renderTrends } from './trends.js';
import { open, PasswordError } from './vault.js';

const TOKEN_KEY = 'ffasessions.token';
const PASSWORD_KEY = 'ffasessions.password';
const POPUP_SESSIONS = 5;
const MODES = [['auto', 'Auto'], ['include', 'Toujours'], ['exclude', 'Jamais']];
const MARKERS = {
  open: { radius: 9, weight: 2, color: '#fff', fillColor: '#14804a', fillOpacity: 1 },
  full: { radius: 8, weight: 4, color: '#c9530c', fillColor: '#fff', fillOpacity: 1 },
  off: { radius: 5, weight: 2, color: '#596876', fillColor: '#fff', fillOpacity: 0.8 },
};

// base is the saved configuration, draft the one being edited. sha is only
// known when the configuration was read through the API.
let base;
let draft;
let sha = null;
let meta;
let centres = [];
let map;
let circle;

const token = () => localStorage.getItem(TOKEN_KEY);

function setStatus(text, link) {
  $('status').replaceChildren(text);
  if (link) $('status').append(' ', element('a', { href: link, target: '_blank', rel: 'noopener', textContent: 'Voir le commit' }));
  renderBar();
}

// Shown under the header button, so that it is visible from both tabs.
function setSyncStatus(text, link) {
  $('sync-status').replaceChildren(text);
  if (link) $('sync-status').append(' ', element('a', { href: link, target: '_blank', rel: 'noopener', textContent: 'Suivre le passage' }));
}

function nextSessions(centre) {
  return centre.sessions.filter((s) => inRange(draft, s.date));
}

function statusOf(centre) {
  if (!isWatched(draft, centre)) return 'off';
  return nextSessions(centre).some((s) => s.places > 0) ? 'open' : 'full';
}

function describe(centre) {
  const parts = [centre.city || `Département ${centre.dept}`];
  parts.push(centre.km === null ? 'position inconnue' : `${Math.round(centre.km)} km`);
  const sessions = nextSessions(centre);
  const open = sessions.filter((s) => s.places > 0);
  if (open.length > 0) parts.push(`${plural(open.length, 'session')} avec places, dès ${formatDate(open[0].date)}`);
  else parts.push(sessions.length > 0 ? 'complet' : 'aucune session');
  return parts.join(' · ');
}

function popup(centre) {
  const list = element('ul');
  for (const s of nextSessions(centre).slice(0, POPUP_SESSIONS)) {
    const item = element('li', {}, `${formatDate(s.date)} ${s.time} : `);
    if (s.places > 0) item.append(element('a', { href: s.url, target: '_blank', rel: 'noopener', textContent: plural(s.places, 'place') }));
    else item.append('complet');
    list.append(item);
  }
  if (!list.hasChildNodes()) list.append(element('li', { textContent: 'Aucune session à venir' }));
  const settings = element('a', { href: `#${centre.row.id}`, textContent: 'Régler la surveillance' });
  return element('div', { className: 'popup' },
    element('strong', { textContent: centre.name }),
    `${centre.city || centre.dept}, ${Math.round(centre.km)} km`,
    list,
    settings);
}

function createMap() {
  const { lat, lon, name } = draft.origin;
  map = L.map('map');
  L.tileLayer('https://tile.openstreetmap.org/{z}/{x}/{y}.png', {
    maxZoom: 19,
    attribution: '&copy; <a href="https://www.openstreetmap.org/copyright">OpenStreetMap</a>',
  }).addTo(map);
  circle = L.circle([lat, lon], { radius: draft.radius_km * 1000, color: '#0a5a9c', weight: 2, fillOpacity: 0.06, interactive: false });
  fitCircle();
  circle.addTo(map);
  L.circleMarker([lat, lon], { radius: 4, weight: 0, fillColor: '#0a5a9c', fillOpacity: 1 })
    .bindTooltip(element('span', { textContent: name }))
    .addTo(map);
  for (const centre of centres) {
    if (centre.km === null) continue;
    centre.marker = L.circleMarker([centre.lat, centre.lon]).bindPopup(() => popup(centre)).addTo(map);
  }
}

function fitCircle() {
  const { lat, lon } = draft.origin;
  map.fitBounds(L.latLng(lat, lon).toBounds(draft.radius_km * 2000));
}

function createRow(centre, index) {
  const name = element('button', { type: 'button', className: 'centre-name', disabled: centre.km === null });
  centre.dot = element('i');
  name.append(centre.dot, centre.name);
  name.addEventListener('click', () => {
    $('map').scrollIntoView({ block: 'nearest' });
    map.setView([centre.lat, centre.lon], Math.max(map.getZoom(), 9), { animate: false });
    centre.marker.openPopup();
  });
  centre.info = element('p', { className: 'centre-info' });
  centre.inputs = MODES.map(([value]) => {
    const input = element('input', { type: 'radio', name: `mode-${index}`, value });
    input.addEventListener('change', () => edit(withMode(draft, centre.name, value)));
    return input;
  });
  const modes = element('fieldset', { className: 'modes' });
  modes.setAttribute('aria-label', `Surveillance de ${centre.name}`);
  modes.append(...MODES.map(([, label], i) => element('label', {}, centre.inputs[i], element('span', { textContent: label }))));
  centre.row = element('li', { id: `centre-${index}` }, name, centre.info, modes);
  return centre.row;
}

function edit(next) {
  draft = next;
  $('status').replaceChildren();
  $('config-text').hidden = true;
  render();
}

function render() {
  let watched = 0;
  let open = 0;
  for (const centre of centres) {
    const status = statusOf(centre);
    if (status !== 'off') watched++;
    if (status === 'open') open++;
    centre.dot.className = `dot ${status}`;
    centre.info.textContent = describe(centre);
    const mode = modeOf(draft, centre.name);
    for (const input of centre.inputs) input.checked = input.value === mode;
    if (centre.marker) {
      centre.marker.setStyle(MARKERS[status]).setRadius(MARKERS[status].radius);
      if (status !== 'off') centre.marker.bringToFront();
    }
  }
  circle.setRadius(draft.radius_km * 1000);
  $('radius').value = draft.radius_km;
  $('radius-value').textContent = `${draft.radius_km} km`;
  const period = [draft.date_min && `à partir du ${formatDate(draft.date_min)}`, draft.date_max && `jusqu'au ${formatDate(draft.date_max)}`];
  $('summary').textContent = [`${plural(watched, 'centre')} surveillé${watched > 1 ? 's' : ''}, ${open} avec des places`, ...period.filter(Boolean)].join(', ');
  renderBar();
}

function renderBar() {
  const changes = diffConfig(base, draft);
  $('diff').replaceChildren(...changes.map((text) => element('li', { textContent: text })));
  $('changes').hidden = changes.length === 0;
  $('save').hidden = !token() || !isRepository(meta.repository);
  $('bar').hidden = changes.length === 0 && !$('status').textContent;
}

function renderToken() {
  const stored = Boolean(token());
  $('token-state').textContent = stored ? '(mémorisé)' : '';
  $('forget').hidden = !stored;
  $('sync').hidden = !stored || !isRepository(meta.repository);
  setSyncStatus('');
  $('token').value = '';
}

function renderMeta() {
  const checked = new Date(meta.checked_at);
  $('checked').textContent = `Données du ${checked.toLocaleString('fr-FR', { dateStyle: 'medium', timeStyle: 'short' })}`;
  $('origin').textContent = draft.origin.name;
  const warn = (label, names) => {
    if (names.length > 0) $('warnings').append(element('p', { textContent: `${label} : ${names.join(', ')}` }));
  };
  warn('Centres sans coordonnées, absents de la carte', meta.without_coordinates);
  warn('Noms de la configuration sans centre correspondant', meta.unknown_names);
  if (isRepository(meta.repository)) {
    $('edit').href = `https://github.com/${meta.repository}/edit/main/config.json`;
    $('edit').hidden = false;
  } else {
    $('token-panel').hidden = true;
  }
}

async function copyConfig() {
  const text = formatConfig(draft);
  try {
    await navigator.clipboard.writeText(text);
    setStatus('Configuration copiée.');
  } catch {
    $('config-text').textContent = text;
    $('config-text').hidden = false;
    $('config-text').scrollIntoView({ block: 'center' });
    setStatus('Copie impossible : sélectionner le texte affiché.');
  }
}

/** Rebases on the configuration in the repository, keeping unsaved edits. */
async function pull() {
  const remote = await readConfig(meta.repository, token());
  const dirty = diffConfig(base, draft).length > 0;
  base = remote.config;
  sha = remote.sha;
  if (!dirty) draft = base;
  render();
}

async function save() {
  $('save').disabled = true;
  try {
    if (!sha) {
      const known = base;
      await pull();
      if (diffConfig(known, base).length > 0) throw new ConflictError();
    }
    const saved = draft;
    const result = await writeConfig(meta.repository, token(), saved, sha);
    sha = result.sha;
    base = saved;
    setStatus('Configuration enregistrée, la page sera à jour dans quelques minutes.', result.commitURL);
  } catch (error) {
    if (!(error instanceof ConflictError)) setStatus(error.message);
    else if (await tryPull()) {
      setStatus('La configuration a été modifiée ailleurs et vient d\'être rechargée. Vérifier les différences avant d\'enregistrer à nouveau.');
    }
  } finally {
    $('save').disabled = false;
  }
}

async function sync() {
  $('sync').disabled = true;
  setSyncStatus('');
  try {
    const runURL = await startWatch(meta.repository, token());
    setSyncStatus('Synchronisation lancée, recharger la page dans quelques minutes.', runURL);
  } catch (error) {
    setSyncStatus(error.message);
  } finally {
    $('sync').disabled = false;
  }
}

async function tryPull() {
  try {
    await pull();
    return true;
  } catch (error) {
    setStatus(error.message);
    return false;
  }
}

function bindEvents() {
  $('radius').addEventListener('input', (event) => edit({ ...draft, radius_km: Number(event.target.value) }));
  $('radius').addEventListener('change', fitCircle);
  $('copy').addEventListener('click', copyConfig);
  $('copy-changes').addEventListener('click', copyConfig);
  $('reset').addEventListener('click', () => {
    edit(base);
    fitCircle();
  });
  $('save').addEventListener('click', save);
  $('sync').addEventListener('click', sync);
  $('token-form').addEventListener('submit', (event) => {
    event.preventDefault();
    localStorage.setItem(TOKEN_KEY, $('token').value.trim());
    sha = null;
    renderToken();
    setStatus('Token mémorisé.');
    tryPull();
  });
  $('forget').addEventListener('click', () => {
    localStorage.removeItem(TOKEN_KEY);
    sha = null;
    renderToken();
    setStatus('Token oublié.');
  });
}

const tabs = ['map', 'trends'];

function showTab(name) {
  for (const tab of tabs) {
    const selected = tab === name;
    $(`view-${tab}`).hidden = !selected;
    $(`tab-${tab}`).setAttribute('aria-selected', selected);
    $(`tab-${tab}`).tabIndex = selected ? 0 : -1;
  }
  // The selection can change on the map, and neither view can be measured
  // while hidden.
  if (name === 'trends') renderTrends();
  else map?.invalidateSize();
}

function bindTabs() {
  for (const [i, tab] of tabs.entries()) {
    $(`tab-${tab}`).addEventListener('click', () => showTab(tab));
    $(`tab-${tab}`).addEventListener('keydown', (event) => {
      if (event.key !== 'ArrowLeft' && event.key !== 'ArrowRight') return;
      const other = tabs[(i + 1) % tabs.length];
      showTab(other);
      $(`tab-${other}`).focus();
    });
  }
}

async function start(data) {
  ({ config: base, centres, meta } = data);
  draft = base;
  const byCentre = Map.groupBy(data.sessions, (s) => s.centre);
  for (const centre of centres) {
    centre.km = distanceFrom(draft.origin, centre);
    centre.sessions = byCentre.get(centre.id) ?? [];
  }
  $('unlock').hidden = true;
  $('tabs').hidden = false;
  $('lock').hidden = false;
  showTab('map');
  createMap();
  $('centres').append(...centres.map(createRow));
  $('radius').disabled = false;
  renderMeta();
  renderToken();
  bindEvents();
  bindTabs();
  render();
  initTrends(data.history, centres, (centre) => isWatched(draft, centre));
  if (token() && isRepository(meta.repository)) await tryPull();
}

async function download() {
  const response = await fetch('data/data.bin', { cache: 'no-cache' });
  if (!response.ok) throw new Error(`data.bin : HTTP ${response.status}`);
  return response.arrayBuffer();
}

async function unlock(password, remember) {
  const button = $('unlock').querySelector('button');
  button.disabled = true;
  $('unlock-status').textContent = 'Ouverture…';
  try {
    const data = await open(password, await sealed);
    if (remember) localStorage.setItem(PASSWORD_KEY, password);
    $('password').value = '';
    await start(data);
  } catch (error) {
    if (error instanceof PasswordError) {
      localStorage.removeItem(PASSWORD_KEY);
      $('unlock-status').textContent = error.message;
      $('password').select();
    } else {
      console.error(error);
      $('unlock-status').textContent = 'Données indisponibles, réessayer plus tard.';
    }
  } finally {
    button.disabled = false;
  }
}

const sealed = download();
sealed.catch(() => {}); // reported by unlock

$('unlock').addEventListener('submit', (event) => {
  event.preventDefault();
  unlock($('password').value, $('remember').checked);
});
$('lock').addEventListener('click', () => {
  localStorage.removeItem(PASSWORD_KEY);
  location.reload();
});
if (localStorage.getItem(PASSWORD_KEY)) unlock(localStorage.getItem(PASSWORD_KEY), true);
