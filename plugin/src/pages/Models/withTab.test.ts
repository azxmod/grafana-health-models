import { withTab } from './models';

describe('withTab', () => {
  const alerts = new URLSearchParams(
    'model=m&tab=alerts&alertQ=check&alertView=history&alertSeverity=Sev1&alertEntity=e'
  );

  it('drops every Alerts-tab parameter when leaving the tab', () => {
    expect(withTab(alerts, 'graph').toString()).toBe('model=m');
    expect(withTab(alerts, 'maintenance').toString()).toBe('model=m&tab=maintenance');
  });

  it('keeps them on the Alerts tab', () => {
    expect(withTab(alerts, 'alerts').get('alertQ')).toBe('check');
  });

  it('a bell opens the Alerts tab on that entity only', () => {
    const next = withTab(alerts, 'alerts', 'web');
    expect(next.get('alertEntity')).toBe('web');
    expect(next.get('alertQ')).toBeNull();
  });
});
