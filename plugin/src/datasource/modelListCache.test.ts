import { LoadingState, toDataFrame } from '@grafana/data';

import { readModelListCopy, writeModelListCopy } from './modelListCache';

const order = { datasource: 'ds', defaultModel: 'custom/a', favorites: ['custom/b'] };
const frame = () =>
  toDataFrame({
    fields: [
      { name: 'text', values: ['Alpha', 'Beta'] },
      { name: 'value', values: ['custom/a', 'custom/b'] },
    ],
  });

describe('model list copy', () => {
  beforeEach(() => window.localStorage.clear());

  it('keeps a finished answer for the same order', () => {
    writeModelListCopy(order, { data: [frame()], state: LoadingState.Done });
    const copy = readModelListCopy(order, 'custom/a');
    expect(copy?.data[0].fields[0].values).toEqual(['Alpha', 'Beta']);
    expect(copy?.state).toBe(LoadingState.Done);
  });

  it('has none for another order, and replaces the old one', () => {
    writeModelListCopy(order, { data: [frame()] });
    expect(readModelListCopy({ ...order, defaultModel: 'custom/b' }, 'custom/a')).toBeUndefined();
    writeModelListCopy({ ...order, defaultModel: 'custom/b' }, { data: [frame()] });
    expect(readModelListCopy(order, 'custom/a')).toBeUndefined();
  });

  it('keeps neither an error nor an empty list', () => {
    writeModelListCopy(order, { data: [frame()], error: { message: 'x' } });
    writeModelListCopy(order, { data: [toDataFrame({ fields: [{ name: 'text', values: [] }] })] });
    expect(readModelListCopy(order, 'custom/a')).toBeUndefined();
  });

  it('is used only when it has the model the address asks for', () => {
    writeModelListCopy(order, { data: [frame()] });
    expect(readModelListCopy(order, 'Custom/B')).toBeDefined();
    expect(readModelListCopy(order, 'custom/new')).toBeUndefined();
    expect(readModelListCopy(order, undefined)).toBeUndefined();
  });
});
