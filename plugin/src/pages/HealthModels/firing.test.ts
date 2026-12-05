import { FieldType, toDataFrame } from '@grafana/data';

import type { Row } from '../Models/row';
import {
  FiringAlert,
  firingFor,
  firingFrom,
  firingUrl,
  formatFired,
  mapLimited,
  onlySeverity,
  sortAlerts,
  unlistedModels,
  withActiveAlerts,
} from './firing';

const a = (over: Partial<FiringAlert>): FiringAlert => ({
  dsUid: 'ds',
  modelId: 'custom/shop',
  modelName: 'shop',
  entity: 'Checkout',
  entityName: 'checkout',
  severity: 'Sev3',
  fired: 1000,
  ...over,
});

describe('firing alerts', () => {
  it('reads the alerts frame', () => {
    const frame = toDataFrame({
      fields: [
        { name: 'Fired', type: FieldType.time, values: [5000] },
        { name: 'Entity', values: ['Checkout'] },
        { name: 'entityName', values: ['checkout'] },
        { name: 'Severity', values: ['Sev1'] },
        { name: 'Incident', values: [123] },
      ],
    });
    expect(firingFrom([frame], { dsUid: 'ds', id: 'custom/shop', name: 'shop' })).toEqual([
      a({ severity: 'Sev1', fired: 5000, incident: 123 }),
    ]);
  });

  it('puts the most severe first, then the longest firing', () => {
    const sorted = sortAlerts([
      a({ severity: 'Sev3', fired: 1 }),
      a({ severity: 'Sev1', fired: 9 }),
      a({ severity: 'Sev1', fired: 2 }),
    ]);
    expect(sorted.map((x) => `${x.severity}@${x.fired}`)).toEqual(['Sev1@2', 'Sev1@9', 'Sev3@1']);
  });

  it('keeps alerts of unknown time together, last', () => {
    const sorted = sortAlerts([a({ fired: 0, entity: 'x' }), a({ fired: 0, entity: 'y' }), a({ fired: 5 })]);
    expect(sorted.map((x) => x.fired)).toEqual([5, 0, 0]);
  });

  it('keeps one severity, or all', () => {
    const list = [a({ severity: 'Sev1' }), a({ severity: 'Sev2' })];
    expect(onlySeverity(list, 'sev2')).toHaveLength(1);
    expect(onlySeverity(list)).toHaveLength(2);
  });

  it('says when it fired: today, yesterday, or the date', () => {
    const now = Date.UTC(2026, 10, 18, 16, 0);
    expect(formatFired(Date.UTC(2026, 10, 18, 15, 46), now, 'utc')).toBe('Today 15:46');
    expect(formatFired(Date.UTC(2026, 10, 17, 9, 12), now, 'utc')).toBe('Yesterday 09:12');
    expect(formatFired(Date.UTC(2026, 10, 3, 9, 12), now, 'utc')).toBe('3 Nov 09:12');
    expect(formatFired(0, now, 'utc')).toBe('');
  });

  it('runs at most the limit at once and keeps the order', async () => {
    let running = 0;
    let most = 0;
    const out = await mapLimited([1, 2, 3, 4, 5, 6, 7], 3, async (n) => {
      running++;
      most = Math.max(most, running);
      await new Promise((r) => setTimeout(r, 5));
      running--;
      return n * 2;
    });
    expect(out).toEqual([2, 4, 6, 8, 10, 12, 14]);
    expect(most).toBe(3);
  });

  it('leaves out of the box the models whose row counts states, not alerts', () => {
    const row = (alertsChoice: boolean, alertsSource: string) =>
      ({ status: { id: 'm', activeAlerts: 2, alertsChoice, alertsSource } }) as unknown as Row;
    expect(withActiveAlerts([row(true, 'azure'), row(true, 'grafana'), row(false, 'grafana')])).toHaveLength(2);
    expect(unlistedModels([row(true, 'azure'), row(true, 'grafana')])).toBe(1);
  });

  it('says how long in two units', () => {
    const now = 100 * 86_400_000;
    expect(firingFor(now - 30_000, now)).toBe('under a minute');
    expect(firingFor(now - 5 * 60_000, now)).toBe('5 min');
    expect(firingFor(now - (2 * 60 + 5) * 60_000, now)).toBe('2 h 5 min');
    expect(firingFor(now - 28 * 3_600_000, now)).toBe('1 d 4 h');
    expect(firingFor(0, now)).toBe('');
  });

  it('opens the entity, or the model for its own alert', () => {
    expect(firingUrl(a({}))).toBe('/d/azxmod-healthmodels-model?var-ds=ds&var-model=custom%2Fshop&var-entity=checkout');
    expect(firingUrl(a({ entityName: 'shop' }))).toContain('/d/azxmod-healthmodels-model?');
  });
});
