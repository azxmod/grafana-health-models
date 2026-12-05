import { entityOptions, narrowAlerts, statusOfAlert } from './alertsData';
import type { HistoryAlert } from './AlertList';

const alert = (over: Partial<HistoryAlert>): HistoryAlert => ({
  dsUid: 'ds',
  modelId: 'm',
  modelName: 'Shop',
  entity: 'Checkout',
  entityName: 'checkout',
  severity: 'Sev1',
  fired: 1,
  resolved: 0,
  ...over,
});

describe('narrowAlerts', () => {
  const alerts = [alert({}), alert({ entity: 'Search', entityName: 'search', severity: 'Sev2' })];

  it('keeps the alerts of the severity and the entity', () => {
    expect(narrowAlerts(alerts, { severity: 'sev2', text: '' })).toEqual([alerts[1]]);
    expect(narrowAlerts(alerts, { entity: 'checkout', text: '' })).toEqual([alerts[0]]);
  });

  it('searches the entity, and the model name only with byModel', () => {
    expect(narrowAlerts(alerts, { text: 'shop' })).toEqual([]);
    expect(narrowAlerts(alerts, { text: 'shop', byModel: true })).toEqual(alerts);
    expect(narrowAlerts(alerts, { text: 'sear' })).toEqual([alerts[1]]);
  });
});

describe('entityOptions', () => {
  it('lists the entities once, by name, and keeps the chosen one offered', () => {
    const alerts = [alert({}), alert({ fired: 2 })];
    expect(entityOptions(alerts, 'gone')).toEqual([
      { value: '', label: 'All' },
      { value: 'checkout', label: 'Checkout' },
      { value: 'gone', label: 'gone' },
    ]);
  });
});

describe('statusOfAlert', () => {
  it('takes how the incident ended, as the model page tab and the Alerts page both show it', () => {
    expect(statusOfAlert([], alert({ resolved: 5, ending: 'resolved' }))).toBe('Resolved manually');
    expect(statusOfAlert([], alert({ resolved: 5 }))).toBe('Recovered');
    expect(statusOfAlert([], alert({}))).toBe('Firing');
    expect(statusOfAlert([], alert({}), true)).toBe('Recovered');
  });
});
