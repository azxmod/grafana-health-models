import { STATE_COLORS } from '../../panel/data';
import { TimelineEvent } from './timelineResource';
import { foldReleased, spanEnd, spanText, timelineLine } from './timelineText';

const at = Date.UTC(2026, 10, 20, 12, 0);
const ev = (kind: string, detail: Record<string, unknown> = {}, over: Partial<TimelineEvent> = {}): TimelineEvent => ({
  at,
  kind,
  actor: 'plugin',
  detail,
  ...over,
});
const names = (id: string) => (id === '1' ? 'Platform team' : `Team ${id}`);
const line = (e: TimelineEvent) => timelineLine(e, names);
const text = (e: TimelineEvent) => line(e).text;

describe('timelineLine of a "can\'t read" card', () => {
  test("fired says what can't be read and why; recovered says it reads again", () => {
    expect(line(ev('fired', { readError: "Grafana can't sign in to Azure" }))).toMatchObject({
      name: "Can't read",
      text: "Grafana can't sign in to Azure",
      dot: STATE_COLORS.Unhealthy,
    });
    expect(line(ev('recovered', { readsAgain: true, openSeconds: 120 }))).toMatchObject({
      name: 'Reads again',
      text: 'after 2 min',
      dot: STATE_COLORS.Healthy,
    });
  });
});

describe('timelineLine of a card updated in place', () => {
  test('a "can\'t read" card that fired again says Updated, not Posted', () => {
    expect(line(ev('posted', { channel: 'teams', updated: true }, { teamName: 'Platform team' }))).toMatchObject({
      name: 'Updated',
      text: 'Platform team · Teams: the card is open again',
    });
    expect(line(ev('posted', { channel: 'teams' }, { teamName: 'Platform team' })).name).toBe('Posted');
  });
});

describe('timelineLine', () => {
  test('fired and state rows say the state, not the entity, and take its color', () => {
    const fired = line(
      ev('fired', { commitment: 'Checkout', state: 'Degraded', severity: 'Sev2', cause: 'Cause: Errors' })
    );
    expect(fired).toMatchObject({
      name: 'Degraded · Sev2',
      text: 'Cause: Errors',
      dot: STATE_COLORS.Degraded,
    });
    expect(line(ev('state', { commitment: 'Checkout', from: 'Degraded', to: 'Unhealthy' }))).toMatchObject({
      name: 'Unhealthy',
      text: 'from Degraded',
      dot: STATE_COLORS.Unhealthy,
    });
    expect(line(ev('fired')).name).toBe('Fired');
    expect(line(ev('fired', { state: 'Degraded', severity: 'Sev2', cause: 'X is failing' }))).toMatchObject({
      name: 'Degraded · Sev2',
      text: 'Cause: X is failing',
      dot: STATE_COLORS.Degraded,
    });
    expect(line(ev('recovered', { openSeconds: 660 }))).toMatchObject({
      name: 'Healthy',
      text: 'after 11 min',
      dot: STATE_COLORS.Healthy,
    });
  });

  test('a state row names the new state with its severity and says the old one, once the severity stayed, as before without it', () => {
    const state = (d: Record<string, unknown>) => line(ev('state', { from: 'Degraded', to: 'Unhealthy', ...d }));
    expect(state({ fromSeverity: 'Sev2', toSeverity: 'Sev1' })).toMatchObject({
      name: 'Unhealthy · Sev1',
      text: 'from Degraded · Sev2',
    });
    expect(
      line(ev('state', { from: 'Unhealthy', to: 'Degraded', fromSeverity: 'Sev1', toSeverity: 'Sev2' }))
    ).toMatchObject({ name: 'Degraded · Sev2', text: 'from Unhealthy · Sev1' });
    expect(state({ fromSeverity: 'Sev2', toSeverity: 'Sev2' })).toMatchObject({
      name: 'Unhealthy · Sev2',
      text: 'from Degraded',
    });
    expect(state({})).toMatchObject({ name: 'Unhealthy', text: 'from Degraded' });
  });

  test('says who a card went to, by the team name kept with the event, never an ID', () => {
    const posted = ev(
      'posted',
      { channel: 'teams', route: 'following', mentions: ['oncall'] },
      { team: 'follow:4', teamName: 'Customers team' }
    );
    expect(text(posted)).toBe('Customers team (following) · Teams · mentioning oncall');
    expect(text(ev('posted', { channel: 'teams', route: 'owner' }, { team: '1' }))).toBe(
      'Platform team (owner) · Teams'
    );
    expect(text(ev('posted', { channel: 'teams' }, { team: 'follow:3' }))).toBe('Team 3 · Teams');
  });

  test('a Posted row carries the chat message link, https only', () => {
    const link = 'https://teams.microsoft.com/l/message/19:c@thread.tacv2/1?parentMessageId=1&tenantId=t';
    expect(line(ev('posted', { channel: 'teams', link }, { team: '1' })).link).toBe(link);
    expect(line(ev('posted', { channel: 'teams' }, { team: '1' })).link).toBeUndefined();
    expect(line(ev('posted', { channel: 'teams', link: 'javascript:alert(1)' }, { team: '1' })).link).toBeUndefined();
    expect(line(ev('posted', { channel: 'teams', link: 'http://example.com/m' }, { team: '1' })).link).toBeUndefined();
  });

  test('mutes read with how long, who and why', () => {
    const until = new Date(at + 3600_000).toISOString();
    expect(text(ev('muted', { until, reason: 'deploy' }, { actor: 'admin' }))).toBe('1 h, by admin: deploy');
    expect(text(ev('muted', { until: '0001-01-01T00:00:00Z' }, { actor: 'admin' }))).toBe(
      'until it recovers, by admin'
    );
    expect(text(ev('unmuted', { expired: true }))).toBe('the mute ran out');
    expect(text(ev('unmuted', { recovered: true }))).toBe('the mute ended with the alert');
    expect(text(ev('unmuted', {}, { actor: 'admin' }))).toBe('by admin');
    expect(text(ev('unmuted', { resolved: true }, { actor: 'admin' }))).toBe(
      'the mute ended when admin resolved the alert manually'
    );
    expect(text(ev('flapping', { afterSeconds: 120, count: 1, state: 'Unhealthy' }))).toBe('fired again after 2 min');
    expect(text(ev('flapping', { afterSeconds: 120, count: 3 }))).toBe('fired again after 2 min (3×)');
    expect(text(ev('recovered', { openSeconds: 600, noticedLate: true }))).toBe('after 10 min · recovery noticed late');
  });

  test('the other kinds', () => {
    expect(text(ev('held', { by: 'maintenance', name: 'Patching' }, { team: '1' }))).toBe(
      'Platform team: held back by the maintenance window Patching'
    );
    expect(text(ev('released', {}, { team: '1' }))).toBe('Platform team: the held notification was posted');
    expect(line(ev('delivery_failed', { channel: 'teams', error: 'bot removed' }, { team: '1' }))).toMatchObject({
      name: 'Delivery failed',
      text: 'Teams for Platform team: bot removed',
    });
    expect(text(ev('recovered', { openSeconds: 7500 }))).toBe('after 2 h 5 min');
    expect(text(ev('acknowledged', {}, { actor: 'Azure' }))).toBe('in Azure');
    expect(text(ev('acknowledged', {}, { actor: 'bea' }))).toBe('by bea in Azure');
    expect(line(ev('resolved', { reason: 'fixed' }, { actor: 'bea' }))).toMatchObject({
      name: 'Resolved manually',
      text: 'by bea: fixed',
    });
    // A card closed without recovery has its own name, never Healthy
    for (const [why, name] of [
      ['off', 'Notifications turned off'],
      ['paused', 'Alert rule paused'],
      ['removed', 'Alert rule removed'],
      ['gone', 'Alert no longer active'],
      ['noalert', 'No alert for its state'],
    ]) {
      expect(line(ev('closed', { why, reason: name.toLowerCase() })).name).toBe(name);
    }
    // (an event from before the reasons had their code is just Closed)
    expect(line(ev('closed', { reason: 'notifications are off' })).name).toBe('Closed');
    expect(line(ev('back', { state: 'Unhealthy', severity: 'Sev1', after: 'alert rule paused' }))).toMatchObject({
      name: 'Alert back',
      text: 'Unhealthy · Sev1, after alert rule paused',
      dot: STATE_COLORS.Unhealthy,
    });
    expect(line(ev('closed', { reason: 'something else' }))).toMatchObject({
      name: 'Closed',
      text: 'the card was closed: something else',
    });
  });
});

describe('spanText', () => {
  test('rounds to the minute', () => {
    expect(spanText(20_000)).toBe('less than a minute');
    expect(spanText(5 * 60_000)).toBe('5 min');
    expect(spanText(26 * 3600_000)).toBe('1 d 2 h');
  });
});

describe('foldReleased', () => {
  test('a held notification that was released and posted is one row; a lone Released stays', () => {
    const held = ev('held', {}, { at, team: '1' });
    const released = ev('released', {}, { at: at + 1000, team: '1' });
    const posted = ev('posted', { channel: 'teams' }, { at: at + 2000, team: '1' });
    const otherTeam = ev('posted', { channel: 'teams' }, { at: at + 2000, team: '2' });
    const rows = foldReleased([held, released, posted, otherTeam]);
    expect(rows.map((e) => e.kind)).toEqual(['held', 'posted', 'posted']);
    expect(line(rows[1]).text).toContain('held back, then released');
    expect(line(rows[2]).text).not.toContain('held back');
    expect(foldReleased([held, released]).map((e) => e.kind)).toEqual(['held', 'released']);
  });
});

describe('spanEnd', () => {
  test('an open alert runs to its last event, a closed one to the event that ended it', () => {
    const events = [
      ev('fired', {}, { at }),
      ev('recovered', {}, { at: at + 60_000 }),
      ev('posted', {}, { at: at + 90_000 }),
    ];
    expect(spanEnd(events, true)).toBe(at + 90_000);
    expect(spanEnd(events, false)).toBe(at + 60_000);
    expect(spanEnd([ev('fired', {}, { at })], false)).toBe(at);
  });
});
