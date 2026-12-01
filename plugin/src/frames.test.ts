import { type DataFrame, FieldType } from '@grafana/data';

import { column, columns, custom, hasColumn, strings } from './frames';

const frame = {
  length: 3,
  fields: [
    { name: 'Entity', type: FieldType.string, config: {}, values: ['a', null, 'c'] },
    { name: 'Fired', type: FieldType.number, config: {}, values: [1, 'x', null] },
  ],
  meta: { custom: { row: 'daily' } },
} as unknown as DataFrame;

describe('frames', () => {
  it('reads a column by name, empty when it is missing', () => {
    expect(column(frame, 'Entity')).toEqual(['a', null, 'c']);
    expect(column(frame, 'Nope')).toEqual([]);
    expect(column(undefined, 'Entity')).toEqual([]);
  });

  it('says whether a column exists', () => {
    expect(hasColumn(frame, 'Fired')).toBe(true);
    expect(hasColumn(frame, 'Nope')).toBe(false);
    expect(hasColumn(undefined, 'Fired')).toBe(false);
  });

  it('reads several columns in order', () => {
    expect(columns(frame, 'Fired', 'Nope', 'Entity')).toEqual([[1, 'x', null], [], ['a', null, 'c']]);
  });

  it('reads a column as strings', () => {
    expect(strings(frame, 'Entity')).toEqual(['a', '', 'c']);
  });

  it('reads meta.custom, empty without it', () => {
    expect(custom(frame)).toEqual({ row: 'daily' });
    expect(custom({ fields: [], length: 0 } as DataFrame)).toEqual({});
    expect(custom(undefined)).toEqual({});
  });
});
