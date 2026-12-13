import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { test } from 'node:test';

import * as lib from '../site/lib.js';

const read = (path) => readFileSync(new URL(path, import.meta.url), 'utf8');
const published = JSON.parse(read('../testdata/config.json'));
const centre = (name, lat, lon) => ({ name, lat, lon });

test('haversine shared cases', () => {
  for (const { name, from, to, km } of JSON.parse(read('../testdata/haversine.json'))) {
    const got = lib.haversineKm(...from, ...to);
    assert.ok(Math.abs(got - km) < 0.001, `${name}: ${got}`);
  }
});

test('normalizeName', () => {
  for (const name of ["Aéroclub d'Été", '  AÉROCLUB  d’Été ', "Aéroclub d'Été"]) {
    assert.equal(lib.normalizeName(name), "aéroclub d'été");
  }
});

test('isWatched', () => {
  const near = centre('Proche', 45.8, 4.9);
  const far = centre('Loin', 48.8, 2.3);
  const nowhere = centre('Sans position', null, null);
  assert.equal(lib.isWatched(published, near), true);
  assert.equal(lib.isWatched(published, far), false);
  assert.equal(lib.isWatched(published, nowhere), false);
  assert.equal(lib.isWatched(lib.withMode(published, 'LOIN', 'include'), far), true);
  assert.equal(lib.isWatched(lib.withMode(published, 'Sans position', 'include'), nowhere), true);
  assert.equal(lib.isWatched(lib.withMode(published, 'proche', 'exclude'), near), false);
});

test('withMode keeps a centre in a single list', () => {
  const included = lib.withMode(published, 'Centre A', 'include');
  const excluded = lib.withMode(included, 'centre a', 'exclude');
  assert.deepEqual([excluded.include, excluded.exclude], [[], ['centre a']]);
  assert.deepEqual(lib.withMode(excluded, 'Centre A', 'auto'), published);
  assert.deepEqual(published.include, []);
});

test('diffConfig', () => {
  assert.deepEqual(lib.diffConfig(published, structuredClone(published)), []);
  const draft = lib.withMode({ ...published, radius_km: 200 }, 'Centre A', 'exclude');
  assert.deepEqual(lib.diffConfig(published, draft), ['Rayon : 140 → 200 km', 'Centre A : auto → jamais']);
});

test('formatConfig keeps the layout of the file', () => {
  assert.equal(lib.formatConfig(published), read('../testdata/config.json'));
});

test('inRange', () => {
  const config = { ...published, date_min: '2027-01-01', date_max: '2027-01-31' };
  assert.deepEqual(
    ['2026-12-31', '2027-01-01', '2027-01-31', '2027-02-01'].map((d) => lib.inRange(config, d)),
    [false, true, true, false],
  );
});
