import {
  botIncomplete,
  connectionsDraft,
  connectionsJson,
  databaseError,
  databaseJson,
  generateStateKey,
  flappingChangesError,
  reopenWithinError,
  historyRetentionError,
  recordsRetentionError,
  timelineRetentionError,
  secretIsSet,
  secretsToSend,
  smtpError,
} from './connections';

describe('connections', () => {
  it('reads the draft from the saved settings and leaves empty ones out of jsonData', () => {
    const d = connectionsDraft({ teamsBotAppId: 'app', imagesAccount: 'acct' });
    expect(d).toEqual({
      teamsBotAppId: 'app',
      teamsBotTenantId: '',
      teamsTenantId: '',
      imagesAccount: 'acct',
      imagesContainer: '',
      grafanaUrl: '',
      smtp: { host: '', port: '', from: '', fromName: '', user: '', tls: '' },
      directory: { tenantId: '', clientId: '', identityClientId: '', auth: '' },
      database: { engine: '', host: '', port: '', name: '', user: '', sslMode: '', sqlitePath: '' },
      historyRetention: '',
      recordsRetention: '',
      timelineRetention: '',
      flappingChanges: '',
      reopenWithin: '',
      nestingDepth: '',
      secrets: {},
    });
    expect(connectionsJson({ ...d, imagesAccount: ' acct ' })).toEqual({
      teamsBotAppId: 'app',
      teamsBotTenantId: undefined,
      imagesAccount: 'acct',
      imagesContainer: undefined,
      grafanaUrl: undefined,
      database: undefined,
      directory: undefined,
      historyRetention: undefined,
      recordsRetention: undefined,
      timelineRetention: undefined,
      flappingChanges: undefined,
      reopenWithin: undefined,
      nestingDepth: undefined,
    });
    expect(connectionsJson({ ...d, grafanaUrl: ' http://localhost:3000/ ' }).grafanaUrl).toBe('http://localhost:3000/');
  });

  it('sends only the secrets typed or cleared, and knows what is set', () => {
    const d = connectionsDraft({});
    const fields = { imagesAccountKey: true };
    expect(secretsToSend(d)).toEqual({});
    expect(secretIsSet(d, 'imagesAccountKey', fields)).toBe(true);
    expect(secretIsSet(d, 'teamsBotAppSecret', fields)).toBe(false);
    const edited = { ...d, secrets: { imagesAccountKey: '', teamsBotAppSecret: ' s3cret ' } };
    expect(secretsToSend(edited)).toEqual({ imagesAccountKey: '', teamsBotAppSecret: 's3cret' });
    expect(secretIsSet(edited, 'imagesAccountKey', fields)).toBe(false);
    expect(secretIsSet(edited, 'teamsBotAppSecret', fields)).toBe(true);
  });

  it('keeps only the database fields of the chosen engine and checks them', () => {
    const d = connectionsDraft({}).database;
    expect(databaseJson(d)).toBeUndefined();
    expect(databaseError(d)).toBe('');
    const pg = {
      ...d,
      engine: 'Postgres',
      host: ' h ',
      port: '5432',
      name: 'hm',
      user: 'u',
      sslMode: 'require',
      sqlitePath: '/x',
    };
    expect(databaseJson(pg)).toEqual({
      engine: 'postgres',
      host: 'h',
      port: '5432',
      name: 'hm',
      user: 'u',
      sslMode: 'require',
    });
    expect(databaseError(pg)).toBe('');
    expect(databaseError({ ...pg, host: '' })).toMatch(/host/);
    expect(databaseError({ ...pg, port: '70000' })).toMatch(/port/);
    expect(databaseError({ ...pg, engine: 'oracle' })).toMatch(/engine/);
    expect(databaseJson({ ...d, sqlitePath: '/data/x.db' })).toEqual({ engine: undefined, sqlitePath: '/data/x.db' });
  });

  test('generates a 32-byte base64 key each time', () => {
    const a = generateStateKey();
    expect(atob(a)).toHaveLength(32);
    expect(generateStateKey()).not.toBe(a);
  });

  it('wants the bot whole or not at all', () => {
    const d = connectionsDraft({});
    expect(botIncomplete(d, {})).toBe('');
    expect(botIncomplete({ ...d, teamsBotAppId: 'app' }, {})).toMatch(/together/);
    expect(botIncomplete({ ...d, teamsBotAppId: 'a', teamsBotTenantId: 't' }, { teamsBotAppSecret: true })).toBe('');
  });
});

describe('historyRetentionError', () => {
  it.each(['', ' ', '400d', '2w', '12M', '1y', '8760h', '36h30m', '0'])('accepts %p', (v) => {
    expect(historyRetentionError(v)).toBe('');
  });

  it.each(['garbage', '90', 'd', '-5d', '1.5d', '90 days', '5D'])('refuses %p', (v) => {
    expect(historyRetentionError(v)).not.toBe('');
  });

  it('reads and writes the email settings, and says what is missing', () => {
    const d = connectionsDraft({
      smtpHost: 'smtp.example.com',
      smtpPort: 587,
      smtpFrom: 'a@example.com',
      smtpTls: 'tls',
    });
    expect(d.smtp).toEqual({
      host: 'smtp.example.com',
      port: '587',
      from: 'a@example.com',
      fromName: '',
      user: '',
      tls: 'tls',
    });
    expect(connectionsJson({ ...d, smtp: { ...d.smtp, user: ' u ' } })).toMatchObject({
      smtpHost: 'smtp.example.com',
      smtpPort: '587',
      smtpFrom: 'a@example.com',
      smtpUser: 'u',
      smtpTls: 'tls',
      smtpFromName: undefined,
    });
    expect(smtpError(d.smtp)).toBe('');
    expect(smtpError({ ...d.smtp, host: '', from: '' })).toBe('');
    expect(smtpError({ ...d.smtp, from: '' })).toMatch(/server and the sender/);
    expect(smtpError({ ...d.smtp, port: '70000' })).toMatch(/1 to 65535/);
    expect(smtpError({ ...d.smtp, from: 'not an address' })).toMatch(/email address/);
    expect(smtpError({ ...d.smtp, from: 'Health <a@example.com>' })).toMatch(/email address/);
    expect(smtpError({ ...d.smtp, from: 'health@localhost' })).toBe('');
    expect(secretIsSet(d, 'smtpPassword', { smtpPassword: true })).toBe(true);
  });
});

describe('recordsRetentionError', () => {
  it.each(['', '90d', '12M', '2160h', '0'])('accepts %p', (v) => {
    expect(recordsRetentionError(v)).toBe('');
  });

  it.each(['garbage', '90', '-5d'])('refuses %p', (v) => {
    expect(recordsRetentionError(v)).not.toBe('');
  });
});

describe('timelineRetentionError', () => {
  it.each(['', '400d', '2y', '0'])('accepts %p', (v) => {
    expect(timelineRetentionError(v)).toBe('');
  });

  it.each(['garbage', '400', '-5d'])('refuses %p', (v) => {
    expect(timelineRetentionError(v)).not.toBe('');
  });
});

describe('flappingChangesError', () => {
  it.each(['', ' ', '2', '6', ' 12 '])('accepts %p', (v) => {
    expect(flappingChangesError(v)).toBe('');
  });

  it.each(['0', '1', '-6', '1.5', 'six', '6x'])('refuses %p', (v) => {
    expect(flappingChangesError(v)).not.toBe('');
  });

  it('reads a provisioned number or text into the draft', () => {
    expect(connectionsDraft({ flappingChanges: 8 }).flappingChanges).toBe('8');
    expect(connectionsDraft({ flappingChanges: '8' }).flappingChanges).toBe('8');
  });
});

describe('reopenWithinError', () => {
  test.each(['', ' ', '0', '10', '1440'])('accepts %j', (v) => {
    expect(reopenWithinError(v)).toBe('');
  });
  test.each(['1441', '-1', '2.5', 'x', '10m'])('refuses %j', (v) => {
    expect(reopenWithinError(v)).not.toBe('');
  });
});
