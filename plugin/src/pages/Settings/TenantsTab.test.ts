import { tenantRows } from './TenantsTab';

describe('tenantRows', () => {
  const row = (tenant: string, dsUid: string, id: string) => ({ tenant, dsUid, status: { id } });
  it('lists the tenants seen with their models and datasources, Default first, named ones without models kept', () => {
    const rows = [
      row('aws-prod', 'a', 'custom/x'),
      row('default', 'a', 'custom/y'),
      row('default', 'b', 'custom/z'),
      row('default', 'b', ''),
    ];
    const got = tenantRows(
      rows,
      { a: 'First', b: 'Second' },
      { 'aws-prod': { name: 'AWS', rev: 1 }, gone: { name: 'Gone', rev: 1 } },
      {}
    );
    expect(got.map((t) => [t.key, t.models, t.datasources])).toEqual([
      ['default', 2, ['First', 'Second']],
      ['aws-prod', 1, ['First']],
      ['gone', 0, []],
    ]);
  });
});
