import {
  formOf,
  hasModel,
  MaintenanceWindow,
  resolveTime,
  resolveWhen,
  targetProblems,
  toRequest,
  validateForm,
  windowDetail,
  windowSummary,
  WindowForm,
} from './maintenanceResource';

jest.mock('@grafana/runtime', () => ({
  ...jest.requireActual('@grafana/runtime'),
  getBackendSrv: () => ({}),
}));

const NOW = Date.parse('2026-10-25T12:00:00Z');
const HOUR = 3_600_000;

const form = (f: Partial<WindowForm> = {}): WindowForm => ({
  name: 'Database upgrade',
  targets: [{ modelId: 'custom/online-shop', entities: [] }],
  when: { from: 'now', to: 'now+1h' },
  reason: 'upgrade',
  zone: 'Europe/Prague',
  ...f,
});

describe('resolveTime', () => {
  it('reads now, now+2h and now-30m from now, and an absolute time as it is', () => {
    expect(resolveTime('now', NOW)).toBe(NOW);
    expect(resolveTime('now+2h', NOW)).toBe(NOW + 2 * HOUR);
    expect(resolveTime('now+1d', NOW)).toBe(NOW + 24 * HOUR);
    expect(resolveTime('now-30m', NOW)).toBe(NOW - 30 * 60_000);
    expect(resolveTime(NOW + 5, NOW)).toBe(NOW + 5);
    expect(resolveTime('tomorrow', NOW)).toBeUndefined();
  });

  it('resolves both ends of a range', () => {
    expect(resolveWhen({ from: 'now', to: 'now+4h' }, NOW)).toEqual({ start: NOW, end: NOW + 4 * HOUR });
  });
});

describe('validateForm', () => {
  it('accepts a name, a range, a reason and a model', () => {
    expect(validateForm(form(), NOW)).toEqual([]);
  });

  it('wants a name of at most 60 characters', () => {
    expect(validateForm(form({ name: '  ' }), NOW)).toEqual(['Give the window a name.']);
    expect(validateForm(form({ name: 'x'.repeat(61) }), NOW)).toEqual(['The name is limited to 60 characters.']);
  });

  it('wants at least one model', () => {
    expect(validateForm(form({ targets: [] }), NOW)).toEqual(['Add at least one model.']);
  });

  it('wants an end after the start and not in the past, and a range that is a time', () => {
    expect(validateForm(form({ when: { from: 'now', to: NOW - HOUR } }), NOW)).toEqual(['The end is in the past.']);
    expect(validateForm(form({ when: { from: NOW + 2 * HOUR, to: NOW + HOUR } }), NOW)).toEqual([
      'The end must be after the start.',
    ]);
    expect(validateForm(form({ when: { from: 'now', to: 'soon' } }), NOW)).toEqual([
      'Choose when the window starts and ends.',
    ]);
    // A start in the past is now
    expect(validateForm(form({ when: { from: NOW - HOUR, to: NOW + HOUR } }), NOW)).toEqual([]);
  });

  it('wants a reason, and not a blank one', () => {
    expect(validateForm(form({ reason: '' }), NOW)).toEqual(['Give the reason: it is shown on the cards.']);
    expect(validateForm(form({ reason: '   ' }), NOW)).toEqual(['Give the reason: it is shown on the cards.']);
  });

  it('limits the length and the reason', () => {
    expect(validateForm(form({ when: { from: 'now', to: NOW + 91 * 24 * HOUR } }), NOW)).toEqual([
      'A window can last at most 90 days.',
    ]);
    expect(validateForm(form({ reason: 'x'.repeat(201) }), NOW)).toEqual(['The reason is limited to 200 characters.']);
  });
});

describe('targetProblems', () => {
  it('wants a model in every row, once, and entities where the model is not the Model', () => {
    expect(targetProblems([{ entities: [] }])).toEqual(['Choose the model in every target.']);
    expect(
      targetProblems([
        { modelId: 'a/Shop', entities: [] },
        { modelId: 'a/shop', entities: ['web'] },
      ])
    ).toEqual(['A model can be in the window once: one target per model.']);
    expect(
      targetProblems([
        { modelId: 'a/shop', entities: [] },
        { modelId: 'b/shop', entities: ['storage'] },
      ])
    ).toEqual([]);
  });
});

describe('a repeating form', () => {
  const rule = {
    interval: 2,
    unit: 'week' as const,
    weekdays: [0],
    at: '02:00',
    minutes: 120,
    location: 'Europe/Madrid',
    startsOn: '2026-10-25',
  };

  it('sends the rule in place of the times and the zone', () => {
    const r = toRequest(form({ repeat: { ...rule, until: '' } }), NOW);
    expect(r).toMatchObject({ start: undefined, end: undefined, zone: undefined });
    expect(r.repeat).toEqual({ ...rule, until: undefined });
  });

  it('checks the rule, not the times', () => {
    // the times of a once window are not looked at
    expect(validateForm(form({ when: { from: 'now', to: NOW - HOUR }, repeat: rule }), NOW)).toEqual([]);
    expect(validateForm(form({ repeat: { ...rule, weekdays: [] } }), NOW)).toEqual(['Choose at least one weekday.']);
  });

  it('is read back into the form with its rule and zone', () => {
    const w: MaintenanceWindow = { ...online, repeat: rule, zone: undefined };
    expect(formOf(w).repeat).toEqual(rule);
    expect(formOf({ ...online, zone: 'Asia/Tokyo' }).zone).toBe('Asia/Tokyo');
  });
});

describe('toRequest', () => {
  it('sends the name, each target as all entities or the chosen ones, and the end as a time from now', () => {
    expect(
      toRequest(
        form({
          name: ' Shared upgrade ',
          reason: ' DB upgrade ',
          targets: [
            { modelId: 'a/shop', entities: [] },
            { modelId: 'b/shop', entities: ['storage', 'queue'] },
          ],
        }),
        NOW
      )
    ).toEqual({
      name: 'Shared upgrade',
      targets: [
        { modelId: 'a/shop', entities: undefined },
        { modelId: 'b/shop', entities: ['storage', 'queue'] },
      ],
      start: undefined,
      end: '2026-10-25T13:00:00.000Z',
      reason: 'DB upgrade',
      zone: 'Europe/Prague',
    });
  });

  it('sends a future start, and makes a range of date math absolute', () => {
    const r = toRequest(form({ when: { from: 'now+1h', to: 'now+2h' } }), NOW);
    expect(r).toMatchObject({ start: '2026-10-25T13:00:00.000Z', end: '2026-10-25T14:00:00.000Z' });
    // A start that is now or past is not sent
    expect(toRequest(form({ when: { from: NOW - HOUR, to: NOW + HOUR } }), NOW)).toMatchObject({ start: undefined });
  });
});

const online: MaintenanceWindow = {
  id: 'w',
  name: 'Shared upgrade',
  targets: [
    { modelId: 'a/example-shop', model: 'example-shop' },
    {
      modelId: 'b/online-shop',
      model: 'online-shop',
      entities: [{ name: 'storage', title: 'Storage' }, { name: 'queue' }],
    },
    { modelId: 'c/x' },
  ],
  reason: 'DB',
  start: '2026-10-25T11:00:00Z',
  end: '2026-10-25T13:00:00Z',
  status: 'upcoming',
};

describe('windowSummary and windowDetail', () => {
  it('name the models in a line, always the names, and one line each for the tooltip', () => {
    expect(windowSummary({ targets: [online.targets[0]] })).toBe('example-shop');
    expect(windowSummary({ targets: [online.targets[1]] })).toBe('online-shop: Storage, queue');
    expect(windowSummary({ targets: online.targets.slice(0, 2) })).toBe('example-shop, online-shop: Storage, queue');
    expect(windowSummary(online)).toBe('example-shop, online-shop, c/x: Storage, queue');
    expect(windowDetail(online)).toBe('example-shop: all entities\nonline-shop: Storage, queue\nc/x: all entities');
  });

  it('say whether a model is in the window', () => {
    expect(hasModel(online, 'B/Online-Shop')).toBe(true);
    expect(hasModel(online, 'd/x')).toBe(false);
  });
});

describe('formOf', () => {
  it('turns a window into a form with its name, times as absolute times and its targets, and sends them back', () => {
    const f = formOf(online);
    expect(f).toMatchObject({ name: 'Shared upgrade', reason: 'DB' });
    expect(f.when).toEqual({ from: Date.parse(online.start), to: Date.parse(online.end) });
    expect(f.targets.slice(0, 2)).toEqual([
      { modelId: 'a/example-shop', entities: [] },
      { modelId: 'b/online-shop', entities: ['storage', 'queue'] },
    ]);
    expect(toRequest(f, Date.parse('2026-10-25T10:00:00Z'))).toMatchObject({
      name: 'Shared upgrade',
      start: '2026-10-25T11:00:00.000Z',
      end: '2026-10-25T13:00:00.000Z',
    });
  });
});
