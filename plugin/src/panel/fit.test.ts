import { CARD_H, CARD_W } from './components/NodeCard';
import {
  fitBox,
  fitWhole,
  dashboardBox,
  EDGE_ROOM,
  FitParams,
  graphBoxOf,
  homeFor,
  ownBox,
  PAD,
  pickScaleOf,
  pickTarget,
  PICK_SCALE,
  READABLE_SCALE,
  SIDE_ROOM,
  TOOLBAR_ROOM,
} from './fit';
import { FIT, graphViewBox, MAX_ZOOM, MIN_ZOOM, naturalViewBox } from './panzoom';

// A point p is drawn at view.x + p * view.k
const drawn = (v: { x: number; y: number; k: number }, p: { x: number; y: number }) => ({
  x: v.x + p.x * v.k,
  y: v.y + p.y * v.k,
});

describe('fitBox', () => {
  const area = { x: 0, y: 0, width: 1000, height: 500 };

  it('fits a box into the area, centered', () => {
    const v = fitBox({ x: 100, y: 100, width: 200, height: 125 }, area, { margin: 0 });
    expect(v.k).toBeCloseTo(4); // the height limits it: 500 / 125
    expect(drawn(v, { x: 200, y: 162.5 }).x).toBeCloseTo(500);
    expect(drawn(v, { x: 200, y: 162.5 }).y).toBeCloseTo(250);
  });

  it('never goes below minK nor above maxK', () => {
    expect(fitBox({ x: 0, y: 0, width: 2000, height: 2000 }, area).k).toBe(1);
    expect(fitBox({ x: 0, y: 0, width: 2000, height: 2000 }, area, { minK: MIN_ZOOM }).k).toBe(0.25);
    expect(fitBox({ x: 0, y: 0, width: 1, height: 1 }, area).k).toBe(MAX_ZOOM);
  });

  it('leaves the margin free', () => {
    expect(fitBox({ x: 0, y: 0, width: 400, height: 100 }, area, { margin: 50 }).k).toBeCloseTo(2);
  });
});

describe('fitWhole', () => {
  it('centers a graph smaller than the view across and down, at scale 1', () => {
    const v = fitWhole({ x: 0, y: 0, width: 100, height: 100 }, { x: 0, y: 0, width: 400, height: 300 });
    expect(v.k).toBe(1);
    expect(v.x).toBeCloseTo(150);
    expect(v.y).toBeCloseTo(100);
  });

  it('scales a larger graph down into the view and centers the other axis', () => {
    const v = fitWhole({ x: 0, y: 0, width: 400, height: 100 }, { x: 0, y: 0, width: 200, height: 200 });
    expect(v.k).toBeCloseTo(0.5);
    expect(v.y).toBeCloseTo(75);
  });

  it('fits the whole graph of a natural size panel, never enlarged', () => {
    const graph = { x: -12, y: -12, width: 1000, height: 300 };
    expect(fitWhole(graph, naturalViewBox(graph, { width: 500, height: 600 })).k).toBeCloseTo(0.5);
    expect(fitWhole(graph, naturalViewBox(graph, { width: 2000, height: 2000 })).k).toBe(1);
  });
});

// A root over two rows of children, and one card of another model below
const nodes = [
  { id: 'root', x: 400, y: 32 },
  { id: 'a', x: 200, y: 180 },
  { id: 'b', x: 600, y: 180 },
  { id: 'n', x: 400, y: 330, modelId: 'other' },
];
const edges = [
  { source: 'root', target: 'a' },
  { source: 'root', target: 'b' },
];

const params = (over: Partial<FitParams> = {}): FitParams => {
  const layout = { width: 800, height: 400 };
  const panel = { width: 600, height: 500 };
  const graphBox = graphBoxOf(layout);
  return {
    nodes,
    edges,
    viewBox: naturalViewBox(graphBox, panel),
    panel,
    ownBox: ownBox(nodes, graphBox, false),
    natural: true,
    context: false,
    appPick: false,
    ...over,
  };
};

describe('ownBox', () => {
  const graphBox = graphBoxOf({ width: 800, height: 400 });

  it('is the whole graph without context', () => {
    expect(ownBox(nodes, graphBox, false)).toBe(graphBox);
  });

  it('holds every card, whole, with the context', () => {
    const box = ownBox(nodes, graphBox, true);
    expect(box.x).toBeLessThan(200 - CARD_W / 2);
    expect(box.x + box.width).toBeGreaterThan(600 + CARD_W / 2);
    expect(box.y).toBeLessThan(32 - CARD_H / 2);
    expect(box.y + box.height).toBeGreaterThan(330 + CARD_H / 2);
    expect(box.x).toBeCloseTo(200 - CARD_W / 2 - 24 - PAD);
  });

  it('is the graph when no card is the model own', () => {
    expect(ownBox([nodes[3]], graphBox, true)).toBe(graphBox);
  });
});

describe('the opening view of a large graph', () => {
  const panel = { width: 600, height: 500 };
  const big = () => {
    const graphBox = graphBoxOf({ width: 4000, height: 3000 });
    return params({ viewBox: naturalViewBox(graphBox, panel), ownBox: graphBox });
  };
  const onScreen = (p: FitParams, k: number) =>
    k * Math.min(p.panel.width / p.viewBox.width, p.panel.height / p.viewBox.height);

  it('opens at the readable scale around the root, centered across, under the toolbar', () => {
    const p = big();
    const v = homeFor(p, new Set(), '');
    expect(onScreen(p, v.k)).toBeCloseTo(READABLE_SCALE);
    const root = drawn(v, { x: 400, y: 32 });
    expect(root.x).toBeCloseTo(p.viewBox.x + p.viewBox.width / 2, 0);
    expect(root.y).toBeGreaterThan(p.viewBox.y);
  });

  it("opens the dashboard's graph and its drawer (not natural, no context) at the readable scale too", () => {
    const graphBox = graphBoxOf({ width: 4000, height: 3000 });
    // Cards across the whole graph: the dashboard's fit is of the cards' own box
    const spread = [...nodes, { id: 'far', x: 3900, y: 2900 }, { id: 'left', x: 0, y: 2900 }];
    const p = params({
      nodes: spread,
      natural: false,
      appPick: false,
      viewBox: graphViewBox(graphBox, panel, 0),
      ownBox: graphBox,
    });
    const v = homeFor(p, new Set(), '');
    expect(onScreen(p, v.k)).toBeCloseTo(READABLE_SCALE);
    expect(onScreen(p, homeFor(p, new Set(), '', false).k)).toBeLessThan(READABLE_SCALE);
  });

  it("keeps the whole graph for the model page's, which draws its context", () => {
    const p = { ...big(), context: true };
    expect(homeFor(p, new Set(), '')).toEqual(homeFor(p, new Set(), '', false));
  });

  it('is still fitted whole by Fit, and a graph that fits readably opens fitted', () => {
    const p = big();
    expect(onScreen(p, homeFor(p, new Set(), '', false).k)).toBeLessThan(READABLE_SCALE);
    const small = params();
    expect(homeFor(small, new Set(), '')).toEqual(homeFor(small, new Set(), '', false));
  });
});

describe('homeFor', () => {
  it('fits the whole graph at a scale of at most 1 for a natural size panel with no pick', () => {
    const p = params();
    const v = homeFor(p, new Set(), '');
    expect(v.k).toBeLessThanOrEqual(1);
    expect(v).toEqual(fitWhole(p.ownBox, p.viewBox));
  });

  it('keeps room for the toolbar and the legend with context', () => {
    const p = params({ context: true });
    const plain = homeFor(params(), new Set(), '');
    const v = homeFor(p, new Set(), '');
    // the top strip (the toolbar) shifts the graph down
    expect(drawn(v, { x: 0, y: p.ownBox.y }).y).toBeGreaterThanOrEqual(TOOLBAR_ROOM);
    expect(plain.k).toBeGreaterThanOrEqual(v.k);
  });

  it('does not zoom to a picked part with the app pick', () => {
    const p = params({ appPick: true });
    expect(homeFor(p, new Set(['root', 'a']), 'a')).toEqual(homeFor(p, new Set(), ''));
  });

  it('fits the focused part on a dashboard, below the toolbar, and the whole graph without focus', () => {
    const p = params({
      natural: false,
      viewBox: { x: -PAD, y: -PAD, width: 824, height: 424 },
      panel: { width: 824, height: 424 },
    });
    expect(homeFor(p, new Set(), '')).toEqual(FIT);
    const v = homeFor(p, new Set(['a']), 'a');
    expect(v.k).toBeGreaterThan(1);
    // the card is centered across
    expect(drawn(v, { x: 200, y: 0 }).x).toBeCloseTo(p.viewBox.x + p.viewBox.width / 2);
    // and no focus zoom keeps the whole graph
    expect(homeFor({ ...p, focusZoom: false }, new Set(['a']), 'a')).toEqual(FIT);
  });
});

describe('pickTarget', () => {
  const card = nodes[1];

  it('centers the card at the scale on a dashboard', () => {
    const p = params({ natural: false });
    const v = pickTarget(p, card, 0.8, new Set());
    expect(v.k).toBe(0.8);
    expect(drawn(v, card).x).toBeCloseTo(p.viewBox.x + p.viewBox.width / 2);
    expect(drawn(v, card).y).toBeCloseTo(p.viewBox.y + p.viewBox.height / 2);
  });

  it('centers the card across and its path down when they fit, for the app pick', () => {
    const p = params({ appPick: true });
    const v = pickTarget(p, card, 0.5, new Set(['root', 'a']));
    expect(drawn(v, card).x).toBeCloseTo(p.viewBox.x + p.viewBox.width / 2);
    // the path (root to a) is centered between the top and bottom of the viewBox
    const top = drawn(v, { x: 0, y: 32 - CARD_H / 2 - 9 }).y;
    const bottom = drawn(v, { x: 0, y: 180 + CARD_H / 2 }).y;
    expect(top - p.viewBox.y).toBeCloseTo(p.viewBox.y + p.viewBox.height - bottom);
  });

  it('starts the card at the top margin when nothing of the path fits', () => {
    const p = params({ appPick: true });
    const v = pickTarget(p, card, 8, new Set(['root', 'a']));
    expect(drawn(v, { x: 0, y: 180 - CARD_H / 2 - 9 }).y).toBeCloseTo(p.viewBox.y + 24);
  });
});

describe('scale of a pick', () => {
  it('brings the cards to PICK_SCALE on screen', () => {
    const vb = { x: 0, y: 0, width: 2000, height: 1000 };
    const k = pickScaleOf(vb, { width: 1000, height: 500 });
    // the viewBox is drawn at 0.5 on screen: view scale k is PICK_SCALE / 0.5
    expect(k).toBeCloseTo(PICK_SCALE / 0.5);
  });
});

describe('dashboardBox', () => {
  // A tall graph with a nested model's frame that reaches below the cards' box
  const graphBox = graphBoxOf({ width: 770, height: 800 });
  const frame = { x: -24, y: 600, width: 818, height: 224 };
  const outlines = [
    {
      polygon: [
        [frame.x, frame.y],
        [frame.x + frame.width, frame.y],
        [frame.x + frame.width, frame.y + frame.height],
        [frame.x, frame.y + frame.height],
      ] as Array<[number, number]>,
    },
  ];

  it('fits a height-bound graph with its frame inside, the margins kept', () => {
    const panel = { width: 1065, height: 658 };
    const vb = graphViewBox(dashboardBox(graphBox, outlines, panel, 1), panel, 0, 1);
    const k = Math.min(panel.width / vb.width, panel.height / vb.height);
    expect(k).toBeLessThan(1);
    const screen = (gx: number, gy: number) => ({
      x: panel.width / 2 + (gx - (vb.x + vb.width / 2)) * k,
      y: panel.height / 2 + (gy - (vb.y + vb.height / 2)) * k,
    });
    expect(screen(0, graphBox.y).y).toBeGreaterThanOrEqual(TOOLBAR_ROOM - 0.5);
    expect(screen(0, frame.y + frame.height).y).toBeLessThanOrEqual(panel.height - EDGE_ROOM + 0.5);
    expect(screen(frame.x, 0).x).toBeGreaterThanOrEqual(SIDE_ROOM - 0.5);
    expect(screen(frame.x + frame.width, 0).x).toBeLessThanOrEqual(panel.width - SIDE_ROOM + 0.5);
  });

  it('keeps a graph that fits at its natural size, centered', () => {
    const small = graphBoxOf({ width: 400, height: 200 });
    const panel = { width: 1000, height: 600 };
    const vb = graphViewBox(dashboardBox(small, [], panel, 1), panel, 0, 1);
    expect(Math.min(panel.width / vb.width, panel.height / vb.height)).toBe(1);
  });

  it('fits a width-bound graph between the side margins', () => {
    const wide = graphBoxOf({ width: 3800, height: 400 });
    const panel = { width: 1000, height: 800 };
    const vb = graphViewBox(dashboardBox(wide, [], panel, 1), panel, 0, 1);
    expect(panel.width / vb.width).toBeCloseTo((panel.width - 2 * SIDE_ROOM) / wide.width, 3);
  });
});
