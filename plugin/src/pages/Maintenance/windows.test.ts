import type { MaintenanceWindow } from '../../components/maintenance/maintenanceResource';
import { endedEarly, filterWindows, leftText, lengthText, parseTab, tabWindows, whenText } from './windows';

const HOUR = 3_600_000;
const DAY = 24 * HOUR;
const NOW = Date.parse('2026-11-18T09:30:00Z');

const win = (
  id: string,
  status: MaintenanceWindow['status'],
  start: number,
  end: number,
  more: Partial<MaintenanceWindow> = {}
): MaintenanceWindow => ({
  id,
  name: id,
  targets: [{ modelId: 'm' }],
  status,
  start: new Date(start).toISOString(),
  end: new Date(end).toISOString(),
  ...more,
});

describe('whenText', () => {
  it('says Today, Tomorrow and Yesterday, else the date', () => {
    expect(whenText('2026-11-18T09:00:00Z', NOW, 'utc')).toBe('Today 09:00');
    expect(whenText('2026-11-19T11:00:00Z', NOW, 'utc')).toBe('Tomorrow 11:00');
    expect(whenText('2026-11-17T22:30:00Z', NOW, 'utc')).toBe('Yesterday 22:30');
    expect(whenText('2026-12-02T10:12:00Z', NOW, 'utc')).toBe('2 Dec 10:12');
    expect(whenText('2025-11-18T10:12:00Z', NOW, 'utc')).toBe('18 Nov 2025 10:12');
  });

  it('counts the days in the time zone shown', () => {
    // 23:30 UTC is already tomorrow in Prague
    expect(whenText('2026-11-18T23:30:00Z', NOW, 'Europe/Prague')).toBe('Tomorrow 00:30');
  });
});

describe('lengthText', () => {
  it('writes hours and minutes, days from 24 h', () => {
    expect(lengthText(45 * 60_000)).toBe('45 min');
    expect(lengthText(2 * HOUR)).toBe('2 h');
    expect(lengthText(2 * HOUR + 10 * 60_000)).toBe('2 h 10 min');
    expect(lengthText(DAY + 3 * HOUR)).toBe('1 d 3 h');
    expect(lengthText(3 * DAY)).toBe('3 d');
    expect(lengthText(10_000)).toBe('1 min');
    expect(lengthText(0)).toBe('< 1 min');
  });
});

describe('leftText', () => {
  it('gives the time left of a running window, "in 2 h" for an upcoming one, the time a past one ran', () => {
    expect(leftText(win('a', 'active', NOW - HOUR, NOW + 2 * HOUR + 10 * 60_000), NOW)).toBe('2 h 10 min');
    expect(leftText(win('b', 'upcoming', NOW + HOUR, NOW + 3 * HOUR), NOW)).toBe('in 1 h');
    expect(leftText(win('c', 'past', NOW - 3 * HOUR, NOW - HOUR), NOW)).toBe('2 h');
  });

  it('says a window ended early when a person ended it', () => {
    const w = win('d', 'past', NOW - 3 * HOUR, NOW - HOUR, { lastChange: { by: 'a', at: '', what: 'ended it' } });
    expect(endedEarly(w)).toBe(true);
    expect(leftText(w, NOW)).toBe('2 h, ended early');
  });
});

describe('tabWindows', () => {
  const list = [
    win('later', 'upcoming', NOW + 2 * DAY, NOW + 3 * DAY),
    win('soon', 'upcoming', NOW + DAY, NOW + 2 * DAY),
    win('now', 'active', NOW - 2 * HOUR, NOW + 2 * HOUR),
    win('endsFirst', 'active', NOW - HOUR, NOW + HOUR),
    win('old', 'past', NOW - 40 * DAY, NOW - 39 * DAY),
    win('yesterday', 'past', NOW - 2 * DAY, NOW - DAY),
    win('lastWeek', 'past', NOW - 8 * DAY, NOW - 7 * DAY),
  ];

  it('lists the running windows first, the one ending soonest first, then the upcoming ones, soonest first', () => {
    expect(tabWindows(list, 'scheduled', NOW, 30).map((w) => w.id)).toEqual(['endsFirst', 'now', 'soon', 'later']);
  });

  it('lists the past ones of the last 30 days, latest first', () => {
    expect(tabWindows(list, 'past', NOW, 30).map((w) => w.id)).toEqual(['yesterday', 'lastWeek']);
  });
});

describe('parseTab', () => {
  it('is Scheduled unless the URL says past', () => {
    expect(parseTab(null)).toBe('scheduled');
    expect(parseTab('past')).toBe('past');
    expect(parseTab('x')).toBe('scheduled');
  });
});

describe('filterWindows', () => {
  const rows = [
    { status: { id: 'A' }, owner: { id: '1', name: 'Application' }, teamIds: ['1', '2'] },
    { status: { id: 'b' }, owner: undefined, teamIds: [] },
  ] as unknown as Parameters<typeof filterWindows>[1];
  const at = (...models: string[]) =>
    win(`w${models.join('')}`, 'upcoming', NOW, NOW + HOUR, {
      targets: models.map((modelId) => ({ modelId })),
    });
  const list = [at('a'), at('b'), at('x'), at('x', 'a')];
  const ids = (team: string, mine: string[] = []) => filterWindows(list, rows, team, mine).map((w) => w.id);

  it('keeps the windows with a target in the tenant', () => {
    const tenantRows = [
      { status: { id: 'A' }, owner: undefined, teamIds: [], tenant: 'aws-prod' },
      { status: { id: 'b' }, owner: undefined, teamIds: [], tenant: 'default' },
    ] as unknown as Parameters<typeof filterWindows>[1];
    const tenantIds = (team: string, tenant?: string) =>
      filterWindows(list, tenantRows, team, [], tenant).map((w) => w.id);
    expect(tenantIds('all', 'aws-prod')).toEqual(['wa', 'wxa']);
    expect(tenantIds('all', 'default')).toEqual(['wb']);
    expect(tenantIds('none', 'default')).toEqual(['wb']);
    expect(tenantIds('all')).toEqual(['wa', 'wb', 'wx', 'wxa']);
  });

  it('keeps the windows whose name, reason, model or entity has the search text', () => {
    const named = [
      win('patching', 'upcoming', NOW, NOW + HOUR, { targets: [{ modelId: 'a' }] }),
      win('w2', 'upcoming', NOW, NOW + HOUR, { reason: 'Database upgrade', targets: [{ modelId: 'x' }] }),
      win('w3', 'upcoming', NOW, NOW + HOUR, {
        targets: [{ modelId: 'b', entities: [{ name: 'checkout', title: 'Checkout' }] }],
      }),
    ];
    const found = (q: string) => filterWindows(named, rows, 'all', [], undefined, q).map((w) => w.id);
    expect(found('PATCH')).toEqual(['patching']);
    expect(found('upgrade')).toEqual(['w2']);
    expect(found('checkout')).toEqual(['w3']);
    expect(found('')).toEqual(['patching', 'w2', 'w3']);
    expect(filterWindows(named, rows, 'none', [], undefined, 'patch')).toEqual([]);
  });

  it('matches a window by the owners of its models, as the root page matches models', () => {
    expect(ids('all')).toEqual(['wa', 'wb', 'wx', 'wxa']);
    expect(ids('2')).toEqual(['wa', 'wxa']);
    expect(ids('mine', ['2'])).toEqual(['wa', 'wxa']);
    expect(ids('mine', ['9'])).toEqual([]);
    expect(ids('none')).toEqual(['wb', 'wx', 'wxa']);
  });
});
