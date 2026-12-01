import { DiagLine, diagLinkUrl, filterDiagnostics, filterOpenCards, OpenCard, whatOf } from './diagnostics';

const line = (id: string, area: DiagLine['area'], model?: string): DiagLine => ({
  id,
  area,
  severity: 'warning',
  what: id,
  model,
});

describe('filterDiagnostics', () => {
  const lines = [
    line('db', 'plugin'),
    line('bot', 'plugin'),
    line('flap', 'models', 'custom/Shop'),
    line('owner', 'models', 'custom/other'),
  ];
  it('keeps everything without filters', () => {
    expect(filterDiagnostics(lines)).toHaveLength(4);
  });
  it('filters by area', () => {
    expect(filterDiagnostics(lines, 'models').map((l) => l.id)).toEqual(['flap', 'owner']);
  });
  it('filters by model ignoring case, which leaves out the lines of no model', () => {
    expect(filterDiagnostics(lines, undefined, 'custom/shop').map((l) => l.id)).toEqual(['flap']);
  });
  it('combines both', () => {
    expect(filterDiagnostics(lines, 'plugin', 'custom/shop')).toEqual([]);
  });
});

describe('diagLinkUrl', () => {
  it('opens the model page, or its settings', () => {
    expect(diagLinkUrl({ kind: 'model', id: 'custom/a b', label: 'x' })).toBe(
      '/a/azxmod-healthmodels-app/models/custom%2Fa%20b'
    );
    expect(diagLinkUrl({ kind: 'model-settings', id: 'm', label: 'x' })).toBe(
      '/a/azxmod-healthmodels-app/models/m?tab=settings'
    );
  });
  it('opens a team on the Settings page and a settings tab on the configuration page', () => {
    expect(diagLinkUrl({ kind: 'team', id: '4', label: 'x' })).toBe('/a/azxmod-healthmodels-app/settings?team=4');
    expect(diagLinkUrl({ kind: 'settings', id: 'database', label: 'x' })).toBe(
      '/plugins/azxmod-healthmodels-app?page=configuration&tab=database'
    );
  });
});

describe('whatOf', () => {
  it('writes the times of a sentence in the given time zone', () => {
    const l = { ...line('a', 'entities'), at: '2026-11-20T21:30:00Z' };
    expect(whatOf({ ...l, what: 'Web changed 7 times (the last at {at:time})' }, 'Europe/Prague')).toBe(
      'Web changed 7 times (the last at 22:30)'
    );
    expect(whatOf({ ...l, what: 'Unknown since {at:datetime}: no data' }, 'Europe/Prague')).toBe(
      'Unknown since 20 Nov 22:30: no data'
    );
    expect(whatOf({ ...l, what: 'Unknown since {at:datetime}' }, 'UTC')).toBe('Unknown since 20 Nov 21:30');
    expect(whatOf({ ...line('b', 'plugin'), what: 'no time' }, 'UTC')).toBe('no time');
  });
});

describe('filterOpenCards', () => {
  const card = (entity: string, modelId: string, model: string, teamName: string): OpenCard => ({
    card: `${modelId}|${entity}`,
    modelId,
    model,
    entity,
    team: teamName,
    teamName,
    mode: 'Owner',
    channel: 'Teams',
  });
  const cards = [
    card('Checkout', 'custom/online-shop', 'online-shop', 'Application team'),
    card('Product search', 'custom/online-shop', 'online-shop', 'Customers team'),
    card('Storage', 'custom/other', 'other', 'Platform team'),
  ];
  it('keeps every card without filters', () => {
    expect(filterOpenCards(cards, undefined, '')).toHaveLength(3);
  });
  it('keeps the cards of the models the Team and Tenant filters keep, and of the one model', () => {
    expect(filterOpenCards(cards, new Set(['custom/online-shop']), '')).toHaveLength(2);
    expect(filterOpenCards(cards, undefined, 'custom/other').map((c) => c.entity)).toEqual(['Storage']);
    expect(filterOpenCards(cards, new Set(['custom/other']), 'custom/online-shop')).toHaveLength(0);
  });
  it('keeps a "can\'t read" card by its own team, and drops it for a chosen model', () => {
    const err: OpenCard = {
      ...card("Can't read Azure", '', '', 'Platform team'),
      team: '7',
      readError: true,
      cause: "Grafana can't sign in to Azure",
    };
    const all = [...cards, err];
    expect(filterOpenCards(all, new Set(['custom/other']), '')).toHaveLength(2);
    expect(filterOpenCards(all, new Set(['custom/other']), '', '', (t) => t === '7')).toHaveLength(2);
    expect(filterOpenCards(all, new Set<string>(), '', '', (t) => t === '8')).toHaveLength(0);
    expect(filterOpenCards(all, undefined, 'custom/other')).toHaveLength(1);
    expect(filterOpenCards(all, undefined, '', 'sign in').map((c) => c.entity)).toEqual(["Can't read Azure"]);
  });
  it('searches the entity, the model and the team name', () => {
    expect(filterOpenCards(cards, undefined, '', 'search').map((c) => c.entity)).toEqual(['Product search']);
    expect(filterOpenCards(cards, undefined, '', 'PLATFORM').map((c) => c.entity)).toEqual(['Storage']);
    expect(filterOpenCards(cards, undefined, '', 'online').map((c) => c.entity)).toEqual([
      'Checkout',
      'Product search',
    ]);
  });
});
