import { act, renderHook, waitFor } from '@testing-library/react';

import { cameraReducer, CameraState } from './camera';
import { FitParams, graphBoxOf, homeFor, ownBox } from './fit';
import { Layout } from './graphLayout';
import { naturalViewBox } from './panzoom';
import { useCamera } from './useCamera';

const nodes = [
  { id: 'root', title: 'Root', state: 'Healthy', depth: 0, x: 1500, y: 40 },
  ...[0, 1, 2, 3, 4].map((i) => ({
    id: `e${i}`,
    title: `E${i}`,
    state: 'Healthy',
    depth: 1,
    x: 200 + i * 650,
    y: 300,
  })),
];
const layout = { width: 3000, height: 400, nodes, edges: [] } as unknown as Layout;
const panel = { width: 700, height: 400 };
const graphBox = graphBoxOf(layout);
const fit: FitParams = {
  nodes,
  edges: [],
  viewBox: naturalViewBox(graphBox, panel),
  panel,
  ownBox: ownBox(nodes, graphBox, false),
  natural: true,
  context: false,
  appPick: true,
};
const sizeKey = 'size-1';
const none = new Set<string>();

const camera = (over: Partial<Parameters<typeof useCamera>[0]> = {}) =>
  renderHook((props: Partial<Parameters<typeof useCamera>[0]>) =>
    useCamera({ layout, fit, focused: none, focusEntity: '', sizeKey, pickZoom: false, ...over, ...props })
  );

describe('useCamera', () => {
  it('opens on the fitted view, at rest', () => {
    const { result } = camera();
    expect(result.current.view.k).toBeLessThan(1);
    expect(result.current.tween).toBe(1);
    expect(result.current.moving).toBe(false);
  });

  it('a pick by the viewer eases to the card and rests there; the settled view follows', async () => {
    const { result, rerender } = camera();
    const fitted = result.current.view;
    act(() => result.current.markPicked());
    rerender({ focusEntity: 'e4', focused: new Set(['e4']) });
    // the first frame of the transition is still the old view
    expect(result.current.view).toEqual(fitted);
    await waitFor(() => expect(result.current.tween).toBe(1));
    expect(result.current.view).not.toEqual(fitted);
    await waitFor(() => expect(result.current.settled.focusEntity).toBe('e4'));
    expect(result.current.rest).toBe(true);
  });

  it('a page opened on a pick opens on the fitted view (the pick is in the address)', () => {
    const { result } = camera({ focusEntity: 'e4', focused: new Set(['e4']) });
    // The same opening view as with no pick: the readable one of a large graph
    expect(result.current.view).toEqual(homeFor(fit, none, ''));
  });

  it('Fit eases back to the whole graph and keeps the pick', async () => {
    const { result, rerender } = camera();
    act(() => result.current.markPicked());
    rerender({ focusEntity: 'e4', focused: new Set(['e4']) });
    await waitFor(() => expect(result.current.rest).toBe(true));
    act(() => result.current.fitWhole());
    await waitFor(() => expect(result.current.tween).toBe(1));
    // The whole graph, which this large one opens below (its opening view is the readable one)
    expect(result.current.view).toEqual(homeFor(fit, none, '', false));
  });

  it('a zoom button moves the view with the same ease and the view stays', async () => {
    const { result } = camera();
    const before = result.current.view;
    act(() => result.current.zoomButton(2));
    await waitFor(() => expect(result.current.tween).toBe(1));
    expect(result.current.view.k).toBeCloseTo(before.k * 2);
  });

  it('another model starts at its home at once, whatever the viewer had set', async () => {
    const { result, rerender } = camera({ modelKey: 'm1' });
    const home = result.current.view;
    act(() => result.current.zoomButton(2));
    await waitFor(() => expect(result.current.tween).toBe(1));
    rerender({ modelKey: 'm2', sizeKey: 'size-2' });
    await waitFor(() => expect(result.current.view.k).toBeCloseTo(home.k));
    expect(result.current.moving).toBe(false);
    expect(result.current.userSet).toBe(false);
  });
});

describe('cameraReducer', () => {
  const view = { x: 0, y: 0, k: 1 };
  const base: CameraState = {
    manual: { key: 'a|s', size: 's', view },
    settled: { view, focused: none, focusEntity: '' },
    seenFocus: '',
    moveSeq: 0,
    picked: false,
    userSet: false,
    model: 'm',
  };

  it('an eased move counts and starts from the view drawn', () => {
    const from = { x: 5, y: 5, k: 2 };
    const next = cameraReducer(base, {
      type: 'ease',
      from,
      manual: { key: 'a|s', size: 's', view: { ...view, k: 3 } },
    });
    expect(next.moveSeq).toBe(1);
    expect(next.settled.view).toBe(from);
    expect(next.manual.view.k).toBe(3);
  });
});
