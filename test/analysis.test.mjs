import assert from 'node:assert/strict';
import { test } from 'node:test';

import * as a from '../site/analysis.js';

const START = a.dayOf('2027-01-01');
const at = (day, hour = 6) => (START + day) * 86_400 + hour * 3600;
const key = (centre, day) => `${centre}|${a.dateOf(START + day)}|09:00`;

// One check a day for five days, and a second one on the last day.
const history = {
  checks: [at(0), at(1), at(2), at(3), at(4), at(4, 18)],
  sessions: {
    [key('1', 20)]: [[0, 2], [1, 0], [2, 1], [4, 0]],
    [key('1', 2)]: [[0, 0]],
    [key('2', 100)]: [[0, 5], [1, -1], [3, 5], [5, 3]],
    [key('2', 30)]: [[3, 8]],
  },
};
const data = a.prepare(history);
const all = a.select(data, () => true);

test('prepare keeps the last check of each day', () => {
  assert.deepEqual(data.days.map(({ index }) => index), [0, 1, 2, 3, 5]);
  assert.equal(data.last - data.first, 4);
});

test('days follow Paris time', () => {
  const { last } = a.prepare({ checks: [Date.parse('2027-01-01T23:30:00Z') / 1000], sessions: {} });
  assert.equal(a.dateOf(last), '2027-01-02');
});

test('daily', () => {
  const places = (k) => a.daily(all, data.sessions.find((s) => `${s.centre}|${s.date}|${s.time}` === k)).map((d) => d.places);
  assert.deepEqual(places(key('1', 20)), [2, 0, 1, 1, 0]);
  assert.deepEqual(places(key('1', 2)), [0, 0, 0]);
  assert.deepEqual(places(key('2', 100)), [5, null, null, 5, 3]);
  assert.deepEqual(places(key('2', 30)), [null, null, null, 8, 8]);
});

test('fullByLead counts a session once per period', () => {
  const result = Object.fromEntries(a.fullByLead(all).map((r, i) => [a.LEADS[i].label, `${r.full}/${r.total}`]));
  assert.deepEqual(result, { '12+': '0/1', '8–12': '0/0', '4–8': '0/0', '2–4': '1/2', '1–2': '0/0', '< 1': '1/1' });
});

test('openSeats ignores exams beyond the horizon', () => {
  assert.deepEqual(a.openSeats(all, 90).map((d) => d.places), [2, 0, 1, 9, 8]);
  assert.deepEqual(a.openSeats(all, 90).map((d) => d.total), [2, 2, 2, 2, 2]);
});

test('moves and flows', () => {
  const list = a.moves(all);
  const { step, bins } = a.flows(all, list);
  assert.equal(step, 1);
  assert.deepEqual(bins.map((b) => [b.taken, b.freed, b.added]), [[0, 0, 0], [2, 0, 0], [0, 1, 0], [0, 0, 8], [3, 0, 0]]);
});

test('flows groups long spans', () => {
  const long = a.select(a.prepare({ checks: [at(0), at(100)], sessions: { [key('1', 200)]: [[0, 5], [1, 2]] } }), () => true);
  const { step, bins } = a.flows(long, a.moves(long));
  assert.deepEqual([step, bins.length, bins.at(-1).taken], [7, 15, 3]);
  assert.equal(bins[0].start, long.first);
});

test('reopenings', () => {
  const result = a.reopenings(all, a.moves(all));
  assert.deepEqual([result.count, result.lasted, result.median], [1, 1, 2]);
  assert.equal(result.byLead[3], 1);
});

test('select by centre and period', () => {
  const recent = a.select(data, (centre) => centre === '2', START + 3);
  assert.deepEqual(a.daily(recent, recent.sessions[0]).map((d) => d.places), [5, 3]);
  assert.equal(a.moves(recent).length, 2);
});

test('median', () => {
  assert.deepEqual([a.median([]), a.median([3, 1, 2]), a.median([4, 1])], [null, 2, 2.5]);
});

test('byMonth', () => {
  const { centres, months } = a.byMonth([
    { centre: '1', date: '2027-02-01' },
    { centre: '1', date: '2027-01-05' },
    { centre: '1', date: '2027-01-09' },
  ]);
  assert.deepEqual(months, ['2027-01', '2027-02']);
  assert.equal(centres.get('1').get('2027-01').length, 2);
});
