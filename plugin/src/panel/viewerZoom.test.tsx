import { act, renderHook, waitFor } from '@testing-library/react';

import { cameraReducer, CameraState, clampView } from './camera';
import { FitParams, graphBoxOf, homeFor, ownBox } from './fit';
import { Layout } from './graphLayout';
import { naturalViewBox } from './panzoom';
import { useCamera } from './useCamera';

// The zoom the viewer set stays through picks and refreshes; Fit and another model end it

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
const none = new Set<string>();

const camera = () =>
  renderHook((props: Partial<Parameters<typeof useCamera>[0]>) =>
    useCamera({ layout, fit, focused: none, focusEntity: '', sizeKey: 's', modelKey: 'm1', pickZoom: false, ...props })
  );

const zoomed = async () => {
  const hook = camera();
  const fitted = hook.result.current.view;
  act(() => hook.result.current.zoomButton(2));
  await waitFor(() => expect(hook.result.current.tween).toBe(1));
  await waitFor(() => expect(hook.result.current.rest).toBe(true));
  return { ...hook, fitted };
};
const pick = async (hook: Awaited<ReturnType<typeof zoomed>>, entity: string) => {
  act(() => hook.result.current.markPicked(entity || undefined));
  hook.rerender({ focusEntity: entity, focused: entity ? new Set([entity]) : none });
  await waitFor(() => expect(hook.result.current.tween).toBe(1));
  await waitFor(() => expect(hook.result.current.rest).toBe(true));
};

describe('the viewer set the zoom', () => {
  it('is known to the camera, and a pick keeps the scale and pans to a card out of view', async () => {
    const hook = await zoomed();
    const { result } = hook;
    const k = result.current.view.k;
    expect(result.current.userSet).toBe(true);
    await pick(hook, 'e4');
    expect(result.current.view.k).toBeCloseTo(k);
    const x = result.current.view.x + result.current.view.k * 2800;
    expect(x).toBeGreaterThan(0);
    expect(x).toBeLessThan(panel.width);
  });

  const screenX = (v: { x: number; k: number }, cardX: number) => v.x + v.k * cardX;

  it('a pick centers a card that is already in view, after the viewer moved the view', async () => {
    const hook = await zoomed();
    const { result } = hook;
    // e2 (x 1500) is in the view the zoom left, but not at its center
    await pick(hook, 'e2');
    act(() => result.current.zoomButton(1.25));
    await waitFor(() => expect(result.current.rest).toBe(true));
    await pick(hook, 'e1');
    expect(Math.abs(screenX(result.current.view, 850) - panel.width / 2)).toBeLessThan(15);
  });

  it('the picked card again centers it again', async () => {
    const hook = await zoomed();
    const { result } = hook;
    await pick(hook, 'e3');
    act(() => result.current.zoomButton(0.5));
    await waitFor(() => expect(result.current.tween).toBe(1));
    const k = result.current.view.k;
    act(() => result.current.markPicked('e3'));
    await waitFor(() => expect(result.current.tween).toBe(1));
    await waitFor(() => expect(result.current.rest).toBe(true));
    expect(Math.abs(screenX(result.current.view, 2150) - panel.width / 2)).toBeLessThan(15);
    expect(result.current.view.k).toBeCloseTo(k);
    expect(result.current.userSet).toBe(true);
  });

  it('going back to All keeps the scale; a new layout of the same model keeps the view', async () => {
    const hook = await zoomed();
    const { result, rerender } = hook;
    const k = result.current.view.k;
    await pick(hook, 'e4');
    await pick(hook, '');
    expect(result.current.view.k).toBeCloseTo(k);
    const at = result.current.view;
    rerender({ layout: { ...layout, nodes: [...nodes] } as Layout });
    expect(result.current.view).toEqual(at);
    expect(result.current.userSet).toBe(true);
  });

  it('another model starts at its fitted view', async () => {
    const hook = await zoomed();
    await pick(hook, 'e4');
    hook.rerender({ modelKey: 'm2', focusEntity: '', focused: none });
    await waitFor(() => expect(hook.result.current.view).toEqual(hook.fitted));
    expect(hook.result.current.userSet).toBe(false);
  });

  it('Fit hands the view back to the automatic one', async () => {
    const hook = await zoomed();
    const { result } = hook;
    act(() => result.current.fitWhole());
    await waitFor(() => expect(result.current.tween).toBe(1));
    expect(result.current.userSet).toBe(false);
    // Fit shows the whole graph, which this large one opens below (its opening view is the readable one)
    expect(result.current.view).toEqual(homeFor(fit, none, '', false));
  });
});

describe('clampView', () => {
  const vb = { x: 0, y: 0, width: 700, height: 400 };
  it('moves a view that lost the graph back until part of it shows', () => {
    const graph = { x: 0, y: 0, width: 1000, height: 400 };
    expect(clampView({ k: 1, x: -5000, y: 0 }, vb, graph).x + 1000).toBeCloseTo(48);
    const fine = { k: 1, x: -200, y: 0 };
    expect(clampView(fine, vb, graph)).toBe(fine);
  });
});

describe('cameraReducer: the zoom of the viewer', () => {
  const view = { x: 0, y: 0, k: 1 };
  const manual = { key: 'a|s', size: 's', view };
  const base: CameraState = {
    manual,
    settled: { view, focused: none, focusEntity: '' },
    seenFocus: '',
    moveSeq: 0,
    picked: false,
    userSet: false,
    model: 'm',
  };
  it('a pan, a wheel or a button sets it; Fit clears it; the same model keeps it, another clears it', () => {
    const set = cameraReducer(base, { type: 'set', manual });
    expect(set.userSet).toBe(true);
    expect(cameraReducer(base, { type: 'ease', from: view, manual }).userSet).toBe(true);
    expect(cameraReducer(set, { type: 'ease', from: view, manual, reset: true }).userSet).toBe(false);
    expect(cameraReducer(set, { type: 'sync', focus: 'x', model: 'm' }).userSet).toBe(true);
    expect(cameraReducer(set, { type: 'sync', focus: '', model: 'n' }).userSet).toBe(false);
  });
});
