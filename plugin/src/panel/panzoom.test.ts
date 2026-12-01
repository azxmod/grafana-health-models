import { FIT, FIT_MAX, MAX_ZOOM, MIN_ZOOM, naturalViewBox, panBy, graphViewBox, zoomAt } from './panzoom';

// A point p is drawn at view.x + p * view.k
const drawn = (v: { x: number; y: number; k: number }, p: { x: number; y: number }) => ({
  x: v.x + p.x * v.k,
  y: v.y + p.y * v.k,
});

describe('pan and zoom', () => {
  it('keeps the point under the cursor in place while zooming', () => {
    const cursor = { x: 300, y: 120 };
    const panned = panBy(FIT, -40, 25);
    // The graph point that is under the cursor before zooming
    const graph = { x: (cursor.x - panned.x) / panned.k, y: (cursor.y - panned.y) / panned.k };
    const zoomed = zoomAt(panned, cursor, 2);
    expect(zoomed.k).toBe(2);
    expect(drawn(zoomed, graph).x).toBeCloseTo(cursor.x);
    expect(drawn(zoomed, graph).y).toBeCloseTo(cursor.y);
  });

  it('limits the zoom', () => {
    expect(zoomAt(FIT, { x: 0, y: 0 }, 100).k).toBe(MAX_ZOOM);
    expect(zoomAt(FIT, { x: 0, y: 0 }, 0.001).k).toBe(MIN_ZOOM);
  });
});

// The scale a viewBox is drawn at in a panel ("meet"), and the viewBox's center
const scaleOf = (vb: { width: number; height: number }, panel: { width: number; height: number }) =>
  Math.min(panel.width / vb.width, panel.height / vb.height);
const center = (b: { x: number; y: number; width: number; height: number }) => ({
  x: b.x + b.width / 2,
  y: b.y + b.height / 2,
});

describe('the graph in its panel', () => {
  const graph = { x: -12, y: -12, width: 1000, height: 300 };

  it('keeps a small graph at its natural size, centered, never enlarged', () => {
    expect(FIT_MAX).toBe(1);
    for (const panel of [
      { width: 1600, height: 600 },
      { width: 1200, height: 600 },
    ]) {
      const vb = graphViewBox(graph, panel, 0);
      expect(scaleOf(vb, panel)).toBeCloseTo(1);
      expect(center(vb)).toEqual(center(graph));
    }
  });

  it('shrinks a big graph to fit the panel', () => {
    const panel = { width: 500, height: 600 };
    const vb = graphViewBox(graph, panel, 0);
    expect(scaleOf(vb, panel)).toBeCloseTo(0.5);
    expect(center(vb)).toEqual(center(graph));
  });

  it('draws a fixed zoom at that scale, centered across, from the top when the graph is taller', () => {
    const panel = { width: 800, height: 200 };
    const vb = graphViewBox(graph, panel, 1);
    expect(scaleOf(vb, panel)).toBeCloseTo(1);
    expect(center(vb).x).toBeCloseTo(center(graph).x);
    expect(vb.y).toBe(graph.y);

    const tall = { width: 800, height: 800 };
    expect(center(graphViewBox(graph, tall, 2))).toEqual(center(graph));
  });
});

describe('the graph at natural size', () => {
  const graph = { x: -12, y: -12, width: 1000, height: 300 };

  it('draws the panel at scale 1 from the graph corner', () => {
    const panel = { width: 500, height: 600 };
    const vb = naturalViewBox(graph, panel);
    expect(vb).toEqual({ x: -12, y: -12, width: 500, height: 600 });
    expect(scaleOf(vb, panel)).toBeCloseTo(1);
  });
});
