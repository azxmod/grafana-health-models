import {
  azureNamesOf,
  DEFAULT_TENANT,
  multipleTenants,
  NO_NAMES,
  shortKey,
  tenantKeys,
  tenantLabel,
  tenantOptions,
} from './tenants';

const ID = '11111111-2222-3333-4444-555555555555';

describe('shortKey', () => {
  it('cuts an ID to its first block and a long key, and leaves a short key', () => {
    expect(shortKey(ID)).toBe('11111111…');
    expect(shortKey('aws-prod')).toBe('aws-prod');
    expect(shortKey('a'.repeat(40))).toBe(`${'a'.repeat(27)}…`);
  });
});

describe('tenantLabel', () => {
  const names = {
    custom: { 'aws-prod': { name: 'AWS production', rev: 1 }, [ID]: { name: '', rev: 2 } },
    azure: { [ID]: 'Contoso' },
  };
  it('says your name, else Azure’s, else the shortened key; Default is Default', () => {
    expect(tenantLabel('aws-prod', names)).toBe('AWS production');
    expect(tenantLabel(ID, names)).toBe('Contoso');
    expect(tenantLabel(ID.toUpperCase(), names)).toBe('Contoso');
    expect(tenantLabel('other', names)).toBe('other');
    expect(tenantLabel(ID, NO_NAMES)).toBe('');
    expect(tenantLabel(ID.toUpperCase(), NO_NAMES)).toBe('');
    expect(tenantLabel(undefined, NO_NAMES)).toBe('Default');
    expect(tenantLabel(DEFAULT_TENANT, { ...NO_NAMES, custom: { default: { name: 'Shop', rev: 1 } } })).toBe('Shop');
  });
});

describe('the tenants of the models', () => {
  it('counts a model without one in Default, and shows tenants from two up', () => {
    expect(tenantKeys([{ tenant: 'a' }, {}, { tenant: 'a' }, { tenant: 'default' }])).toEqual(['a', 'default']);
    expect(multipleTenants(['default'])).toBe(false);
    expect(multipleTenants(['default', 'default'])).toBe(false);
    expect(multipleTenants(['default', 'aws-prod'])).toBe(true);
  });
  it('lists the options by name with Default last', () => {
    const names = { ...NO_NAMES, custom: { b: { name: 'Alpha', rev: 1 } } };
    expect(tenantOptions(['default', 'z', 'b'], names)).toEqual([
      { value: 'b', label: 'Alpha' },
      { value: 'z', label: 'z' },
      { value: 'default', label: 'Default' },
    ]);
  });
  it('never labels an unnamed tenant ID with the ID', () => {
    expect(tenantOptions([ID, 'default'], NO_NAMES)).toEqual([
      { value: ID, label: 'Unnamed tenant 1' },
      { value: 'default', label: 'Default' },
    ]);
  });
  it('takes Azure’s names from the status rows, by key in lower case', () => {
    expect(
      azureNamesOf([{ tenant: ID.toUpperCase(), tenantName: 'Contoso' }, { tenant: 'x', tenantName: '' }, {}])
    ).toEqual({
      [ID]: 'Contoso',
    });
  });
});
