import { descendants, homeNodes } from './focus';
import { BADGE_H, CARD_H, CARD_W } from './components/NodeCard';
import { FIT, MAX_ZOOM, MIN_ZOOM, View } from './panzoom';
import { rootOf } from './root';

/**
 * Where the graph's view goes: pure functions of the layout, the panel and the host, no state. The camera
 * (`useCamera`) calls them to find the view at home, the view of a pick and the view Fit shows; every one of them is
 * `fitBox` on a box of cards.
 */

export interface Box {
  x: number;
  y: number;
  width: number;
  height: number;
}

/** Room above the top row for alert badges, which sit on the card's top-right corner. */
export const PAD = 12;
/** The room an outline takes round its cards, so a row's outline is whole in the fitted view too. */
export const FRAME_PAD = 24;
/** Space around the focused part when the view fits it (graph units). */
export const FOCUS_MARGIN = 24;
/** Screen pixels the top of a focused view keeps free for the panel's toolbar. */
export const TOOLBAR_ROOM = 44;
/** Screen pixels the fitted view keeps free at each side of the model page's graph. */
export const SIDE_ROOM = 24;
/** Screen pixels the bottom of the model page's graph keeps free for its legend and note. */
export const LEGEND_ROOM = 28;
/** The on-screen size (1 = natural) a dashboard (or drawer) pick brings the cards to at least: the app drawer's graph on a wide model. */
export const PICK_SCALE = 0.7;
/**
 * The smallest on-screen size (1 = natural) the opening view draws the cards at. A graph that would fit the panel only
 * below it opens at this size around its root instead (the rest is panned to); Fit shows the whole graph at any size.
 * For the dashboard's graph and its quick-look drawer (the library panel); the model page's draws its context and opens whole.
 */
export const READABLE_SCALE = 0.6;

/**
 * The view that fits `box` (graph coordinates) into `area` (viewBox coordinates), centered, with `margin` around it,
 * the scale between `minK` and `maxK`.
 */
export function fitBox(box: Box, area: Box, opts: { margin?: number; minK?: number; maxK?: number } = {}): View {
  const { margin = 0, minK = 1, maxK = MAX_ZOOM } = opts;
  const k = Math.max(
    minK,
    Math.min(maxK, area.width / (box.width + 2 * margin), area.height / (box.height + 2 * margin))
  );
  return {
    k,
    x: area.x + area.width / 2 - k * (box.x + box.width / 2),
    y: area.y + area.height / 2 - k * (box.y + box.height / 2),
  };
}

/** The view that shows the whole box in the area, never enlarged (scale at most 1), centered: what a natural size graph opens on and Fit returns to. */
export const fitWhole = (box: Box, area: Box): View => fitBox(box, area, { minK: MIN_ZOOM, maxK: 1 });

interface Placed {
  id: string;
  x: number;
  y: number;
  modelId?: string;
}

/** The box round the cards, their alert badges included. */
const cardsBox = (nodes: Placed[]): Box => {
  const x0 = Math.min(...nodes.map((n) => n.x - CARD_W / 2));
  const x1 = Math.max(...nodes.map((n) => n.x + CARD_W / 2));
  const y0 = Math.min(...nodes.map((n) => n.y - CARD_H / 2 - BADGE_H / 2));
  const y1 = Math.max(...nodes.map((n) => n.y + CARD_H / 2));
  return { x: x0, y: y0, width: x1 - x0, height: y1 - y0 };
};

/** The graph's box: its size and the padding round it. */
export const graphBoxOf = (layout: { width: number; height: number }): Box => ({
  x: -PAD,
  y: -PAD,
  width: layout.width + 2 * PAD,
  height: layout.height + 2 * PAD,
});

/** Screen pixels the dashboard's fitted graph keeps free at the bottom edge. */
export const EDGE_ROOM = 12;

/**
 * The box a dashboard panel fits when no zoom is set: the graph's box and every outline,
 * padded by the margins the model page keeps (SIDE_ROOM at the sides, TOOLBAR_ROOM above for the zoom toolbar, EDGE_ROOM
 * below). The margins are screen pixels, so they are turned into graph units at the scale the fit will have
 * (`fitMax` at most), which is found first without them. `graphViewBox` then fits this box.
 */
export function dashboardBox(
  graphBox: Box,
  outlines: Array<{ polygon: Array<[number, number]> }>,
  panel: { width: number; height: number },
  fitMax: number
): Box {
  let x0 = graphBox.x;
  let y0 = graphBox.y;
  let x1 = graphBox.x + graphBox.width;
  let y1 = graphBox.y + graphBox.height;
  for (const o of outlines) {
    for (const [x, y] of o.polygon) {
      x0 = Math.min(x0, x);
      y0 = Math.min(y0, y);
      x1 = Math.max(x1, x);
      y1 = Math.max(y1, y);
    }
  }
  const strip = { top: TOOLBAR_ROOM, bottom: EDGE_ROOM, side: SIDE_ROOM };
  const w = x1 - x0;
  const h = y1 - y0;
  const k = Math.min(fitMax, (panel.width - 2 * strip.side) / w, (panel.height - strip.top - strip.bottom) / h);
  if (!(k > 0)) {
    return graphBox;
  }
  return {
    x: x0 - strip.side / k,
    y: y0 - strip.top / k,
    width: w + (2 * strip.side) / k,
    height: h + (strip.top + strip.bottom) / k,
  };
}

/**
 * What the fitted view shows. Without context, the whole graph. With context drawn (the model page), every card it
 * shows, the model's own and the one row of context above or below it, whole with their outlines; what lies beyond is
 * left out.
 */
export function ownBox(nodes: Placed[], graphBox: Box, context: boolean): Box {
  if (!context || !nodes.some((n) => !n.modelId)) {
    return graphBox;
  }
  const x0 = Math.min(...nodes.map((n) => n.x - CARD_W / 2)) - FRAME_PAD;
  const x1 = Math.max(...nodes.map((n) => n.x + CARD_W / 2)) + FRAME_PAD;
  const y0 = Math.min(...nodes.map((n) => n.y)) - CARD_H / 2 - BADGE_H / 2;
  const y1 = Math.max(...nodes.map((n) => n.y)) + CARD_H / 2;
  return { x: x0 - PAD, y: y0 - PAD, width: x1 - x0 + 2 * PAD, height: y1 - y0 + 2 * PAD };
}

/** What the views depend on: the layout, the viewBox the panel draws, and how the host wants the view. */
export interface FitParams {
  nodes: Placed[];
  edges: Array<{ source: string; target: string }>;
  /** The viewBox (graph units) and the panel's size (screen pixels). */
  viewBox: Box;
  panel: { width: number; height: number };
  ownBox: Box;
  /** The model page's Graph tab: fitted, at a scale of at most 1. */
  natural: boolean;
  /** The context is drawn: the strips for the toolbar and legend are kept free. */
  context: boolean;
  /** The app's graph picks the entity itself: a pick only pans. */
  appPick: boolean;
  focusZoom?: boolean;
}

/**
 * The view at home: for a pick the focused part (or, on the model page, the whole fit), for none the whole graph.
 * `focused` is the pick's part of the graph (ids), `focusEntity` the pick.
 */
export function homeFor(p: FitParams, focused: Set<string>, focusEntity: string, readable = true): View {
  const view = fittedHome(p, focused, focusEntity);
  // (the model page's graph opened on a pick has the same opening view as one opened on none: the app's pick only pans)
  return readable && (!focusEntity || (p.natural && p.appPick)) ? readableHome(p, view) : view;
}

/**
 * The opening view of a dashboard graph (and its drawer) that fit would draw below READABLE_SCALE: the cards at that scale, the root centered across
 * and, when nothing lies above it, just under the toolbar (else centered down too). A graph that fits readably, has
 * no root, or is drawn with its context (the model page's) keeps `fitted`.
 */
export function readableHome(p: FitParams, fitted: View): View {
  const { viewBox: vb, panel } = p;
  const scale = Math.min(panel.width / vb.width, panel.height / vb.height);
  const root = p.nodes.find((n) => n.id === rootOf(p.nodes, p.edges));
  // (the model page's graph shows the models around this one: it opens on the whole of it, which the context needs)
  if (p.context || !root || !(scale > 0) || fitted.k * scale >= READABLE_SCALE) {
    return fitted;
  }
  const k = READABLE_SCALE / scale;
  // The panel's visible part of the viewBox (it is drawn "meet", centered)
  const visible = { width: panel.width / scale, height: panel.height / scale };
  const top = vb.y + (vb.height - visible.height) / 2;
  const left = vb.x + (vb.width - visible.width) / 2;
  const alone = p.nodes.every((n) => n.y >= root.y);
  const y = alone ? top + (TOOLBAR_ROOM + CARD_H / 2 + BADGE_H) / scale : top + visible.height / 2;
  return { k, x: left + visible.width / 2 - k * root.x, y: y - k * root.y };
}

function fittedHome(p: FitParams, focused: Set<string>, focusEntity: string): View {
  const { viewBox: vb, panel } = p;
  // (the app's pick never zooms to the picked part: the view stays the whole graph's, a pick only pans)
  if (p.natural && (!focusEntity || p.appPick)) {
    // The toolbar (top) and the legend (bottom) sit over empty strips: the fit leaves them room
    const strip = p.context
      ? { top: TOOLBAR_ROOM, bottom: LEGEND_ROOM, side: SIDE_ROOM }
      : { top: 0, bottom: 0, side: 0 };
    return fitWhole(p.ownBox, {
      x: vb.x + strip.side,
      y: vb.y + strip.top,
      width: vb.width - 2 * strip.side,
      height: vb.height - strip.top - strip.bottom,
    });
  }
  const boxed = homeNodes(p.nodes, focused, { focusZoom: p.focusZoom });
  if (!boxed.length) {
    return FIT;
  }
  const box = cardsBox(boxed);
  // Centered across on the selected card: the box reaches as far to the other side
  const picked = boxed.find((n) => n.id === focusEntity);
  if (picked) {
    const reach = Math.max(picked.x - box.x, box.x + box.width - picked.x);
    box.x = picked.x - reach;
    box.width = 2 * reach;
  }
  // Fit into what the panel actually shows: the viewBox is scaled to fit ("meet"), so the panel's other
  // dimension shows more than the viewBox, centered on it
  const scale = Math.min(panel.width / vb.width, panel.height / vb.height);
  const visible = { width: panel.width / scale, height: panel.height / scale };
  // The toolbar sits in the top-right corner: the focused part starts below it
  const reserve = TOOLBAR_ROOM / scale;
  return fitBox(
    box,
    {
      x: vb.x + (vb.width - visible.width) / 2,
      y: vb.y + (vb.height - visible.height) / 2 + reserve,
      width: visible.width,
      height: visible.height - reserve,
    },
    { margin: FOCUS_MARGIN, minK: MIN_ZOOM }
  );
}

/**
 * The view of a pick: centers the picked card at scale `k` (the current scale; a dashboard pick may zoom in first, see
 * `pickScaleOf`). The app's pick centers the card across and, down, the card with its path up to the root and what it
 * depends on when they fit the panel at this scale, else the card with what it depends on, else from the card down.
 */
export function pickTarget(p: FitParams, card: Placed, k: number, focused: Set<string>): View {
  const { viewBox: vb } = p;
  const x = vb.x + vb.width / 2 - k * card.x;
  if (!p.appPick) {
    return { k, x, y: vb.y + vb.height / 2 - k * card.y };
  }
  const room = vb.height - 2 * FOCUS_MARGIN;
  const span = (ids: Set<string>) => {
    const parts = p.nodes.filter((n) => ids.has(n.id) && !n.modelId);
    return [
      Math.min(...parts.map((n) => n.y - CARD_H / 2 - BADGE_H / 2)),
      Math.max(...parts.map((n) => n.y + CARD_H / 2)),
    ];
  };
  const fits = [focused, descendants(card.id, p.edges)].map(span).find(([top, bottom]) => k * (bottom - top) <= room);
  const y0 = card.y - CARD_H / 2 - BADGE_H / 2;
  const y = fits ? vb.y + (vb.height - k * (fits[1] - fits[0])) / 2 - k * fits[0] : vb.y + FOCUS_MARGIN - k * y0;
  return { k, x, y };
}

/** The scale a dashboard pick brings the cards to at least (PICK_SCALE on screen), in view units. */
export const pickScaleOf = (viewBox: Box, panel: { width: number; height: number }): number =>
  PICK_SCALE / Math.min(panel.width / viewBox.width, panel.height / viewBox.height);
