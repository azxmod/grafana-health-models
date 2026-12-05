import { defaultMode, modeConfig } from './mode';

describe('graph modes', () => {
  it('a dashboard dims on a pick and has no context, fit, legend or host pick', () => {
    expect(modeConfig('dashboard')).toEqual({
      natural: false,
      contextRows: false,
      dimsContext: false,
      opensNested: false,
      hostPicks: false,
      dimsOnPick: true,
      legend: false,
      quickLook: false,
    });
  });

  it('the drawer is the dashboard with the quick look', () => {
    expect(modeConfig('drawer')).toEqual({ ...modeConfig('dashboard'), quickLook: true });
  });

  it('the model page opens fitted with context, a legend and its own pick, and never dims on one', () => {
    expect(modeConfig('modelPage')).toMatchObject({
      natural: true,
      contextRows: true,
      dimsContext: true,
      opensNested: true,
      hostPicks: true,
      dimsOnPick: false,
      legend: true,
      quickLook: false,
    });
  });

  it('a panel its host did not name is a dashboard, or the drawer when the option asks', () => {
    expect(defaultMode(undefined)).toBe('dashboard');
    expect(defaultMode(false)).toBe('dashboard');
    expect(defaultMode(true)).toBe('drawer');
  });
});
