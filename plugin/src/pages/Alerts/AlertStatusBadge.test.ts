import { alertStatus } from './AlertStatusBadge';
import { TimelineEvent } from './timelineResource';
import { closedStatus } from './timelineText';

const ev = (kind: string, detail: Record<string, unknown> = {}): TimelineEvent => ({
  at: 1,
  kind,
  actor: 'plugin',
  detail,
});

describe('alertStatus', () => {
  test('an alert whose card was closed for a reason is Paused or Closed, never Firing', () => {
    expect(alertStatus({ ended: 'paused' })).toBe('Paused');
    for (const why of ['removed', 'off', 'gone']) {
      expect(alertStatus({ ended: why })).toBe('Closed');
    }
    // A resolved time is Recovered and wins over a later card's ending; an open card has no ended
    expect(alertStatus({ resolved: true, ended: 'paused' })).toBe('Recovered');
    expect(alertStatus({ muted: true })).toBe('Muted');
    expect(alertStatus({})).toBe('Firing');
  });
});

describe('how an incident ended', () => {
  test('the ending tells recovered, resolved manually, paused and closed apart', () => {
    expect(alertStatus({ resolved: true, ending: 'recovered' })).toBe('Recovered');
    expect(alertStatus({ resolved: true, ending: 'resolved' })).toBe('Resolved manually');
    expect(alertStatus({ resolved: true, ending: 'paused' })).toBe('Paused');
    expect(alertStatus({ resolved: true, ending: 'closed' })).toBe('Closed');
    // an ended alert with no events behind it recovered
    expect(alertStatus({ resolved: true })).toBe('Recovered');
  });
});

describe('closedStatus', () => {
  test('the last ending decides', () => {
    expect(closedStatus([ev('fired'), ev('closed', { why: 'paused' })])).toBe('Paused');
    expect(closedStatus([ev('fired'), ev('closed', { why: 'removed' })])).toBe('Closed');
    expect(closedStatus([ev('fired'), ev('recovered')])).toBe('Recovered');
    expect(closedStatus([ev('closed', { why: 'paused' }), ev('fired'), ev('resolved')])).toBe('Resolved manually');
    expect(closedStatus([])).toBe('Recovered');
  });
});
