import { AlertSettings, ModelStatus } from '../../components/AppConfig/status';
import { notificationOf, notificationRank } from './notifications';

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

const on = { notifications: true };

describe('notificationOf', () => {
  it('notifies a model with entities that define alerts and says how many', () => {
    expect(notificationOf(model({}), on)).toEqual({ state: 'notified', reason: '6 entities have alerts' });
  });

  it('does not notify a model without entities that define alerts', () => {
    expect(notificationOf(model({ withAlerts: 0 }), on)).toEqual({
      state: 'notNotified',
      reason: 'no entities with alerts',
    });
  });

  it('posts nothing with the Notifications switch off, whatever the model says', () => {
    const off = { notifications: false };
    for (const m of [model({})]) {
      expect(notificationOf(m, off)).toEqual({
        state: 'notNotified',
        reason: "silent: notifications are off (switched on in the model's settings)",
      });
    }
  });

  it('is unknown when a setting could not be read', () => {
    const unknown = { state: 'unknown', reason: "the alert settings couldn't be read" };
    expect(notificationOf(model({}), {})).toEqual(unknown);
  });

  it('has none for a model that cannot be read', () => {
    expect(notificationOf(model({ error: 'forbidden' }), on)).toBeUndefined();
    expect(notificationOf(model({ error: 'forbidden' }), {})).toBeUndefined();
  });
});

describe('notificationRank', () => {
  it('sorts notified first, then unknown, then models that cannot be read', () => {
    const r = (m: Partial<ModelStatus>, s: AlertSettings = on) => notificationRank(notificationOf(model(m), s));
    expect(r({})).toBeLessThan(r({ withAlerts: 0 }));
    expect(r({ withAlerts: 0 })).toBeGreaterThan(r({}));
    expect(r({}, {})).toBeLessThan(r({ error: 'x' }));
  });
});

describe('maintenance windows', () => {
  const until = Date.parse('2026-10-25T14:00:00Z');

  it('pauses a model with a window on the model, saying until when', () => {
    const n = notificationOf(model({ maintenanceWindows: 1, maintenanceUntil: until, maintenanceModel: true }), on);
    expect(n).toMatchObject({ state: 'paused', reason: expect.stringMatching(/^Paused: maintenance until /) });
    expect(n?.maintenance).toBe(n?.reason);
  });

  it('keeps the state for a window on part of the model and adds the line', () => {
    const n = notificationOf(model({ maintenanceWindows: 1, maintenanceUntil: until }), on);
    expect(n?.state).toBe('notified');
    expect(n?.maintenance).toMatch(/^Maintenance on part of the model until /);
  });

  it('has no line without a window', () => {
    expect(notificationOf(model({}), on)?.maintenance).toBeUndefined();
  });
});
