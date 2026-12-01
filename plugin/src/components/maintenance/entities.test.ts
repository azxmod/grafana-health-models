import { entityOptions, EntityRow } from './entities';

const row = (name: string, title: string, more: Partial<EntityRow> = {}): EntityRow => ({
  name,
  title,
  icon: '',
  parent: '',
  root: false,
  ...more,
});

describe('entityOptions', () => {
  it('leaves out the root and sorts by title, with the resource type icon', () => {
    const options = entityOptions([
      row('shop', 'Shop', { root: true }),
      row('web', 'Web', { icon: 'cloud' }),
      row('api', 'API'),
    ]);
    expect(options.map((o) => o.label)).toEqual(['API', 'Web']);
    expect(options[1]).toMatchObject({ value: 'web', icon: 'cloud' });
    expect(options[0].icon).toBeUndefined();
  });

  it('says what a repeated title is under, and only then', () => {
    const options = entityOptions([
      row('db-web', 'Database', { parent: 'Web' }),
      row('db-api', 'Database', { parent: 'API' }),
      row('web', 'Web', { parent: 'Shop' }),
    ]);
    expect(options.map((o) => [o.value, o.description])).toEqual([
      ['db-api', 'under API'],
      ['db-web', 'under Web'],
      ['web', undefined],
    ]);
  });
});
