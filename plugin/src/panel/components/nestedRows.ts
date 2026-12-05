import { DataFrame } from '@grafana/data';

import { Row, toRows } from './historyRows';

/**
 * The rows a timeline row opens into (pure): an entity of another model that the row nests, read as that entity's
 * entityTimeline, without its own entity row (the row itself stands for it): its Signals and Dependencies, one level
 * under the row, each child again openable. A block's keys start with the row's key, so they stay unique.
 */
export function blockRows(frames: DataFrame[], from: number, to: number, row: Row, modelId: string): Row[] {
  const all = toRows(frames, from, to);
  const own = new Set(all.filter((r) => r.kind === 'entity').map((r) => r.key));
  const rows = all.filter((r) => r.kind !== 'entity');
  return rows.map((r) => ({
    ...r,
    key: `${row.key}/${r.key}`,
    depth: row.depth + r.depth,
    parent: r.parent && !own.has(r.parent) ? `${row.key}/${r.parent}` : row.key,
    // Every child opens in the block's model, unless it nests another one
    nest: r.nest ? { ...r.nest, modelId: r.nest.modelId || modelId } : undefined,
  }));
}

/** Whether a row can be opened: a row of the page's own model only when it nests another model. */
export const openable = (r: Row, inBlock: boolean): boolean => !!r.nest && (inBlock || r.nest.modelId !== '');
