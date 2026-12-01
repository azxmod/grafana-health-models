import { connectionsDraft } from './connections';

import { GeneralDraft, settingsJson, settingsPayload } from './settingsPayload';
const draft = (patch: Partial<GeneralDraft> = {}): GeneralDraft => ({
  rendering: true,
  imageTheme: 'dark',
  teamsImages: 'embedded',
  emailImages: 'embedded',
  slackImages: 'embedded',
  customInterval: '1m',
  ...patch,
});

describe('settingsJson', () => {
  it('sets rendering.enabled and leaves the operations out', () => {
    const saved = {
      rendering: { enabled: true },
      models: { 'custom/shop': {} },
      imagesAccount: 'acct',
    } as never;
    const conn = connectionsDraft({ imagesAccount: 'acct' });
    expect(settingsJson(saved, draft({ rendering: false }), conn)).toEqual({
      rendering: { enabled: false, imageTheme: 'dark' },
      imagesAccount: 'acct',
      teamsBotAppId: undefined,
      teamsBotTenantId: undefined,
      imagesContainer: undefined,
      grafanaUrl: undefined,
      database: undefined,
      customDefaultInterval: undefined,
    });
  });

  it('keeps the retentions it was saved with', () => {
    const saved = { historyRetention: '12M', recordsRetention: '30d' };
    const conn = connectionsDraft(saved);
    expect(settingsJson(saved, draft(), conn)).toMatchObject(saved);
    expect(settingsJson(saved, draft(), { ...conn, recordsRetention: ' 120d ' }).recordsRetention).toBe('120d');
    expect(settingsJson(saved, draft(), { ...conn, timelineRetention: ' 2y ' }).timelineRetention).toBe('2y');
  });

  it('saves Linked images, and leaves the Embedded default out', () => {
    const conn = connectionsDraft({ imagesAccount: 'acct' });
    const linked = settingsJson({}, draft({ teamsImages: 'linked' }), conn);
    expect(linked).toMatchObject({ teamsImages: 'linked' });
    expect(JSON.stringify(linked)).not.toContain('emailImages');
    expect(JSON.stringify(settingsJson({}, draft(), conn))).not.toContain('Images');
  });

  it('sets rendering.imageTheme', () => {
    const conn = connectionsDraft({});
    expect(settingsJson({}, draft({ imageTheme: 'both' }), conn).rendering).toEqual({
      enabled: true,
      imageTheme: 'both',
    });
  });
});

describe('settingsPayload', () => {
  const saved = { rendering: { enabled: true, imageTheme: 'dark' } };
  const conn = connectionsDraft({});

  it('sends nothing when neither the settings nor a secret changed', () => {
    expect(settingsPayload(saved, settingsJson(saved, draft(), conn), conn)).toBeUndefined();
  });

  it('sends the settings when they changed, and the secrets typed', () => {
    const changed = settingsJson(saved, draft({ rendering: false }), conn);
    expect(settingsPayload(saved, changed, conn)).toEqual({ jsonData: changed, secureJsonData: undefined });
    const withSecret = { ...conn, secrets: { teamsBotAppSecret: ' s3cret ' } };
    expect(settingsPayload(saved, settingsJson(saved, draft(), withSecret), withSecret)?.secureJsonData).toEqual({
      teamsBotAppSecret: 's3cret',
    });
  });
});
