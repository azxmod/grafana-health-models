import { getAppSettings, getStateStatus, settingsOnly, stateTitle } from './settings';

const replies: Record<string, unknown> = {
  '/api/plugins/azxmod-healthmodels-app/settings': {
    // Operations left in jsonData are not read: the state has them
    jsonData: { rendering: { enabled: false }, models: { 'custom/old': { notifications: false } } },
  },
  '/api/plugins/azxmod-healthmodels-app/resources/operations': {
    operations: { models: { 'custom/shop': { notifications: false } } },
    state: { holding: true },
  },
};

jest.mock('@grafana/runtime', () => ({
  ...jest.requireActual('@grafana/runtime'),
  getBackendSrv: () => ({ get: (url: string) => Promise.resolve(replies[url]) }),
}));

describe('settingsOnly', () => {
  test('leaves out the operations', () => {
    expect(settingsOnly({ rendering: { enabled: true }, models: {}, teams: {}, managed: true })).toEqual({
      rendering: { enabled: true },
      managed: true,
    });
    expect(settingsOnly(undefined)).toEqual({});
  });
});

describe('getAppSettings', () => {
  test('merges the settings with the operations from the state', async () => {
    const s = await getAppSettings();
    expect(s.rendering?.enabled).toBe(false);
    expect(s.models).toEqual({ 'custom/shop': { notifications: false } });
    expect((await getStateStatus())?.holding).toBe(true);
  });
});

describe('stateTitle', () => {
  test('names a lost file, else an unusable one', () => {
    expect(stateTitle({ lost: 'taken over', holding: false })).toBe('Waiting for the state');
    expect(stateTitle({ holding: true })).toBe("The state can't be used");
    expect(stateTitle({ noDatabase: 'no database configured', holding: false })).toBe('No database');
  });
});
