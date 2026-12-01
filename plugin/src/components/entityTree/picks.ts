import { TreeRow } from './tree';

// The tree logic of the targets modal (TargetsModal): what a pick covers, folds and shows, as pure functions.

/** The IDs below an entity in any of its places in the tree (its descendants). */
export function descendantsOf(rows: TreeRow[], id: string): Set<string> {
  const out = new Set<string>();
  for (const r of rows) {
    const path = r.key.split('/');
    const at = path.indexOf(id);
    if (at >= 0 && at < path.length - 1) {
      out.add(r.id);
    }
  }
  return out;
}

/** The entities some pick covers: everything below a picked entity (a shared entity is covered if any of its parents is). */
export function coveredBy(rows: TreeRow[], picked: string[]): Set<string> {
  const out = new Set<string>();
  for (const p of picked) {
    descendantsOf(rows, p).forEach((d) => out.add(d));
  }
  return out;
}

/** Picks an entity: it covers everything below it, so picks below it are dropped (folded into it). */
export function pick(rows: TreeRow[], picked: string[], id: string): string[] {
  const below = descendantsOf(rows, id);
  return [...picked.filter((p) => p !== id && !below.has(p)), id];
}

/** The topmost of the picks: those no other pick covers (a stored window may list an entity and one below it). */
export function topmost(rows: TreeRow[], picked: string[]): string[] {
  const covered = coveredBy(rows, picked);
  return picked.filter((p) => !covered.has(p));
}

/** The rows a search keeps: those that match and the ones above a match (their key is a prefix of the match's). */
export function filterRows(rows: TreeRow[], query: string): TreeRow[] {
  const q = query.trim().toLowerCase();
  if (!q) {
    return rows;
  }
  const hits = rows.filter((r) => r.label.toLowerCase().includes(q));
  return rows.filter((r) => hits.some((h) => h.key === r.key || h.key.startsWith(r.key + '/')));
}
