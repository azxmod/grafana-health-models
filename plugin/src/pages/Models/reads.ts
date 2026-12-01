import { ModelStatus } from '../../components/AppConfig/status';
import { compareDatasources } from '../../datasourceRoute';

/** A model as the home page lists it: its status and the datasource it was read from. */
export interface ReadModel {
  status: ModelStatus;
  dsUid: string;
  dsName: string;
}

/**
 * What one datasource (or one of its sources) answered: its models, or why it couldn't list them (with `models` too
 * when a refresh failed and the read before it is kept). `source` is the
 * source's name when the read is of one source; `reading` says no answer has arrived for it yet.
 */
export interface DatasourceRead {
  dsUid: string;
  dsName: string;
  source?: string;
  models?: ModelStatus[];
  error?: string;
}

/** The merged reads. */
export interface ReadsMerge {
  models: ReadModel[];
  error?: string;
  /** Why reads failed, also when every one did (`error`): the models of those are not known, not gone. */
  failures?: string[];
}

/**
 * Every datasource's models in one list, from whatever has been read so far (reads in a fixed order, so the same
 * models are shown whichever source answers first). A custom model is in every datasource's list (the models folder
 * is shared) and an Azure model can be seen through two datasources, so every model shows once, from its owner: the
 * first read that has it, taken in the route's order (the provisioned datasource, then by UID). A read that failed is left out, and the error is
 * reported only when every read failed.
 */
export function mergeReads(unordered: DatasourceRead[]): ReadsMerge {
  const models: ReadModel[] = [];
  const seen = new Set<string>();
  // The route's order (stable inside a datasource), so a model that two datasources list is shown from its owner
  const reads = [...unordered].sort((a, b) => compareDatasources({ uid: a.dsUid }, { uid: b.dsUid }));
  const several = new Set(reads.map((r) => r.dsUid)).size > 1;
  const where = (r: DatasourceRead) => (several ? `${r.dsName}: ` : '') + (r.source ? `${r.source}: ` : '');
  for (const r of reads) {
    // A read that failed has no models, unless it keeps what the read before it answered (a refresh that failed)
    for (const m of r.models ?? []) {
      const key = (m.id || m.name).toLowerCase();
      if (m.id && seen.has(key)) {
        continue;
      }
      seen.add(key);
      models.push({ status: m, dsUid: r.dsUid, dsName: r.dsName });
    }
  }
  const failed = reads.filter((r) => r.error);
  const failures = failed.map((r) => `${where(r)}${r.error}`);
  if (reads.length > 0 && failed.every((r) => !r.models) && failed.length === reads.length) {
    // Every read failed: the models are not known, which is not that there are none
    return { models: [], error: failures.join('\n'), failures };
  }
  return failed.length ? { models, failures } : { models };
}
