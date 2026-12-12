// Pure functions shared by the page and the tests. Distance, name matching and
// centre selection mirror the Go code (internal/geo, internal/ffa, internal/watch).

const EARTH_RADIUS_KM = 6371;

export const MIN_RADIUS_KM = 25;
export const MAX_RADIUS_KM = 600;

export function haversineKm(lat1, lon1, lat2, lon2) {
  const rad = Math.PI / 180;
  const sinLat = Math.sin(((lat2 - lat1) * rad) / 2);
  const sinLon = Math.sin(((lon2 - lon1) * rad) / 2);
  const h = sinLat ** 2 + Math.cos(lat1 * rad) * Math.cos(lat2 * rad) * sinLon ** 2;
  return 2 * EARTH_RADIUS_KM * Math.asin(Math.min(1, Math.sqrt(h)));
}

export function normalizeName(name) {
  return name.normalize('NFC').replaceAll('’', "'").trim().replace(/\s+/g, ' ').toLowerCase();
}

/** Manual setting of a centre: 'auto', 'include' or 'exclude'. */
export function modeOf(config, name) {
  const key = normalizeName(name);
  const listed = (names) => names.some((n) => normalizeName(n) === key);
  if (listed(config.exclude)) return 'exclude';
  return listed(config.include) ? 'include' : 'auto';
}

export function withMode(config, name, mode) {
  const key = normalizeName(name);
  const without = (names) => names.filter((n) => normalizeName(n) !== key);
  const next = { ...config, include: without(config.include), exclude: without(config.exclude) };
  if (mode !== 'auto') next[mode] = [...next[mode], name];
  return next;
}

export function distanceFrom(origin, centre) {
  return centre.lat === null ? null : haversineKm(origin.lat, origin.lon, centre.lat, centre.lon);
}

export function isWatched(config, centre) {
  const mode = modeOf(config, centre.name);
  if (mode !== 'auto') return mode === 'include';
  const km = distanceFrom(config.origin, centre);
  return km !== null && km <= config.radius_km;
}

export function inRange(config, date) {
  return (!config.date_min || date >= config.date_min) && (!config.date_max || date <= config.date_max);
}

/** Readable differences between two configurations. */
export function diffConfig(base, draft) {
  const changes = [];
  if (base.radius_km !== draft.radius_km) {
    changes.push(`Rayon : ${base.radius_km} → ${draft.radius_km} km`);
  }
  const names = new Map();
  for (const name of [...base.include, ...base.exclude, ...draft.include, ...draft.exclude]) {
    names.set(normalizeName(name), name);
  }
  const labels = { auto: 'auto', include: 'toujours', exclude: 'jamais' };
  for (const name of names.values()) {
    const [before, after] = [modeOf(base, name), modeOf(draft, name)];
    if (before !== after) changes.push(`${name} : ${labels[before]} → ${labels[after]}`);
  }
  for (const key of ['date_min', 'date_max']) {
    if (base[key] !== draft[key]) changes.push(`${key} : ${base[key] ?? 'aucune'} → ${draft[key] ?? 'aucune'}`);
  }
  if (JSON.stringify(base.origin) !== JSON.stringify(draft.origin)) {
    changes.push(`Origine : ${base.origin.name} → ${draft.origin.name}`);
  }
  return changes;
}

export function formatConfig(config) {
  return `${JSON.stringify(config, null, 2)}\n`;
}

export function isConfig(value) {
  const names = (list) => Array.isArray(list) && list.every((n) => typeof n === 'string');
  return (
    typeof value?.origin?.name === 'string' &&
    Number.isFinite(value.origin.lat) &&
    Number.isFinite(value.origin.lon) &&
    Number.isFinite(value.radius_km) &&
    names(value.include) &&
    names(value.exclude)
  );
}
