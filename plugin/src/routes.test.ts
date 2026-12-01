import {
  acknowledgeUrl,
  alertUrl,
  configUrl,
  APP_PAGE_URLS,
  diagnosticsUrl,
  handleUrl,
  modelPath,
  muteUrl,
  scheduleMaintenanceUrl,
  settingsUrl,
  teamSettingsUrl,
} from './routes';

jest.mock('@grafana/runtime', () => ({ locationService: { push: jest.fn() } }));

describe('the app pages', () => {
  it('are under the app', () => {
    expect(APP_PAGE_URLS.overview).toBe('/a/azxmod-healthmodels-app');
    expect(APP_PAGE_URLS.alerts).toBe('/a/azxmod-healthmodels-app/alerts');
  });

  it('name their views with ?tab=, the first view has none', () => {
    expect(settingsUrl()).toBe('/a/azxmod-healthmodels-app/settings');
    expect(settingsUrl('tenants')).toBe('/a/azxmod-healthmodels-app/settings?tab=tenants');
    expect(diagnosticsUrl('rendering')).toBe('/a/azxmod-healthmodels-app/diagnostics?tab=rendering');
  });
});

describe('the links the cards and drawers open', () => {
  it('encode what they carry', () => {
    expect(teamSettingsUrl('a b')).toBe('/a/azxmod-healthmodels-app/settings?team=a%20b');
    expect(handleUrl('c|1', 'resolve')).toBe('/a/azxmod-healthmodels-app/alerts?handle=c%7C1&option=resolve');
    expect(acknowledgeUrl('/subs/1')).toBe('/a/azxmod-healthmodels-app/acknowledge?alert=%2Fsubs%2F1');
    expect(muteUrl('k')).toBe('/a/azxmod-healthmodels-app/mute?card=k');
    expect(alertUrl('custom/shop', 'web cart', 5)).toBe(
      '/a/azxmod-healthmodels-app/alerts?alert=custom%2Fshop|web%20cart|5'
    );
    expect(configUrl()).toBe('/plugins/azxmod-healthmodels-app?page=configuration');
    expect(configUrl('database')).toBe('/plugins/azxmod-healthmodels-app?page=configuration&tab=database');
    expect(scheduleMaintenanceUrl('custom/shop', 'web')).toBe(
      '/a/azxmod-healthmodels-app/maintenance?schedule=1&model=custom%2Fshop&entity=web'
    );
  });

  it('give a model page its ID encoded whole, without a leading slash for short links', () => {
    expect(modelPath('custom/online-shop')).toBe('a/azxmod-healthmodels-app/models/custom%2Fonline-shop');
  });
});
