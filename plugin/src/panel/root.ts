/**
 * The model's root: its own card (kind own) that no card of the model points to. The models above point at it too (their
 * cards are of kind parent), which does not make it a child. The one definition of "root": the graph panel and the model
 * page both ask here.
 */
export function rootOf(nodes: Array<{ id: string; kind?: string }>, edges: Array<{ source: string; target: string }>) {
  const own = new Set(nodes.filter((n) => !n.kind || n.kind === 'own').map((n) => n.id));
  return nodes.find((n) => own.has(n.id) && !edges.some((e) => e.target === n.id && own.has(e.source)))?.id;
}
