import { act, renderHook } from '@testing-library/react';
import { layoutKey, layoutSource, useGraphLayout, withPlaces } from './graphLayout';
import { GraphNode } from './types';

const postResource = jest.fn();
jest.mock('@grafana/runtime', () => ({
  getDataSourceSrv: () => ({ get: async () => ({ postResource }) }),
}));

const node = (id: string, state: GraphNode['state'] = 'Healthy'): GraphNode => ({ id, title: id.toUpperCase(), state });
const reply = {
  width: 180,
  height: 200,
  nodes: [
    { id: 'a', x: 90, y: 32, depth: 0 },
    { id: 'b', x: 90, y: 168, depth: 1 },
  ],
  edges: [
    {
      source: 'a',
      target: 'b',
      points: [[90, 64] as [number, number], [90, 136] as [number, number]],
      path: 'M90,64 L90,136',
    },
  ],
};

describe('layoutKey', () => {
  it('changes with what shapes the layout, not with the rest of an entity', () => {
    const edges = [{ source: 'a', target: 'b' }];
    const key = layoutKey([node('a'), node('b')], edges);
    expect(layoutKey([{ ...node('a'), alerts: 3 }, node('b')], edges)).toBe(key);
    expect(layoutKey([node('a'), node('b', 'Unhealthy')], edges)).not.toBe(key);
    expect(layoutKey([node('a'), node('b')], [])).not.toBe(key);
    // where a card comes from shapes the outlines
    expect(layoutKey([node('a'), { ...node('b'), kind: 'nested', parentKey: 'a' }], edges)).not.toBe(key);
  });
});

describe('the layout request and reply', () => {
  const ref = { type: 'azxmod-healthmodels-datasource', uid: 'hm' };
  const outline = {
    key: 'a|b',
    polygon: [
      [0, 0],
      [10, 0],
      [10, 10],
      [0, 10],
    ] as Array<[number, number]>,
  };

  beforeEach(() => postResource.mockReset());

  it('sends where each card comes from and draws the outlines the reply has', async () => {
    jest.useFakeTimers();
    postResource.mockResolvedValue({ ...reply, outlines: [outline] });
    const nodes = [node('a|b'), { ...node('b'), kind: 'nested' as const, parentKey: 'a|b' }];
    const { result } = renderHook(() => useGraphLayout(ref, nodes, [], undefined, true));
    await act(async () => {});
    expect(postResource).toHaveBeenCalledWith('layout', {
      nodes: [
        { id: 'a|b', title: 'A|B', state: 'Healthy' },
        { id: 'b', title: 'B', state: 'Healthy' },
      ],
      edges: [],
      origins: [
        { id: 'a|b', kind: 'own', parentKey: '' },
        { id: 'b', kind: 'nested', parentKey: 'a|b' },
      ],
      contextRows: true,
    });
    expect(result.current.layout.outlines).toEqual([outline]);
    jest.useRealTimers();
  });

  it('has no outlines or groups when the reply has none', () => {
    expect(withPlaces([node('a')], reply).outlines).toEqual([]);
    expect(withPlaces([node('a')], reply).groups).toEqual([]);
  });

  it('carries the reply groups', () => {
    const group = { key: 'a|b', kind: 'nested' as const, openers: ['a|b'], members: ['b'], depth: 1 };
    expect(withPlaces([node('a')], { ...reply, groups: [group] }).groups).toEqual([group]);
  });
});

describe('withPlaces', () => {
  it('puts the places on the latest entity data and keeps the routed links', () => {
    const layout = withPlaces([{ ...node('a'), alerts: 2 }, node('b')], reply);
    expect(layout.nodes.map((n) => [n.id, n.x, n.y, n.depth, n.alerts])).toEqual([
      ['a', 90, 32, 0, 2],
      ['b', 90, 168, 1, undefined],
    ]);
    expect(layout.edges[0].path).toBe('M90,64 L90,136');
    expect([layout.width, layout.height]).toEqual([180, 200]);
  });

  it('leaves out entities and links the reply has no place for, and links to entities that are gone', () => {
    expect(withPlaces([node('a'), node('c')], reply).nodes.map((n) => n.id)).toEqual(['a']);
    expect(withPlaces([node('a')], reply).edges).toEqual([]);
  });
});

describe('layoutSource', () => {
  it('takes our datasource of a mixed panel, else the first target with one, else none', () => {
    const ours = { type: 'azxmod-healthmodels-datasource', uid: 'hm' };
    const other = { type: 'prometheus', uid: 'prom' };
    expect(layoutSource([{ datasource: other }, { datasource: ours }])).toBe(ours);
    expect(layoutSource([{}, { datasource: other }])).toBe(other);
    expect(layoutSource([{}])).toBeUndefined();
    expect(layoutSource(undefined)).toBeUndefined();
  });
});

describe('useGraphLayout', () => {
  const ref = { type: 'azxmod-healthmodels-datasource', uid: 'hm' };
  const nodes = [node('a'), node('b')];
  const edges = [{ source: 'a', target: 'b' }];

  beforeEach(() => {
    postResource.mockReset();
    jest.useFakeTimers();
  });
  afterEach(() => jest.useRealTimers());

  it('says no datasource is an error, not a wait', () => {
    const { result } = renderHook(() => useGraphLayout(undefined, nodes, edges));
    expect(result.current.pending).toBe(false);
    expect(result.current.error).toMatch(/No datasource/);
  });

  it('asks again after a failure, and then draws', async () => {
    postResource.mockRejectedValueOnce({ status: 502, message: 'bad gateway' }).mockResolvedValue(reply);
    const { result } = renderHook(() => useGraphLayout(ref, nodes, edges));
    await act(async () => {});
    expect(result.current.error).toBe('bad gateway');
    expect(result.current.tooLarge).toBeFalsy();
    await act(async () => {
      jest.advanceTimersByTime(2000);
    });
    expect(postResource).toHaveBeenCalledTimes(2);
    expect(result.current.error).toBeUndefined();
    expect(result.current.layout.nodes).toHaveLength(2);
  });

  it('asks once for a graph whatever the refreshes of its data, and again when it changes or a request failed', async () => {
    postResource.mockResolvedValue(reply);
    const { result, rerender } = renderHook(({ n, refresh }) => useGraphLayout(ref, n, edges, refresh), {
      initialProps: { n: nodes, refresh: 'r1' },
    });
    await act(async () => {});
    expect(postResource).toHaveBeenCalledTimes(1);
    // the same graph, its data renewed (a new array of entities that shapes nothing new)
    rerender({ n: nodes.map((x) => ({ ...x, alerts: 2 })), refresh: 'r2' });
    rerender({ n: nodes, refresh: 'r3' });
    await act(async () => {});
    expect(postResource).toHaveBeenCalledTimes(1);
    expect(result.current.layout.nodes).toHaveLength(2);
    // another graph is asked for
    rerender({ n: [node('a'), node('b', 'Unhealthy')], refresh: 'r4' });
    await act(async () => {});
    expect(postResource).toHaveBeenCalledTimes(2);
    // a failed request is asked again with the next refresh
    postResource.mockRejectedValueOnce({ status: 502, message: 'down' }).mockResolvedValue(reply);
    rerender({ n: [node('a'), node('b', 'Degraded')], refresh: 'r5' });
    await act(async () => {});
    expect(result.current.error).toBe('down');
    rerender({ n: [node('a'), node('b', 'Degraded')], refresh: 'r6' });
    await act(async () => {});
    expect(postResource).toHaveBeenCalledTimes(4);
    expect(result.current.error).toBeUndefined();
  });

  it('does not ask again for a graph that is too large, and says so', async () => {
    postResource.mockRejectedValue({ status: 413, data: { message: 'too large to lay out: 2000 entities' } });
    const { result } = renderHook(() => useGraphLayout(ref, nodes, edges));
    await act(async () => {});
    await act(async () => {
      jest.advanceTimersByTime(60000);
    });
    expect(postResource).toHaveBeenCalledTimes(1);
    expect(result.current.tooLarge).toBe(true);
    expect(result.current.error).toMatch(/too large to lay out/);
  });

  it('keeps the last layout while a changed graph fails', async () => {
    postResource.mockResolvedValueOnce(reply).mockRejectedValue({ status: 502, message: 'down' });
    const { result, rerender } = renderHook(({ n }) => useGraphLayout(ref, n, edges), { initialProps: { n: nodes } });
    await act(async () => {});
    expect(result.current.layout.nodes).toHaveLength(2);
    rerender({ n: [node('a'), node('b', 'Unhealthy')] });
    await act(async () => {});
    expect(result.current.error).toBe('down');
    expect(result.current.layout.nodes).toHaveLength(2);
  });
});
