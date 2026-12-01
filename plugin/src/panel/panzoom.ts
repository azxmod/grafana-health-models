/** Pan and zoom of the graph, in the SVG's viewBox coordinates: drawn as translate(x, y) scale(k). */
export interface View {
  x: number;
  y: number;
  k: number;
}

export const FIT: View = { x: 0, y: 0, k: 1 };
export const MIN_ZOOM = 0.2;
export const MAX_ZOOM = 5;
// A graph is never enlarged to fit its panel: the cards keep their natural size, whatever the model, and a small graph
// sits centered. Only a graph bigger than the panel shrinks.
export const FIT_MAX = 1;

interface Box {
  x: number;
  y: number;
  width: number;
  height: number;
}

/**
 * The SVG's viewBox for a graph (its box in graph coordinates) in a panel of the given size, drawn "meet". zoom 0 fits
 * the whole graph into the panel, centered, never larger than FIT_MAX (1: a small graph keeps its natural size). A fixed zoom draws the graph at that scale,
 * centered across, from the top when it's taller than the panel.
 */
export function graphViewBox(
  graph: Box,
  panel: { width: number; height: number },
  zoom: number,
  fitMax = FIT_MAX
): Box {
  const width = zoom > 0 ? panel.width / zoom : Math.max(graph.width, panel.width / fitMax);
  const height = zoom > 0 ? panel.height / zoom : Math.max(graph.height, panel.height / fitMax);
  const y = height < graph.height ? graph.y : graph.y - (height - graph.height) / 2;
  return { x: graph.x - (width - graph.width) / 2, y, width, height };
}

/** Zooms by factor, keeping the point (viewBox coordinates) under the cursor where it is. */
export function zoomAt(view: View, point: { x: number; y: number }, factor: number): View {
  const k = Math.min(MAX_ZOOM, Math.max(MIN_ZOOM, view.k * factor));
  const ratio = k / view.k;
  return { k, x: point.x - (point.x - view.x) * ratio, y: point.y - (point.y - view.y) * ratio };
}

/** Moves the view by a distance in viewBox coordinates. */
export function panBy(view: View, dx: number, dy: number): View {
  return { ...view, x: view.x + dx, y: view.y + dy };
}

/**
 * The viewBox of a panel that draws every card at natural size (the model page's Graph tab): the panel's own size in
 * graph units, from the graph's top left corner; fitWhole then scales the graph into it.
 */
export function naturalViewBox(graph: Box, panel: { width: number; height: number }): Box {
  return { x: graph.x, y: graph.y, width: panel.width, height: panel.height };
}
