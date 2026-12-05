import { DataFrame } from '@grafana/data';

import { queryDatasource } from '../../backend';
import { warmLayout } from '../../panel/graphLayout';
import { parseFrames } from '../../panel/data';
import { hasColumn, strings } from '../../frames';

/**
 * What the model page's graph reads, and what it keeps: the graph query (the model, its nested models one level and the
 * models above it, in one answer), the cut of it to one row of nested cards, and the reads of the next model started at
 * a click (warmed) and of the model just left (kept for Back).
 */

/** The same 24 hours as the Overview tab's Commitments box, so a commitment shows the same figure in both. */
export const RANGE = { from: 'now-24h', to: 'now' };

/** The graph with the nested models one level below their nesting entities and the models above (`parents`). */
export const graphQuery = (id: string, context: boolean) =>
  context
    ? { queryType: 'graph', modelId: id, expandNested: 'all', nestingDepth: '1', parents: true }
    : { queryType: 'graph', modelId: id };

/**
 * The graph with the nested models cut to one row below each nesting entity: of the cards of an opened nested model
 * (kind `nested`) only those that hang directly from a card of the model itself stay, what is deeper goes, with the
 * edges that reach it. The models above stay.
 */
export function firstRowBelow(frames: DataFrame[]): DataFrame[] {
  const col = (f: DataFrame, name: string) => strings(f, name);
  const isNodes = (f: DataFrame) => hasColumn(f, 'id') && !hasColumn(f, 'source');
  const nodeFrames = frames.filter(isNodes);
  const ids = nodeFrames.flatMap((f) => col(f, 'id'));
  const kinds = nodeFrames.flatMap((f) => col(f, 'kind'));
  const kindOf = new Map(ids.map((id, i) => [id, kinds[i]]));
  const own = new Set(ids.filter((id) => kindOf.get(id) === 'own'));
  const edges = frames
    .filter((f) => hasColumn(f, 'source'))
    .flatMap((f) => col(f, 'source').map((source, i) => ({ source, target: col(f, 'target')[i] })));
  const keep = new Set(
    ids.filter(
      (id) => own.has(id) || kindOf.get(id) === 'parent' || edges.some((e) => e.target === id && own.has(e.source))
    )
  );
  const rows = (f: DataFrame, ok: (i: number) => boolean): DataFrame => {
    const at = Array.from({ length: f.length }, (_, i) => i).filter(ok);
    return { ...f, length: at.length, fields: f.fields.map((x) => ({ ...x, values: at.map((i) => x.values[i]) })) };
  };
  return frames.map((f) => {
    if (isNodes(f)) {
      const ofRow = col(f, 'id');
      return rows(f, (i) => keep.has(ofRow[i]));
    }
    const source = col(f, 'source');
    const target = col(f, 'target');
    return source.length ? rows(f, (i) => keep.has(source[i]) && keep.has(target[i])) : f;
  });
}

/** The reads of the next model, started when the view begins to leave (warmGraph); each is used once. */
const warmed = new Map<string, Promise<DataFrame[]>>();
/** What the reads gave, once they are in (the first render of the next page starts from it). */
const warmedFrames = new Map<string, DataFrame[]>();
const expiries = new Map<string, number>();
const WARM_KEEP_MS = 10000;
/** The page left is kept this long for Back to start from. */
export const BACK_KEEP_MS = 30000;

const warmKey = (dsUid: string, id: string) => `${dsUid}|${id}`;

/** Keeps a warmed read under `k` for `ms`: an older timer for the same key is cancelled, so it never deletes this one. */
function keep(k: string, promise: Promise<DataFrame[]>, ms: number) {
  window.clearTimeout(expiries.get(k));
  warmed.set(k, promise);
  expiries.set(
    k,
    window.setTimeout(() => {
      warmed.delete(k);
      warmedFrames.delete(k);
      expiries.delete(k);
    }, ms)
  );
}

const layoutOf = (frames: DataFrame[], dsUid: string, ms: number) => {
  const { nodes, edges } = parseFrames(firstRowBelow(frames));
  return warmLayout({ uid: dsUid }, nodes, edges, ms, true);
};

/** Keeps the page's graph and its layout for Back to start from. */
export function rememberForBack(dsUid: string, id: string, graph: DataFrame[]) {
  const k = warmKey(dsUid, id);
  warmedFrames.set(k, graph);
  keep(k, Promise.resolve(graph), BACK_KEEP_MS);
  void layoutOf(graph, dsUid, BACK_KEEP_MS).catch(() => undefined);
}

/** What a warmed read gave, if it is in. */
export const warmedValue = (dsUid: string, id: string) => warmedFrames.get(warmKey(dsUid, id));

/** Starts the next model's read and its layout; the promise is done when they are (or failed: the page reads again). */
export function warmGraph(dsUid: string, id: string): Promise<unknown> {
  const k = warmKey(dsUid, id);
  const p = queryDatasource(dsUid, graphQuery(id, true), RANGE, false).then((f) => {
    warmedFrames.set(k, f);
    return f;
  });
  // Not used within ten seconds: forgotten
  keep(k, p, WARM_KEEP_MS);
  return p.then((graph) => layoutOf(graph, dsUid, WARM_KEEP_MS)).catch(() => undefined);
}

/** A warmed read, once, else the read itself (a graph without the context is not the warmed one: it leaves it for the page that wants it). */
export function readGraph(dsUid: string, id: string, context: boolean): Promise<DataFrame[]> {
  const k = warmKey(dsUid, id);
  const hit = context ? warmed.get(k) : undefined;
  if (hit) {
    warmed.delete(k);
    return hit;
  }
  return queryDatasource(dsUid, graphQuery(id, context), RANGE, false);
}
