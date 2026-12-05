import { nextOccurrence, Repeat, repeatLine, repeatProblems, repeatText } from './repeat';

const utc = (y: number, m: number, d: number, h = 0, min = 0) => Date.UTC(y, m - 1, d, h, min);
const THU = utc(2026, 11, 19, 21, 0); // Thursday evening, 22:00 in Madrid

const rule = (r: Partial<Repeat>): Repeat => ({
  interval: 1,
  unit: 'week',
  weekdays: [],
  at: '02:00',
  minutes: 120,
  location: 'Europe/Madrid',
  startsOn: '2026-11-19',
  ...r,
});

/** The first n starts at now. */
function starts(r: Repeat, now: number, n: number): number[] {
  const out: number[] = [];
  let prev = -Infinity;
  for (let i = 0; i < n; i++) {
    const o = nextOccurrence(r, now, prev);
    if (!o) {
      break;
    }
    out.push(o.start);
    prev = o.start;
  }
  return out;
}

describe('nextOccurrence', () => {
  it('counts every N days from the start date', () => {
    expect(starts(rule({ unit: 'day', interval: 3 }), THU, 3)).toEqual([
      utc(2026, 11, 22, 1),
      utc(2026, 11, 25, 1),
      utc(2026, 11, 28, 1),
    ]);
  });

  it('counts every N weeks from the week of the start date, on the chosen weekdays', () => {
    expect(starts(rule({ interval: 2, weekdays: [0] }), THU, 3)).toEqual([
      utc(2026, 11, 22, 1),
      utc(2026, 12, 6, 1),
      utc(2026, 12, 20, 1),
    ]);
    expect(starts(rule({ interval: 2, weekdays: [0], startsOn: '2026-11-23' }), THU, 2)).toEqual([
      utc(2026, 11, 29, 1),
      utc(2026, 12, 13, 1),
    ]);
    expect(starts(rule({ weekdays: [1, 4], startsOn: '2026-11-01' }), THU, 3)).toEqual([
      utc(2026, 11, 23, 1),
      utc(2026, 11, 26, 1),
      utc(2026, 11, 30, 1),
    ]);
  });

  it('counts the running occurrence', () => {
    expect(starts(rule({ weekdays: [4], startsOn: '2026-11-01' }), utc(2026, 11, 19, 1, 30), 1)).toEqual([
      utc(2026, 11, 19, 1),
    ]);
  });

  it('takes the days of the month, skips a month without the day, and keeps the wall clock across summer time', () => {
    const r = rule({ unit: 'month', daysOfMonth: [1, 15, 31], at: '23:00', minutes: 60 });
    expect(starts(r, THU, 3)).toEqual([utc(2026, 12, 1, 22), utc(2026, 12, 15, 22), utc(2026, 12, 31, 22)]);
    expect(starts(r, utc(2027, 1, 31, 21, 30), 6)).toEqual([
      utc(2027, 1, 31, 22),
      utc(2027, 2, 1, 22),
      utc(2027, 2, 15, 22),
      utc(2027, 3, 1, 22),
      utc(2027, 3, 15, 22),
      utc(2027, 3, 31, 21),
    ]);
  });

  it('takes ordinal weekdays, the last one too, and an offset that may leave the month', () => {
    expect(starts(rule({ unit: 'month', ordinals: [-1], weekdays: [5] }), THU, 3)).toEqual([
      utc(2026, 11, 27, 1),
      utc(2026, 12, 25, 1),
      utc(2027, 1, 29, 1),
    ]);
    expect(starts(rule({ unit: 'month', ordinals: [1, 3], weekdays: [0] }), THU, 3)).toEqual([
      utc(2026, 12, 6, 1),
      utc(2026, 12, 20, 1),
      utc(2027, 1, 3, 1),
    ]);
    expect(starts(rule({ unit: 'month', ordinals: [2], weekdays: [2], offsetDays: 4 }), THU, 2)).toEqual([
      utc(2026, 12, 12, 1),
      utc(2027, 1, 16, 1),
    ]);
    expect(starts(rule({ unit: 'month', ordinals: [-1], weekdays: [5], offsetDays: 4 }), THU, 2)).toEqual([
      utc(2026, 12, 1, 1),
      utc(2026, 12, 29, 1),
    ]);
  });

  it('counts every N months from the start date, and not before it', () => {
    expect(starts(rule({ unit: 'month', interval: 2, daysOfMonth: [15] }), THU, 2)).toEqual([
      utc(2027, 1, 15, 1),
      utc(2027, 3, 15, 1),
    ]);
    expect(starts(rule({ weekdays: [0], startsOn: '2026-12-06' }), THU, 2)).toEqual([
      utc(2026, 12, 6, 1),
      utc(2026, 12, 13, 1),
    ]);
  });

  it('stops after Until', () => {
    const r = rule({ weekdays: [0], startsOn: '2026-12-06', until: '2026-12-13' });
    expect(starts(r, THU, 5)).toEqual([utc(2026, 12, 6, 1), utc(2026, 12, 13, 1)]);
  });

  it('keeps the wall clock in a northern and a southern zone', () => {
    const madrid = rule({ weekdays: [0], at: '03:30', minutes: 60, startsOn: '2027-03-01' });
    expect(starts(madrid, utc(2027, 3, 20), 3)).toEqual([
      utc(2027, 3, 21, 2, 30),
      utc(2027, 3, 28, 1, 30),
      utc(2027, 4, 4, 1, 30),
    ]);
    const sydney = rule({
      unit: 'day',
      at: '04:00',
      minutes: 60,
      location: 'Australia/Sydney',
      startsOn: '2026-10-01',
    });
    expect(starts(sydney, utc(2026, 10, 1, 12), 3)).toEqual([
      utc(2026, 10, 1, 18),
      utc(2026, 10, 2, 18),
      utc(2026, 10, 3, 17),
    ]);
  });

  it('has none for an unknown zone or a rule that is not complete', () => {
    expect(nextOccurrence(rule({ weekdays: [0], location: 'Mars/Olympus' }), THU)).toBeUndefined();
    expect(nextOccurrence(rule({ weekdays: [0], startsOn: '' }), THU)).toBeUndefined();
  });
});

const text = (r: Repeat) => repeatText(r, 'Europe/Madrid');
const line = (r: Repeat, now: number) => repeatLine(r, now, 'Europe/Madrid');

describe('the rule in words', () => {
  it("names the window's zone when it is not the viewer's", () => {
    expect(repeatText(rule({ weekdays: [0], location: 'UTC', at: '03:00' }), 'Europe/Prague')).toBe(
      'Every Sun 03:00 – 05:00 (UTC)'
    );
    expect(repeatText(rule({ weekdays: [0], location: 'UTC', at: '03:00' }), 'utc')).toBe('Every Sun 03:00 – 05:00');
  });

  it('says weekly, every N weeks, every N days and monthly rules', () => {
    expect(text(rule({ weekdays: [0] }))).toBe('Every Sun 02:00 – 04:00');
    expect(text(rule({ weekdays: [1, 2, 3, 4, 5] }))).toBe('Every Mon–Fri 02:00 – 04:00');
    expect(text(rule({ interval: 2, weekdays: [0] }))).toBe('Every 2 weeks on Sun 02:00 – 04:00');
    expect(text(rule({ unit: 'day', interval: 3 }))).toBe('Every 3 days 02:00 – 04:00');
    expect(text(rule({ unit: 'month', daysOfMonth: [1, 15] }))).toBe('Every month, days 1 and 15 02:00 – 04:00');
    expect(text(rule({ unit: 'month', daysOfMonth: [31] }))).toBe(
      'Every month, day 31 (skips shorter months) 02:00 – 04:00'
    );
    expect(text(rule({ unit: 'month', ordinals: [1, 3], weekdays: [0] }))).toBe(
      'Every month, first and third Sun 02:00 – 04:00'
    );
    expect(text(rule({ unit: 'month', ordinals: [2], weekdays: [2], offsetDays: 4 }))).toBe(
      'Every month, second Tue +4 days 02:00 – 04:00'
    );
  });

  it('adds the next occurrence, or says it is running', () => {
    expect(line(rule({ weekdays: [0] }), THU)).toBe('Every Sun 02:00 – 04:00, next: 22 Nov');
    expect(line(rule({ weekdays: [4], startsOn: '2026-11-01' }), utc(2026, 11, 19, 1, 30))).toBe(
      'Every Thu 02:00 – 04:00, running now, ends 04:00'
    );
    expect(line(rule({ weekdays: [0], until: '2026-11-01' }), THU)).toContain('no more occurrences');
  });
});

describe('repeatProblems', () => {
  it('accepts a good rule', () => {
    expect(repeatProblems(rule({ weekdays: [0] }), THU)).toEqual([]);
  });

  it('wants weekdays, the day or the ordinal, a time of day and an interval', () => {
    expect(repeatProblems(rule({ weekdays: [] }), THU)).toEqual(['Choose at least one weekday.']);
    expect(repeatProblems(rule({ unit: 'month' }), THU)).toEqual(['Choose the days of the month, or the weekday.']);
    expect(repeatProblems(rule({ weekdays: [0], at: '' }), THU)).toEqual(['Set the start time.']);
    expect(repeatProblems(rule({ weekdays: [0], interval: 0 }), THU)).toEqual(['Every how many weeks: from 1 to 99.']);
  });

  it('refuses a window that lasts longer than the gap before the next', () => {
    expect(repeatProblems(rule({ unit: 'day', minutes: 25 * 60 }), THU)).toEqual([
      'The window lasts longer than the gap between occurrences: shorten it or repeat less often.',
    ]);
    expect(repeatProblems(rule({ unit: 'day', minutes: 22 * 60 }), THU)).toEqual([]);
    // 23 h 30 fits a 24 h day, not the 23 h day summer time makes (28 March 2027 in Madrid)
    expect(repeatProblems(rule({ unit: 'day', minutes: 23 * 60 + 30 }), THU)).toHaveLength(1);
    expect(repeatProblems(rule({ weekdays: [1, 2], minutes: 30 * 60 }), THU)).toHaveLength(1);
  });

  it('refuses a rule that has run out', () => {
    expect(repeatProblems(rule({ weekdays: [0], until: '2026-11-01' }), THU)).toEqual([
      'The window repeats until a date that has passed, or has no occurrence.',
    ]);
  });
});
