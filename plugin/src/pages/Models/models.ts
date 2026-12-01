import { urlUtil } from '@grafana/data';

/** The overview dashboard the app installs (plugin/dashboards/main.go). */
export const OVERVIEW_UID = 'azxmod-healthmodels-model';
/** The folder the app installs its dashboards into (pkg/engine/ids FolderUID). */
export const FOLDER_UID = 'azxmod-healthmodels-folder';

/** A model's overview dashboard, on the datasource the home page reads. */
export function overviewUrl(dsUid: string, modelId: string): string {
  return urlUtil.renderUrl(`/d/${OVERVIEW_UID}`, { 'var-ds': dsUid, 'var-model': modelId });
}

/** The Health model dashboard with one entity picked (its Entity variable). */
export function entityUrl(dsUid: string, modelId: string, entity: string): string {
  return urlUtil.renderUrl(`/d/${OVERVIEW_UID}`, { 'var-ds': dsUid, 'var-model': modelId, 'var-entity': entity });
}

/** A model's overview dashboard on the datasource the dashboard defaults to (the drawer's Open model, where no list says which). */
export function overviewUrlOf(modelId: string): string {
  return urlUtil.renderUrl(`/d/${OVERVIEW_UID}`, { 'var-model': modelId });
}

/** The model page's tabs. */
export type ModelTab = 'graph' | 'commitments' | 'maintenance' | 'alerts' | 'settings';

/** The model page's tab for the `tab` URL parameter: Commitments, Maintenance, Alerts and Settings by name, Graph (the first, no parameter) for anything else. */
export function modelTabOf(param: string | null): ModelTab {
  return param === 'commitments' || param === 'maintenance' || param === 'alerts' || param === 'settings'
    ? param
    : 'graph';
}

/** What the Alerts tab keeps in the URL: its view (`history`), the Entity and the Severity filters, the search. */
export const ALERTS_VIEW_PARAM = 'alertView';
export const ALERTS_ENTITY_PARAM = 'alertEntity';
export const ALERTS_SEVERITY_PARAM = 'alertSeverity';
export const ALERTS_SEARCH_PARAM = 'alertQ';
const ALERTS_PARAMS = [ALERTS_VIEW_PARAM, ALERTS_ENTITY_PARAM, ALERTS_SEVERITY_PARAM, ALERTS_SEARCH_PARAM];

/**
 * The address after a tab switch: the Graph's picked entity and the Alerts tab's parameters belong to their tab and go
 * when it is left; a bell's entity opens the Alerts tab filtered.
 */
export function withTab(p: URLSearchParams, t: ModelTab, entity?: string): URLSearchParams {
  const next = new URLSearchParams(p);
  if (t !== 'graph') {
    next.set('tab', t);
  } else {
    next.delete('tab');
  }
  if (t !== 'alerts') {
    ALERTS_PARAMS.forEach((k) => next.delete(k));
  }
  if (t !== 'graph') {
    next.delete('entity');
  }
  if (entity) {
    next.set(ALERTS_ENTITY_PARAM, entity);
    [ALERTS_VIEW_PARAM, ALERTS_SEVERITY_PARAM, ALERTS_SEARCH_PARAM].forEach((k) => next.delete(k));
  }
  return next;
}
