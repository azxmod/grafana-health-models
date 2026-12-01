import { dashboardZone } from './dashboardZone';

describe('dashboardZone', () => {
  test('utc is UTC, a named zone stays, the browser one resolves to a name', () => {
    expect(dashboardZone('utc')).toBe('UTC');
    expect(dashboardZone('Europe/Prague')).toBe('Europe/Prague');
    for (const z of ['browser', '', undefined]) {
      expect(dashboardZone(z)).toBe(Intl.DateTimeFormat().resolvedOptions().timeZone);
    }
  });
});
