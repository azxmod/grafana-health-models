import { DataFrame, dataFrameToJSON, DataFrameJSON, DataQueryResponse, LoadingState, toDataFrame } from '@grafana/data';

/**
 * The browser's copy of the last model list the dashboards' Health model variable read. A list from Azure takes seconds
 * and, until it arrives, Grafana shows the model ID from the address in the picker; the variable support (variables.ts)
 * answers from this copy at once and reads the list again in the background for the next load. One copy per datasource
 * and per order of the list (the viewer's own default, the teams' defaults, the favorites).
 */
const KEY_PREFIX = 'azxmod-healthmodels-model-list:';

/** What decides the list's order: a copy for another order is not used. */
export interface ListOrder {
  datasource: string;
  defaultModel?: string;
  defaultModels?: string[];
  favorites?: string[];
}

function keyOf(o: ListOrder): string {
  return KEY_PREFIX + JSON.stringify([o.datasource, o.defaultModel ?? '', o.defaultModels ?? [], o.favorites ?? []]);
}

/**
 * The last list read for the order as a response; undefined: none kept (or no storage), none asked for, or the model
 * asked for (the address's) is not in it: the list must be read.
 */
export function readModelListCopy(o: ListOrder, wanted: string | undefined): DataQueryResponse | undefined {
  if (!wanted) {
    return undefined;
  }
  try {
    const raw = window.localStorage.getItem(keyOf(o));
    if (!raw) {
      return undefined;
    }
    const frames = (JSON.parse(raw) as DataFrameJSON[]).map((f) => toDataFrame(f));
    const values = frames[0]?.fields.find((f) => f.name === 'value')?.values ?? [];
    const has = values.some((v) => String(v).toLowerCase() === wanted.toLowerCase());
    return has ? { data: frames, state: LoadingState.Done } : undefined;
  } catch {
    return undefined;
  }
}

/** Keeps a finished answer as the copy for the order; one that failed or has no model is not kept. */
export function writeModelListCopy(o: ListOrder, response: DataQueryResponse) {
  if (response.error || response.errors?.length || (response.state && response.state !== LoadingState.Done)) {
    return;
  }
  const frames = (response.data as DataFrame[]).filter((f) => f.length > 0);
  if (!frames.length) {
    return;
  }
  try {
    // The order changes with a favorite or a default: the older copies are of no use
    const other = Object.keys(window.localStorage).filter((k) => k.startsWith(KEY_PREFIX) && k !== keyOf(o));
    other.forEach((k) => window.localStorage.removeItem(k));
    window.localStorage.setItem(keyOf(o), JSON.stringify(frames.map((f) => dataFrameToJSON(f))));
  } catch {
    // No storage: the picker waits for the list
  }
}
