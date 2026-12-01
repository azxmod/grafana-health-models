import { getDataSourceSrv } from '@grafana/runtime';

import { DATASOURCE_ID } from './backend';
import { ModelStatus, readModelStatus } from './components/AppConfig/status';

/**
 * Which datasource a model is read through. The app reads a model through one datasource, its owner (pkg/platform/grafana
 * route.go): the provisioned datasource when it lists the model, else the first by UID. The pages use the same order,
 * so a model that two datasources list is shown once, from its owner.
 */
export function compareDatasources(a: { uid: string }, b: { uid: string }): number {
  if (a.uid === b.uid) {
    return 0;
  }
  if (a.uid === DATASOURCE_ID) {
    return -1;
  }
  if (b.uid === DATASOURCE_ID) {
    return 1;
  }
  return a.uid < b.uid ? -1 : 1;
}

/** Every datasource of the app's type, in the order that decides a model's owner. */
export function appDatasources(): Array<{ uid: string; name: string }> {
  return getDataSourceSrv()
    .getList({ pluginId: DATASOURCE_ID })
    .map((d) => ({ uid: d.uid, name: d.name }))
    .sort(compareDatasources);
}

export interface RoutedModel extends ModelStatus {
  /** The datasource that owns the model. */
  dsUid: string;
}

/**
 * The models of every datasource, a model once, from its owner (the first datasource in `uids` that lists it).
 * A datasource that fails is left out; the error is only when every one fails.
 */
export async function readAllModelStatus(uids: string[]): Promise<{ models: RoutedModel[] }> {
  const reads = await Promise.allSettled(uids.map((uid) => readModelStatus(uid)));
  const models: RoutedModel[] = [];
  const seen = new Set<string>();
  let failure: unknown;
  reads.forEach((r, i) => {
    if (r.status === 'rejected') {
      failure ??= r.reason;
      return;
    }
    for (const m of r.value.models) {
      const key = (m.id || m.name).toLowerCase();
      if (!seen.has(key)) {
        seen.add(key);
        models.push({ ...m, dsUid: uids[i] });
      }
    }
  });
  if (reads.length > 0 && reads.every((r) => r.status === 'rejected')) {
    throw failure;
  }
  return { models };
}

/** The owner's UID of each model ID (lowercase) in the list; `fallback` for a model not in it. */
export function ownerLookup(models: RoutedModel[], fallback?: string): (id: string) => string | undefined {
  const owners = new Map(models.filter((m) => m.id).map((m) => [m.id.toLowerCase(), m.dsUid]));
  return (id) => owners.get(id.toLowerCase()) ?? fallback;
}
