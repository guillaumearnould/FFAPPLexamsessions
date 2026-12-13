// Trends computed from the history written by internal/history. Days are whole
// numbers counted from 1970-01-01, in Paris time.

const DAY_MS = 86_400_000;
const GONE = -1;

/** Time left before the exam, in days, from the farthest to the closest. */
export const LEADS = [
  { min: 84, label: '12+', text: 'plus de 12 semaines avant' },
  { min: 56, label: '8–12', text: '8 à 12 semaines avant' },
  { min: 28, label: '4–8', text: '4 à 8 semaines avant' },
  { min: 14, label: '2–4', text: '2 à 4 semaines avant' },
  { min: 7, label: '1–2', text: '1 à 2 semaines avant' },
  { min: 0, label: '< 1', text: 'moins d\'une semaine avant' },
];

const parisDate = new Intl.DateTimeFormat('en-CA', { timeZone: 'Europe/Paris' });

export const dayOf = (iso) => Date.parse(`${iso}T00:00:00Z`) / DAY_MS;
export const dateOf = (day) => new Date(day * DAY_MS).toISOString().slice(0, 10);
const leadIndex = (days) => LEADS.findIndex((l) => days >= l.min);

/** Indexes the raw history. days lists the last check of each day. */
export function prepare(history) {
  const checkDays = history.checks.map((seconds) => dayOf(parisDate.format(new Date(seconds * 1000))));
  const days = checkDays.map((day, index) => ({ day, index })).filter(({ day }, i) => day !== checkDays[i + 1]);
  const sessions = Object.entries(history.sessions).map(([key, changes]) => {
    const [centre, date, time] = key.split('|');
    return { centre, date, time, exam: dayOf(date), changes };
  });
  return { checkDays, days, sessions, first: checkDays[0], last: checkDays.at(-1) };
}

/** Restricts to some centres and to the checks made from a given day. */
export function select(data, keep, since = -Infinity) {
  return {
    ...data,
    since: Math.max(since, data.first),
    days: data.days.filter(({ day }) => day >= since),
    sessions: data.sessions.filter((s) => keep(s.centre)),
  };
}

/** Seats of a session on each day until the exam, null when unknown. */
export function daily(data, session) {
  const result = [];
  let next = 0;
  let places = null;
  for (const { day, index } of data.days) {
    if (day > session.exam) break;
    while (next < session.changes.length && session.changes[next][0] <= index) places = session.changes[next++][1];
    result.push({ day, places: places === GONE ? null : places });
  }
  return result;
}

/** Full sessions by time left. Each session counts once per period, with its last known state. */
export function fullByLead(data) {
  const result = LEADS.map(() => ({ full: 0, total: 0 }));
  for (const session of data.sessions) {
    const states = new Map();
    for (const { day, places } of daily(data, session)) {
      if (places !== null) states.set(leadIndex(session.exam - day), places);
    }
    for (const [lead, places] of states) {
      result[lead].total++;
      if (places === 0) result[lead].full++;
    }
  }
  return result;
}

/** Seats left each day for the exams of the following days. */
export function openSeats(data, horizon) {
  const byDay = new Map(data.days.map(({ day }) => [day, { day, places: 0, open: 0, total: 0 }]));
  for (const session of data.sessions) {
    for (const { day, places } of daily(data, session)) {
      if (places === null || session.exam - day >= horizon) continue;
      const entry = byDay.get(day);
      entry.places += places;
      entry.total++;
      if (places > 0) entry.open++;
    }
  }
  return [...byDay.values()];
}

/** Seat changes between two checks. from is null for a session that just appeared. */
export function moves(data) {
  const result = [];
  for (const session of data.sessions) {
    let from = null;
    for (const [i, [index, to]] of session.changes.entries()) {
      if (to === GONE) continue;
      const day = data.checkDays[index];
      if (index > 0 && day >= data.since && from !== to) result.push({ session, day, from, to, position: i });
      from = to;
    }
  }
  return result;
}

/** Seats taken, freed and added, by day, week or month depending on the span. */
export function flows(data, list) {
  const span = data.last - data.since;
  const step = [1, 7].find((s) => span / s <= 60) ?? 30;
  const length = Math.floor(span / step) + 1;
  const bins = Array.from({ length }, (_, i) => {
    const end = data.last - (length - 1 - i) * step;
    return { start: Math.max(end - step + 1, data.since), end, taken: 0, freed: 0, added: 0 };
  });
  for (const { day, from, to } of list) {
    const bin = bins[bins.length - 1 - Math.floor((data.last - day) / step)];
    if (from === null) bin.added += to;
    else if (to > from) bin.freed += to - from;
    else bin.taken += from - to;
  }
  return { step, bins };
}

/** Full sessions that got seats back, and how long those seats lasted. */
export function reopenings(data, list) {
  const byLead = LEADS.map(() => 0);
  const lasted = [];
  let count = 0;
  for (const { session, day, from, position } of list) {
    if (from !== 0) continue;
    count++;
    byLead[leadIndex(Math.max(session.exam - day, 0))]++;
    const end = session.changes.slice(position + 1).find(([, places]) => places === 0);
    if (end) lasted.push(data.checkDays[end[0]] - day);
  }
  return { count, byLead, lasted: lasted.length, median: median(lasted) };
}

export function median(values) {
  if (values.length === 0) return null;
  const sorted = values.toSorted((a, b) => a - b);
  const middle = sorted.length >> 1;
  return sorted.length % 2 ? sorted[middle] : (sorted[middle - 1] + sorted[middle]) / 2;
}

/** Seats by centre and month for the sessions to come. */
export function byMonth(sessions) {
  const centres = new Map();
  const months = new Set();
  for (const s of sessions) {
    const month = s.date.slice(0, 7);
    months.add(month);
    if (!centres.has(s.centre)) centres.set(s.centre, new Map());
    const row = centres.get(s.centre);
    if (!row.has(month)) row.set(month, []);
    row.get(month).push(s);
  }
  return { centres, months: [...months].sort() };
}
