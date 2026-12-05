import { dropStale, KeyedRead, upsertRead } from './useModels';

const r = (key: string, over: Partial<KeyedRead> = {}): KeyedRead => ({
  key,
  seq: 0,
  dsUid: key.split('|')[0],
  dsName: 't',
  ...over,
});

describe('the reads kept per source', () => {
  it('replaces a source’s read in place and adds a new one', () => {
    const first = [r('a|azure', { error: 'late' }), r('a|custom')];
    const next = upsertRead(first, r('a|azure', { models: [] }));
    expect(next.map((x) => x.key)).toEqual(['a|azure', 'a|custom']);
    expect(next[0].error).toBeUndefined();
    expect(upsertRead(next, r('b|custom')).map((x) => x.key)).toEqual(['a|azure', 'a|custom', 'b|custom']);
  });

  it('drops the sources a datasource no longer lists, and no other datasource’s', () => {
    const all = [r('a|azure'), r('a|custom'), r('b|custom')];
    expect(dropStale(all, 'a', ['a|custom']).map((x) => x.key)).toEqual(['a|custom', 'b|custom']);
  });
});
