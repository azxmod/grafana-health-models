/**
 * How a child's impact shows on the link from the child to its parent: Standard is the link as it is, Limited is
 * dashed (long dashes, unlike the short ones of a link that crosses a model) with a "Limited" label near the child,
 * Suppressed is the same, faded, with a "Suppressed" label. The alert image (graphdraw/impact.go) has the same numbers.
 */

export type ReducedImpact = 'Limited' | 'Suppressed';

/** Limited and Suppressed: the entity counts less, or not at all, in its parents' state. */
export const reducedImpact = (impact?: string): ReducedImpact | undefined =>
  impact === 'Limited' || impact === 'Suppressed' ? impact : undefined;

/** The dashes of a Limited or Suppressed link: 12 on, 5 off. */
export const IMPACT_DASH = [12, 5];

/** A Suppressed link is this much of its opacity. */
export const SUPPRESSED_FACTOR = 0.45;

/** The label's size, and the room it takes beside the child's card (the link's last stretch must be this long). */
export const LABEL_SIZE = 10;
const LABEL_ROOM = 18;

/**
 * Where the impact's label goes: right of the link's last stretch, just before the child's card. Nothing when that
 * stretch is not a vertical one long enough, so the label never reaches a card (the line style stays).
 */
export function impactLabelAt(points: Array<[number, number]>): { x: number; y: number } | undefined {
  if (points.length < 2) {
    return undefined;
  }
  const [x, y] = points[points.length - 1];
  const [px, py] = points[points.length - 2];
  if (Math.abs(px - x) > 0.5 || Math.abs(y - py) < LABEL_ROOM) {
    return undefined;
  }
  // The stretch comes from above (the parent is above the child) or from below: the label stays on the stretch
  return { x: x + 4, y: py < y ? y - 5 : y + LABEL_SIZE + 3 };
}
