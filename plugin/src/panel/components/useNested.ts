import { useCallback } from 'react';

import { queryDatasource } from '../../backend';

/**
 * What a timeline needs to open its rows that nest another model: the loader (the nested entity's entityTimeline, from
 * the settled reads and the recorded copy the datasource uses for any timeline). There is no depth limit: each click opens one level.
 */
export function useNested(dsUid: string, range: { from: string; to: string }) {
  const { from, to } = range;
  const loadNested = useCallback(
    (modelId: string, entity: string) =>
      queryDatasource(dsUid, { queryType: 'entityTimeline', modelId, entity }, { from, to }, false),
    [dsUid, from, to]
  );
  return { loadNested: dsUid ? loadNested : undefined };
}
