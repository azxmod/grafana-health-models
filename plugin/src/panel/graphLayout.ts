import { useEffect, useMemo, useRef, useState } from 'react';
import { DataSourceRef } from '@grafana/data';
import { getDataSourceSrv } from '@grafana/runtime';
import { LayoutGroup } from './groups';
import { GraphEdge, GraphNode } from './types';

/**
 * The graph's layout comes from the backend (the datasource's `layout` resource, `pkg/engine/healthmodels/graphlayout`: the same
 * code draws the alert cards' images). The panel sends the graph's entities and links, gets the cards' places, the
 * links' routes and their SVG paths (with the hops over crossings) and the graph's size, and draws from them. It asks
 * again only when the graph changes (entities, titles, states, links); a resize, a focus, pan or zoom never does, nor a
 * refresh of the panel's data that left the graph as it was.
 */

export interface PositionedNode extends GraphNode {
  x: number;
  y: number;
  depth: number;
}

export interface RoutedEdge extends GraphEdge {
  /** Orthogonal polyline from the source card to the target card. */
  points: Array<[number, number]>;
  /** Both ends on the same row: across the gap between neighbors, else around. */
  peer?: boolean;
  /** The SVG path of the link: the polyline with an arc over each crossing. */
  path: string;
}

/** The line round the cards of one group: its polygon, the corners of the one closed outline, clockwise. The group, by the same key, says which cards are inside it. */
export interface Outline {
  /** The key of its group: the id of the card that opened the nested model; '' is the model's own outline. */
  key: string;
  polygon: Array<[number, number]>;
}

export interface Layout {
  nodes: PositionedNode[];
  edges: RoutedEdge[];
  /** The outlines of the models, outermost first (the backend draws them: pkg/engine/healthmodels/graphlayout). */
  outlines: Outline[];
  /** The groups of cards the outlines are round (the model's own, each nested model, the models above), each outline's by its key. */
  groups: LayoutGroup[];
  width: number;
  height: number;
}

export const EMPTY_LAYOUT: Layout = { nodes: [], edges: [], outlines: [], groups: [], width: 0, height: 0 };

interface Reply {
  width: number;
  height: number;
  nodes: Array<{ id: string; x: number; y: number; depth: number }>;
  edges: RoutedEdge[];
  outlines?: Outline[];
  groups?: LayoutGroup[];
}

/** What the layout resource takes: the entities and links, and where each card comes from (the outlines are drawn from it). */
const requestOf = (nodes: GraphNode[], edges: GraphEdge[], contextRows: boolean) => ({
  nodes: nodes.map((n) => ({ id: n.id, title: n.title, state: n.state })),
  edges: edges.map((e) => ({ source: e.source, target: e.target })),
  origins: nodes.map((n) => ({ id: n.id, kind: n.kind ?? 'own', parentKey: n.parentKey ?? '' })),
  contextRows,
});

/** What shapes the layout: the entities' IDs, titles and states and the links. */
export function layoutKey(nodes: GraphNode[], edges: GraphEdge[], contextRows = false): string {
  return JSON.stringify([
    nodes.map((n) => [n.id, n.title, n.state, n.kind, n.parentKey]),
    edges.map((e) => [e.source, e.target]),
    contextRows,
  ]);
}

/** Puts the reply's places on the entities (their data stays the panel's, always the latest). */
export function withPlaces(nodes: GraphNode[], reply: Reply): Layout {
  const at = new Map(reply.nodes.map((n) => [n.id, n]));
  const placed = nodes.flatMap((n) => {
    const p = at.get(n.id);
    return p ? [{ ...n, x: p.x, y: p.y, depth: p.depth }] : [];
  });
  const ids = new Set(placed.map((n) => n.id));
  return {
    nodes: placed,
    edges: reply.edges.filter((e) => ids.has(e.source) && ids.has(e.target)),
    outlines: reply.outlines ?? [],
    groups: reply.groups ?? [],
    width: reply.width,
    height: reply.height,
  };
}

interface Result {
  layout: Layout;
  /** The first layout is still being asked for. */
  pending: boolean;
  /** The last request failed: it is asked again (a graph the layout refuses, 413, is not). */
  error?: string;
  /** The graph is over the size the layout takes (the reason is the error). */
  tooLarge?: boolean;
}

/** Layouts asked for ahead (a model page warms the next one's while the graph fades out), by `layoutKey`. */
const warmReplies = new Map<string, Reply>();

/** Asks for a graph's layout ahead: the hook that draws it has it at its first render. */
export async function warmLayout(
  ref: DataSourceRef,
  nodes: GraphNode[],
  edges: GraphEdge[],
  keepMs = 10000,
  contextRows = false
): Promise<void> {
  if (nodes.length === 0) {
    return;
  }
  const ds = await getDataSourceSrv().get(ref);
  const reply = await (ds as unknown as { postResource: (path: string, body: unknown) => Promise<Reply> }).postResource(
    'layout',
    requestOf(nodes, edges, contextRows)
  );
  const key = layoutKey(nodes, edges, contextRows);
  warmReplies.set(key, reply);
  window.setTimeout(() => warmReplies.delete(key), keepMs);
}

const DATASOURCE_TYPE = 'azxmod-healthmodels-datasource';
const RETRY_FIRST = 2000;
const RETRY_MAX = 30000;

/** Our datasource's target of a panel's request (a mixed panel has others), else the first target's datasource. */
export function layoutSource(
  targets: Array<{ datasource?: DataSourceRef | null }> | undefined
): DataSourceRef | undefined {
  const ours = targets?.find((t) => t.datasource?.type === DATASOURCE_TYPE)?.datasource;
  return ours ?? targets?.find((t) => t.datasource)?.datasource ?? undefined;
}

/**
 * The layout of a graph, from the datasource named by `ref`. While a changed graph's layout is being asked for, the
 * last one stays (its cards that are still in the graph, with their latest data). A request that fails is asked again
 * after 2 s, 4 s, … up to 30 s, and with every refresh of the panel's data (`refresh`: the request's ID); a refresh
 * of a graph whose layout is in asks nothing. No datasource to ask is an error, not a wait.
 */
export function useGraphLayout(
  ref: DataSourceRef | undefined,
  nodes: GraphNode[],
  edges: GraphEdge[],
  refresh?: string,
  contextRows = false
): Result {
  const key = useMemo(() => layoutKey(nodes, edges, contextRows), [nodes, edges, contextRows]);
  const [state, setState] = useState<{ key: string; reply?: Reply; error?: string; tooLarge?: boolean } | undefined>(
    () => {
      const reply = warmReplies.get(key);
      return reply && { key, reply };
    }
  );
  const [retry, setRetry] = useState(0);
  const failures = useRef(0);
  const refKey = ref?.uid ?? '';
  useEffect(() => {
    if (!ref || nodes.length === 0) {
      return;
    }
    // This graph's layout is in (a refresh that changed nothing the layout is made of): the layout is the same
    if (state?.key === key && state.reply && !state.error) {
      return;
    }
    let cancelled = false;
    let timer: ReturnType<typeof setTimeout> | undefined;
    getDataSourceSrv()
      .get(ref)
      .then((ds) =>
        (ds as unknown as { postResource: (path: string, body: unknown) => Promise<Reply> }).postResource(
          'layout',
          requestOf(nodes, edges, contextRows)
        )
      )
      .then((reply) => {
        failures.current = 0;
        !cancelled && setState({ key, reply });
      })
      .catch((e) => {
        if (cancelled) {
          return;
        }
        const tooLarge = e?.status === 413;
        const message = String(e?.data?.message ?? e?.data ?? e?.message ?? e);
        setState((s) => ({ key, reply: tooLarge ? undefined : s?.reply, error: message, tooLarge }));
        if (!tooLarge) {
          const delay = Math.min(RETRY_FIRST * 2 ** failures.current, RETRY_MAX);
          failures.current++;
          timer = setTimeout(() => setRetry((n) => n + 1), delay);
        }
      });
    return () => {
      cancelled = true;
      clearTimeout(timer);
    };
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [key, refKey, refresh, retry]);
  const reply = state?.reply;
  const layout = useMemo(() => (reply ? withPlaces(nodes, reply) : EMPTY_LAYOUT), [reply, nodes]);
  if (nodes.length > 0 && !ref) {
    return { layout, pending: false, error: 'No datasource to lay the graph out' };
  }
  return {
    layout,
    pending: nodes.length > 0 && !reply && !state?.error,
    error: state?.error,
    tooLarge: state?.tooLarge,
  };
}
