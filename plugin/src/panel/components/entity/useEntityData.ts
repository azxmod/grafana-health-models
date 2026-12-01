import { useEffect, useState } from 'react';
import { DataFrame, FieldType } from '@grafana/data';

import { errorMessage, queryDatasource } from '../../../backend';

/** The entity's queries, by what they answer. */
const QUERIES: Array<[string, string]> = [
  ['header', 'entityHeader'],
  ['entity', 'entity'],
  ['timeline', 'entityTimeline'],
  ['signals', 'signals'],
  ['alerts', 'alerts'],
  ['annotations', 'annotations'],
];
// Only where the entity's resource has it (modelFeatures)
const RESOURCE_HEALTH_QUERY: [string, string] = ['resourceHealth', 'resourceHealthEvents'];

export interface EntityData {
  /** What the entity was read for: the data is of it, not of the one asked for now while the next is read. */
  key: string;
  frames: Record<string, DataFrame[]>;
  /** What each failed query said, by its refId: a part that failed shows it in its own place. */
  errors: Record<string, string>;
  /** The model features (modelFeatures): which tabs the model's source has. */
  features: string[];
}

/**
 * The entity's frames for the tile, on the dashboard and on the model page: every part is read on its own (one that
 * fails shows its error in its tab and the others still show). The last answer stays up while the next entity's is read
 * (`loading`), then swaps in place. `run` reads again (Refresh, the dashboard's range).
 */
export function useEntityData(
  dsUid: string,
  modelId: string,
  entity: string,
  range: { from: string; to: string },
  run: unknown
): { data?: EntityData; loading: boolean } {
  const key = `${dsUid}|${modelId}|${entity}|${range.from}|${range.to}|${String(run)}`;
  const [data, setData] = useState<EntityData>();
  useEffect(() => {
    let live = true;
    const read = (queryType: string) => queryDatasource(dsUid, { queryType, modelId, entity }, range, false);
    // A failed read offers none of the features
    const features = read('modelFeatures')
      .then((fs) =>
        fs.flatMap((f) => f.fields.flatMap((x) => (x.type === FieldType.string ? x.values.map(String) : [])))
      )
      .catch(() => [] as string[]);
    const parts = (asked: Array<[string, string]>) =>
      Promise.allSettled(asked.map(([, queryType]) => read(queryType))).then((settled) => {
        const frames: Record<string, DataFrame[]> = {};
        const errors: Record<string, string> = {};
        settled.forEach((r, i) => {
          const refId = asked[i][0];
          if (r.status === 'fulfilled') {
            frames[refId] = r.value.map((f) => ({ ...f, refId }));
          } else {
            errors[refId] = errorMessage(r.reason);
          }
        });
        return { frames, errors };
      });
    Promise.all([features, parts(QUERIES)]).then(async ([names, main]) => {
      let { frames, errors } = main;
      if (names.includes('resourceHealth')) {
        const extra = await parts([RESOURCE_HEALTH_QUERY]);
        frames = { ...frames, ...extra.frames };
        errors = { ...errors, ...extra.errors };
      }
      live && setData({ key, frames, errors, features: names });
    });
    return () => {
      live = false;
    };
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [key]);
  return { data, loading: data?.key !== key };
}
