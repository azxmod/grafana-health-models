import type { GraphNode } from './types';

/** At most this many matches are listed. */
export const MAX_MATCHES = 12;

/** A card the search found: the card, and the model it is in when that isn't the graph's own ("" for its own). */
export interface Match {
  node: GraphNode;
  model: string;
}

const norm = (s: string | undefined) => (s ?? '').toLowerCase();

/**
 * The cards whose title, entity name, resource type or model name contain what was typed (case-insensitive, partial,
 * every word of it somewhere), the cards of the model itself and of the nested models opened below it; a model above
 * and a "+N more" card are not entities to pick. Cards whose title starts with the text come first, then the graph's
 * order. Nothing typed: none.
 */
export function findCards(nodes: GraphNode[], query: string): Match[] {
  const words = norm(query).split(/\s+/).filter(Boolean);
  if (words.length === 0) {
    return [];
  }
  const text = norm(query).trim();
  const found: Array<Match & { start: boolean }> = [];
  for (const node of nodes) {
    if (node.kind === 'parent' || !node.name) {
      continue;
    }
    const hay = [node.title, node.name, node.subtitle, node.resourceType, node.model].map(norm).join(' ');
    if (words.every((w) => hay.includes(w))) {
      found.push({ node, model: node.model ?? '', start: norm(node.title).startsWith(text) });
    }
  }
  const ordered = [...found.filter((m) => m.start), ...found.filter((m) => !m.start)];
  return ordered.slice(0, MAX_MATCHES).map(({ node, model }) => ({ node, model }));
}
