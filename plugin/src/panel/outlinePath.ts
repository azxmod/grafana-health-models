/**
 * The outline of a group arrives from the layout as one closed polygon of corner points (the union of its rectangles,
 * snapped to 0.5, clockwise: pkg/engine/healthmodels/graphlayout `Polygon`). This turns it into an SVG path with one
 * corner radius on every corner. The alert image draws the same polygon with the same rule (pkg/engine/notify/graphdraw).
 */

export type Corner = [number, number];

/** The corner radius of every outline, in graph units (graphlayout.CornerRadius). */
export const CORNER_RADIUS = 10;

/** The closed SVG path of a polygon, every corner rounded by `radius` (less where a side is short: a corner takes at most half of each side). Empty for fewer than three corners. */
export function outlinePath(polygon: Corner[], radius: number = CORNER_RADIUS): string {
  const n = polygon.length;
  if (n < 3) {
    return '';
  }
  const parts: string[] = [];
  polygon.forEach(([x, y], i) => {
    const [ax, ay] = polygon[(i + n - 1) % n];
    const [bx, by] = polygon[(i + 1) % n];
    const lenIn = Math.hypot(x - ax, y - ay);
    const lenOut = Math.hypot(bx - x, by - y);
    const r = Math.min(radius, lenIn / 2, lenOut / 2);
    const fromX = x + ((ax - x) / lenIn) * r;
    const fromY = y + ((ay - y) / lenIn) * r;
    const toX = x + ((bx - x) / lenOut) * r;
    const toY = y + ((by - y) / lenOut) * r;
    // A right turn on screen (clockwise) sweeps 1, a left turn 0
    const cross = (x - ax) * (by - y) - (y - ay) * (bx - x);
    parts.push(`${i === 0 ? 'M' : 'L'}${fromX} ${fromY}A${r} ${r} 0 0 ${cross > 0 ? 1 : 0} ${toX} ${toY}`);
  });
  return `${parts.join('')}Z`;
}
