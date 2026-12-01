/**
 * The AzX Health Models datasource's frontend (azxmod-healthmodels-datasource; its backend is plugin/pkg/datasource).
 *
 * Start here: types.ts (QUERY_TYPES declares each query type's fields, for the query editor and filterQuery),
 * datasource.ts, variables.ts (a CustomVariableSupport reusing the editor; adds the default model, the user's
 * group's first, to modelList queries), components/QueryEditor.tsx, components/ConfigEditor.tsx (@grafana/azure-sdk;
 * checkInterval, read-only for the provisioned datasource). The datasource is an annotation source
 * (plugin.json "annotations", `annotations` in datasource.ts): the annotations query type's frame (time, title, text,
 * tags) is processed as Grafana's standard annotation frame, and the query editor edits the annotation query.
 *
 * Invariants: the model, entity and signal fields are clearable Combobox pickers (options.ts,
 * components/usePickerOptions.ts): options from modelList, entityList and signalList run through the datasource
 * with the fields they depend on interpolated (none while one is unset or an unknown variable; reloaded when they
 * change, only the variables until the new list arrives, late answers dropped; the model list reused for 10 s per
 * datasource), then the dashboard's variables as $name; they show the text, store the value, and keep a typed-in
 * value. Model IDs are opaque: never taken apart here.
 */
import { DataSourcePlugin } from '@grafana/data';
import { DataSource } from './datasource';
import { ConfigEditor } from './components/ConfigEditor';
import { QueryEditor } from './components/QueryEditor';
import { HealthModelQuery, HealthModelsOptions } from './types';

export const plugin = new DataSourcePlugin<DataSource, HealthModelQuery, HealthModelsOptions>(DataSource)
  .setConfigEditor(ConfigEditor)
  .setQueryEditor(QueryEditor);
