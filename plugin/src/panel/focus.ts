import { GraphEdge } from './types';

/**
 * The entities shown at full strength when the graph focuses on one entity: the entity, everything it
 * depends on (its descendants) and the path up to the root (its ancestors). Peer edges (between two
 * commitments) count downwards only: a commitment that uses the focused one isn't on its path to the root.
 * Empty when there's no focus or the entity isn't in the graph.
 */
export function focusSet(focus: string, nodeIds: string[], edges: Array<GraphEdge & { peer?: boolean }>): Set<string> {
  if (!focus || !nodeIds.includes(focus)) {
    return new Set();
  }
  const walk = (start: string, next: (id: string) => string[]) => {
    const seen = new Set([start]);
    const queue = [start];
    while (queue.length) {
      for (const n of next(queue.shift()!)) {
        if (!seen.has(n)) {
          seen.add(n);
          queue.push(n);
        }
      }
    }
    return seen;
  };
  const children = (id: string) => edges.filter((e) => e.source === id).map((e) => e.target);
  const parents = (id: string) => edges.filter((e) => e.target === id && !e.peer).map((e) => e.source);
  return new Set([...walk(focus, children), ...walk(focus, parents)]);
}

/** The entities a card depends on: everything below it. */
export function descendants(start: string, edges: GraphEdge[]): Set<string> {
  const seen = new Set([start]);
  const queue = [start];
  while (queue.length) {
    for (const e of edges) {
      if (e.source === queue[0] && !seen.has(e.target)) {
        seen.add(e.target);
        queue.push(e.target);
      }
    }
    queue.shift();
  }
  return seen;
}

/**
 * The entities the view fits at first (home): the focused part, or none (the whole graph) when focus zoom is off.
 */
export function homeNodes<T extends { id: string }>(
  nodes: T[],
  focused: Set<string>,
  opts: { focusZoom?: boolean }
): T[] {
  return opts.focusZoom === false ? [] : nodes.filter((n) => focused.has(n.id));
}

/**
 * The failing path: every Degraded or Unhealthy entity and the entities above it up to the root. Empty when nothing
 * fails.
 */
export function failingPath(
  nodes: Array<{ id: string; state: string }>,
  edges: Array<GraphEdge & { peer?: boolean }>
): Set<string> {
  const path = new Set<string>();
  const parents = (id: string) => edges.filter((e) => e.target === id && !e.peer).map((e) => e.source);
  const queue = nodes.filter((n) => n.state === 'Degraded' || n.state === 'Unhealthy').map((n) => n.id);
  while (queue.length) {
    const id = queue.shift()!;
    if (!path.has(id)) {
      path.add(id);
      queue.push(...parents(id));
    }
  }
  return path;
}
