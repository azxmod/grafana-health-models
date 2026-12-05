import { FieldType, toDataFrame } from '@grafana/data';

import { queryDatasource } from '../../backend';
import { warmLayout } from '../../panel/graphLayout';
import {
  BACK_KEEP_MS,
  firstRowBelow,
  graphQuery,
  readGraph,
  rememberForBack,
  warmedValue,
  warmGraph,
} from './graphData';

jest.mock('../../backend', () => ({ queryDatasource: jest.fn() }));
jest.mock('../../panel/graphLayout', () => ({ warmLayout: jest.fn().mockResolvedValue(undefined) }));

// The cards that are not listed as nested or parent are the model's own (a name may hold a `|`)
const nodes = (ids: string[], nested: string[] = [], parent: string[] = []) =>
  toDataFrame({
    name: 'nodes',
    fields: [
      { name: 'id', type: FieldType.string, values: ids },
      {
        name: 'kind',
        type: FieldType.string,
        values: ids.map((id) => (nested.includes(id) ? 'nested' : parent.includes(id) ? 'parent' : 'own')),
      },
    ],
  });
const edges = (pairs: Array<[string, string]>) =>
  toDataFrame({
    name: 'edges',
    fields: [
      { name: 'id', type: FieldType.string, values: pairs.map(([a, b]) => `${a}-${b}`) },
      { name: 'source', type: FieldType.string, values: pairs.map(([a]) => a) },
      { name: 'target', type: FieldType.string, values: pairs.map(([, b]) => b) },
    ],
  });
const ids = (f: ReturnType<typeof nodes>) => f.fields.find((x) => x.name === 'id')!.values.map(String);

describe('firstRowBelow', () => {
  it('keeps the model and the nested cards that hang directly from it, and drops what is deeper', () => {
    const out = firstRowBelow([
      nodes(['root', 'web', 'web|a', 'web|b'], ['web|a', 'web|b']),
      edges([
        ['root', 'web'],
        ['web', 'web|a'],
        ['web|a', 'web|b'],
      ]),
    ]);
    expect(ids(out[0])).toEqual(['root', 'web', 'web|a']);
    expect(out[1].length).toBe(2);
  });

  it("never reads an id: an entity whose name has a bar is the model's own", () => {
    const out = firstRowBelow([
      nodes(['root', 'a|b', 'a|b|c', 'a|b|c|d'], ['a|b|c', 'a|b|c|d']),
      edges([
        ['root', 'a|b'],
        ['a|b', 'a|b|c'],
        ['a|b|c', 'a|b|c|d'],
      ]),
    ]);
    expect(ids(out[0])).toEqual(['root', 'a|b', 'a|b|c']);
  });

  it('keeps the models above, with their links to the model', () => {
    const out = firstRowBelow([
      nodes(['root', '~up|m|x'], [], ['~up|m|x']),
      edges([
        ['root', 'root'],
        ['~up|m|x', 'root'],
      ]),
    ]);
    expect(ids(out[0])).toEqual(['root', '~up|m|x']);
    expect(out[1].length).toBe(2);
  });
});

describe('graphQuery', () => {
  it('opens the nested models one level and adds the models above with the context, nothing without it', () => {
    expect(graphQuery('custom/a', true)).toEqual({
      queryType: 'graph',
      modelId: 'custom/a',
      expandNested: 'all',
      nestingDepth: '1',
      parents: true,
    });
    expect(graphQuery('custom/a', false)).toEqual({ queryType: 'graph', modelId: 'custom/a' });
  });
});

describe('the warm cache', () => {
  const graph = [nodes(['root']), edges([])];
  const query = queryDatasource as jest.Mock;

  beforeEach(() => {
    jest.useFakeTimers();
    query.mockReset();
    (warmLayout as jest.Mock).mockClear();
  });
  afterEach(() => jest.useRealTimers());

  it('reads the graph and its layout ahead, and gives the read to the page once', async () => {
    query.mockResolvedValue(graph);
    await warmGraph('ds', 'custom/next');
    expect(query).toHaveBeenCalledTimes(1);
    expect(query.mock.calls[0][1]).toEqual(graphQuery('custom/next', true));
    expect(warmLayout).toHaveBeenCalledTimes(1);
    expect(warmedValue('ds', 'custom/next')).toBe(graph);
    // the page's read is the warmed one, and only once
    await expect(readGraph('ds', 'custom/next', true)).resolves.toBe(graph);
    await readGraph('ds', 'custom/next', true);
    expect(query).toHaveBeenCalledTimes(2);
  });

  it('leaves the warmed read for a page that wants the context', async () => {
    query.mockResolvedValue(graph);
    await warmGraph('ds', 'custom/next');
    await readGraph('ds', 'custom/next', false);
    expect(query).toHaveBeenCalledTimes(2);
    await readGraph('ds', 'custom/next', true);
    expect(query).toHaveBeenCalledTimes(2);
  });

  it('forgets a read nobody used within ten seconds', async () => {
    query.mockResolvedValue(graph);
    await warmGraph('ds', 'custom/old');
    jest.advanceTimersByTime(10001);
    expect(warmedValue('ds', 'custom/old')).toBeUndefined();
  });

  it('keeps the page left for Back for 30 s, and a newer keep is not cut short by an older timer', async () => {
    rememberForBack('ds', 'custom/was', graph);
    expect(warmedValue('ds', 'custom/was')).toBe(graph);
    expect(warmLayout).toHaveBeenCalledWith({ uid: 'ds' }, expect.anything(), expect.anything(), BACK_KEEP_MS, true);
    jest.advanceTimersByTime(20000);
    rememberForBack('ds', 'custom/was', graph);
    jest.advanceTimersByTime(20000);
    expect(warmedValue('ds', 'custom/was')).toBe(graph);
    jest.advanceTimersByTime(10001);
    expect(warmedValue('ds', 'custom/was')).toBeUndefined();
  });
});
