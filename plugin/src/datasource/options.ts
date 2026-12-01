import { DataFrame, DataQueryRequest, DataQueryResponse, getDefaultTimeRange, TypedVariableModel } from '@grafana/data';
import { ComboboxOption } from '@grafana/ui';
import { lastValueFrom, Observable } from 'rxjs';

import { HealthModelQuery, QueryType } from './types';
import { column, hasColumn } from '../frames';

/** The query editor's pickers; each lists the options of a "Variable: …" query type. */
export type Picker = 'modelId' | 'entity' | 'signal';

const LIST_QUERIES: Record<Picker, QueryType> = { modelId: 'modelList', entity: 'entityList', signal: 'signalList' };

/** What the pickers need of the template service (getTemplateSrv()). */
export interface Templates {
  replace(target?: string): string;
  getVariables(): TypedVariableModel[];
}

/** What the pickers need of the datasource. */
export interface OptionsSource {
  uid: string;
  query(request: DataQueryRequest<HealthModelQuery>): Observable<DataQueryResponse>;
}

const VARIABLE = /\$\w+|\$\{[^}]*\}|\[\[[^\]]*\]\]/;

/** The value with the dashboard's variables replaced, or undefined when it's empty or a variable is unknown. */
export function resolved(value: string | undefined, templates: Templates): string | undefined {
  if (!value) {
    return undefined;
  }
  const v = templates.replace(value);
  return v && !VARIABLE.test(v) ? v : undefined;
}

/**
 * The list query behind a picker, with the fields it depends on interpolated (entities: the model; signals:
 * the model and entity), or undefined while one of them is unset or an unresolved variable.
 */
export function listQuery(picker: Picker, query: HealthModelQuery, templates: Templates): HealthModelQuery | undefined {
  const target: HealthModelQuery = { refId: `${query.refId ?? 'A'}-${picker}`, queryType: LIST_QUERIES[picker] };
  if (picker === 'modelId') {
    return target;
  }
  const modelId = resolved(query.modelId, templates);
  if (!modelId) {
    return undefined;
  }
  if (picker === 'entity') {
    return { ...target, modelId };
  }
  const entity = resolved(query.entity, templates);
  return entity ? { ...target, modelId, entity } : undefined;
}

/** The options of a text/value frame (the "Variable: …" query types): show the text, store the value. */
export function frameOptions(frames: DataFrame[]): Array<ComboboxOption<string>> {
  const frame = frames[0];
  const text = column(frame, 'text');
  const value = column(frame, 'value');
  // A frame with descriptions (the model list's types) shows them; otherwise a differing text shows the value
  const describe = hasColumn(frame, 'description') ? column(frame, 'description') : undefined;
  return value.map((v, i) => {
    const label = String(text[i] ?? v);
    const description = describe ? String(describe[i] ?? '') : label === v ? '' : String(v);
    return { value: String(v), ...(label === v ? {} : { label }), ...(description ? { description } : {}) };
  });
}

/** The dashboard's variables as `$name` options (not datasource variables: they don't name a model). */
export function variableOptions(templates: Templates): Array<ComboboxOption<string>> {
  return templates
    .getVariables()
    .filter((v) => v.type !== 'datasource')
    .map((v) => ({ value: `$${v.name}`, label: `$${v.name}`, group: 'Variables' }));
}

/** The options with the current value in them, so a value the list doesn't have (custom, a variable) still shows. */
export function withValue(options: Array<ComboboxOption<string>>, value?: string): Array<ComboboxOption<string>> {
  return !value || options.some((o) => o.value === value) ? options : [{ value }, ...options];
}

export interface ListOptions {
  options: Array<ComboboxOption<string>>;
  error?: string;
}

/** How long a datasource's model list is reused: every editor on a page lists the same models. */
export const MODEL_LIST_TTL_MS = 10_000;
const modelLists = new Map<string, { at: number; list: Promise<ListOptions> }>();

/**
 * A picker's list options: the list query's (none while what it depends on isn't set or doesn't resolve), or the
 * error when it fails. requestKey tells editors apart (one with the same refId in an Explore split pane would
 * otherwise cancel the other's request). Model lists are reused for MODEL_LIST_TTL_MS per datasource, unless
 * they failed.
 */
export function loadOptions(
  ds: OptionsSource,
  picker: Picker,
  query: HealthModelQuery,
  templates: Templates,
  requestKey = ''
): Promise<ListOptions> {
  const target = listQuery(picker, query, templates);
  if (!target) {
    return Promise.resolve({ options: [] });
  }
  const run = () => runList(ds, target, `azxmod-healthmodels-${requestKey}-${target.refId}`.replace(/[^\w-]/g, ''));
  if (picker !== 'modelId') {
    return run();
  }
  const cached = modelLists.get(ds.uid);
  if (cached && Date.now() - cached.at < MODEL_LIST_TTL_MS) {
    return cached.list;
  }
  const list = run();
  modelLists.set(ds.uid, { at: Date.now(), list });
  list.then((r) => r.error && modelLists.get(ds.uid)?.list === list && modelLists.delete(ds.uid));
  return list;
}

async function runList(ds: OptionsSource, target: HealthModelQuery, requestId: string): Promise<ListOptions> {
  try {
    const res = await lastValueFrom(
      ds.query({
        targets: [target],
        range: getDefaultTimeRange(),
        requestId,
        hideFromInspector: true,
      } as DataQueryRequest<HealthModelQuery>)
    );
    return { options: frameOptions(res.data ?? []), error: res.errors?.[0]?.message };
  } catch (e) {
    return { options: [], error: e instanceof Error ? e.message : String((e as { message?: string })?.message ?? e) };
  }
}
