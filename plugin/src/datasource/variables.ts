import { CustomVariableSupport, DataQueryRequest, DataQueryResponse, toDataFrame } from '@grafana/data';
import { getTemplateSrv, locationService } from '@grafana/runtime';
import { from, mergeMap, Observable, of, tap } from 'rxjs';

import type { DataSource } from './datasource';
import { QueryEditor } from './components/QueryEditor';
import { readModelListCopy, writeModelListCopy } from './modelListCache';
import { DEFAULT_VARIABLE_QUERY, HealthModelQuery } from './types';
import { favoritesCopy, ownDefaultCopy } from '../ownDefault';
import { getAppSettings } from '../settings';
import {
  defaultModelsFor,
  myTeams,
  rememberViewAs,
  viewableTeams,
  viewAsCopy,
  ViewAsReads,
  viewAsOptions,
  VIEW_MINE,
} from '../viewAs';

/**
 * Query variables reuse the datasource's query editor and backend: the "Variable: …" query types return
 * frames with text/value fields, which Grafana turns into variable options. Model lists get what orders them: the
 * viewer's own default (with My teams in View as), the default models of the teams the View as variable names, and
 * the viewer's favorites, own default first (the backend lists them first, in that order, so a model variable without
 * a selection starts on the first). The View as variable (viewAsList) is made here, from the teams the viewer can look
 * as; the viewer's last choice is listed first, and a change of the variable on an open dashboard is remembered (a
 * value an address brings is not a choice). The model list answers from the browser's copy of the last one
 * (modelListCache.ts) and is read again in the background, so the picker names the model while a slow source (Azure) is
 * read.
 */
export class VariableSupport extends CustomVariableSupport<DataSource, HealthModelQuery> {
  editor = QueryEditor;

  // The View as values the model list was asked with: the first of a dashboard load is what the address or the stored
  // choice gave, a later different one is the viewer's change
  private readonly viewAsReads = new ViewAsReads();

  constructor(private readonly datasource: DataSource) {
    super();
  }

  getDefaultQuery(): Partial<HealthModelQuery> {
    return DEFAULT_VARIABLE_QUERY;
  }

  query(request: DataQueryRequest<HealthModelQuery>): Observable<DataQueryResponse> {
    if (request.targets.some((t) => t.queryType === 'viewAsList')) {
      // Read at each dashboard load, before the model list that depends on it
      this.viewAsReads.opened();
      return from(viewAsFrame());
    }
    return from(this.withSettings(request)).pipe(
      mergeMap((targets) => {
        const list = targets.length === 1 && targets[0].queryType === 'modelList' ? targets[0] : undefined;
        if (!list) {
          return this.datasource.query({ ...request, targets });
        }
        // The last list answers at once, so the picker names the model while the read runs, but only when it has the
        // model the address asks for (Grafana would move the picker to the first option); the read keeps the copy for
        // the next load
        const order = {
          datasource: this.datasource.uid,
          defaultModel: list.defaultModel,
          defaultModels: list.defaultModels,
          favorites: list.favorites,
        };
        const read = this.datasource.query({ ...request, targets }).pipe(tap((r) => writeModelListCopy(order, r)));
        const copy = readModelListCopy(order, modelInAddress());
        if (!copy) {
          return read;
        }
        read.subscribe({ error: () => undefined });
        return of(copy);
      })
    );
  }

  private async withSettings(request: DataQueryRequest<HealthModelQuery>): Promise<HealthModelQuery[]> {
    if (!request.targets.some((t) => t.queryType === 'modelList')) {
      return request.targets;
    }
    const [settings, mine] = await Promise.all([getAppSettings(), myTeams()]);
    return request.targets.map((t) => {
      if (t.queryType !== 'modelList') {
        return t;
      }
      const asked = getTemplateSrv().replace(t.viewAs ?? '', request.scopedVars);
      const view = asked && !asked.startsWith('$') ? asked : (viewAsCopy() ?? VIEW_MINE);
      if (this.viewAsReads.changed(asked)) {
        rememberViewAs(asked);
      }
      const own = ownDefaultCopy();
      // Looking as My teams the own default is first of all; as a team, that team's models are
      const favorites = own ? [own, ...favoritesCopy()] : favoritesCopy();
      return {
        ...t,
        defaultModel: view === VIEW_MINE ? own : undefined,
        defaultModels: defaultModelsFor(view, settings.teams, mine),
        favorites,
      };
    });
  }
}

/** The model the dashboard's address asks for (var-model); none without one. */
function modelInAddress(): string | undefined {
  const v = locationService.getSearchObject()['var-model'];
  const id = Array.isArray(v) ? v[0] : v;
  return typeof id === 'string' && id ? id : undefined;
}

/** The View as choices as a variable's frame. */
async function viewAsFrame(): Promise<DataQueryResponse> {
  const options = viewAsOptions(await viewableTeams(), viewAsCopy());
  return {
    data: [
      toDataFrame({
        fields: [
          { name: 'text', values: options.map((o) => o.text) },
          { name: 'value', values: options.map((o) => o.value) },
        ],
      }),
    ],
  };
}
