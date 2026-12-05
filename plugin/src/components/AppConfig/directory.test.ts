import { connectionsDraft, directoryError, directoryJson } from './connections';

const draft = (d: Partial<ReturnType<typeof connectionsDraft>['directory']>) => ({
  ...connectionsDraft({}).directory,
  ...d,
});

describe('directory settings', () => {
  it('saves nothing without a way to sign in', () => {
    expect(directoryJson(draft({ tenantId: 't' }))).toBeUndefined();
    expect(directoryJson(draft({ auth: 'managedIdentity', tenantId: ' t ' }))).toEqual({
      auth: 'managedIdentity',
      tenantId: 't',
      clientId: undefined,
      identityClientId: undefined,
    });
  });

  it('says what each way to sign in needs', () => {
    expect(directoryError(draft({}), false)).toBe('');
    expect(directoryError(draft({ auth: 'managedIdentity' }), false)).toBe('');
    expect(directoryError(draft({ auth: 'federated', tenantId: 't' }), false)).toBe(
      "Needs the app registration's client ID"
    );
    expect(directoryError(draft({ auth: 'secret', tenantId: 't', clientId: 'c' }), false)).toBe(
      'Needs the client secret'
    );
    expect(directoryError(draft({ auth: 'secret', tenantId: 't', clientId: 'c' }), true)).toBe('');
    expect(directoryError(draft({ auth: 'certificate', tenantId: 't', clientId: 'c' }), true, false)).toBe(
      'Needs the certificate'
    );
    expect(directoryError(draft({ auth: 'certificate', tenantId: 't', clientId: 'c' }), false, true)).toBe('');
    expect(directoryError(draft({ auth: 'password' }), false)).toBe('Choose how the plugin signs in');
  });
});
