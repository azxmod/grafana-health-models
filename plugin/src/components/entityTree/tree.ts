/** One row of the entity tree: an entity at its depth under one of its parents. */
export interface TreeRow {
  id: string;
  label: string;
  depth: number;
  /** The path of IDs from the root, unique per row (a shared entity has a row under each parent). */
  key: string;
}

/**
 * The model's entities as an indented tree, from the graph query's nodes (id, title) and edges (source parent,
 * target child): roots first (entities no edge points at), children sorted by label, a shared entity under each of
 * its parents. Entities no root reaches (a cycle) come last at depth 0, so every entity has a row.
 */
export function entityTree(
  nodes: Array<{ id: string; label: string }>,
  edges: Array<{ source: string; target: string }>
): TreeRow[] {
  const label = new Map(nodes.map((n) => [n.id, n.label]));
  const children = new Map<string, string[]>();
  const hasParent = new Set<string>();
  for (const e of edges) {
    if (!label.has(e.source) || !label.has(e.target)) {
      continue;
    }
    children.set(e.source, [...(children.get(e.source) ?? []), e.target]);
    hasParent.add(e.target);
  }
  const byLabel = (a: string, b: string) => (label.get(a) ?? a).localeCompare(label.get(b) ?? b);
  const rows: TreeRow[] = [];
  const seen = new Set<string>();
  const walk = (id: string, depth: number, path: string[]) => {
    if (path.includes(id)) {
      return;
    }
    seen.add(id);
    const p = [...path, id];
    rows.push({ id, label: label.get(id) ?? id, depth, key: p.join('/') });
    for (const c of [...(children.get(id) ?? [])].sort(byLabel)) {
      walk(c, depth + 1, p);
    }
  };
  nodes
    .map((n) => n.id)
    .filter((id) => !hasParent.has(id))
    .sort(byLabel)
    .forEach((id) => walk(id, 0, []));
  for (const id of nodes.map((n) => n.id).sort(byLabel)) {
    if (!seen.has(id)) {
      walk(id, 0, []);
    }
  }
  return rows;
}

/** Whether the row has children: the next row is deeper. */
export function hasChildren(rows: TreeRow[], i: number): boolean {
  return i + 1 < rows.length && rows[i + 1].depth > rows[i].depth;
}

/** The rows to show: those with no collapsed ancestor (keys are paths, so an ancestor's key prefixes the row's). */
export function visibleRows(rows: TreeRow[], collapsed: Set<string>): TreeRow[] {
  return rows.filter((r) => ![...collapsed].some((k) => r.key.startsWith(k + '/')));
}

/**
 * The rows collapsed when the tree first shows: every parent below the roots, except the ones with a chosen entity
 * under them, so what is owned is in view.
 */
export function initialCollapsed(rows: TreeRow[], chosen: Set<string>): Set<string> {
  const out = new Set<string>();
  rows.forEach((r, i) => {
    if (r.depth === 0 || !hasChildren(rows, i)) {
      return;
    }
    const below = rows.filter((x) => x.key.startsWith(r.key + '/'));
    if (!below.some((x) => chosen.has(x.id))) {
      out.add(r.key);
    }
  });
  return out;
}
