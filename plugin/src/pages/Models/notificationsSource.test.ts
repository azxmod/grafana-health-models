import { ModelStatus } from '../../components/AppConfig/status';
import { notificationOf } from './notifications';

const model = (m: Partial<ModelStatus>): ModelStatus => ({
  name: 'Online shop',
  id: '/m',
  type: 'Azure Monitor',
  commitments: 4,
  withAlerts: 6,
  error: '',
  state: 'Healthy',
  activeAlerts: 0,
  failingSignals: 0,
  alertsSource: '',
  alertsChoice: false,
  maintenanceWindows: 0,
  maintenanceUntil: 0,
  maintenanceModel: false,
  ...m,
});

const only = { notifications: true };

describe('notificationOf with an alerts source', () => {
  it('carries the source the datasource reports', () => {
    expect(notificationOf(model({ alertsSource: 'azure' }), only)).toEqual({
      state: 'notified',
      reason: '6 entities have alerts',
      source: 'azure',
    });
    expect(notificationOf(model({ alertsSource: 'grafana' }), only)?.source).toBe('grafana');
  });

  it('counts the entities that define alerts, whoever raises them', () => {
    expect(notificationOf(model({ alertsSource: 'azure', withAlerts: 0 }), only)).toMatchObject({
      state: 'notNotified',
      source: 'azure',
    });
    expect(notificationOf(model({ alertsSource: 'grafana', withAlerts: 2 }), only)).toEqual({
      state: 'notified',
      reason: '2 entities have alerts',
      source: 'grafana',
    });
  });

  it('keeps the source on a silent model, and leaves it out when unknown', () => {
    expect(notificationOf(model({ alertsSource: 'grafana' }), { notifications: false })).toMatchObject({
      state: 'notNotified',
      source: 'grafana',
    });
    expect(notificationOf(model({ alertsSource: 'x' }), only)).not.toHaveProperty('source');
    expect(notificationOf(model({ alertsSource: 'azure', error: 'forbidden' }), only)).toBeUndefined();
  });
});
