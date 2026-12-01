import { useEffect, useState } from 'react';

import { queryDatasource } from '../../backend';
import { column } from '../../frames';
import { entityTree, TreeRow } from './tree';

/**
 * The model's entities as an indented tree (the graph query's nodes and edges): roots first, children by title, a
 * shared entity under each of its parents. The IDs are the entity names a window or a subscription stores.
 */
export async function readEntityTree(dsUid: string, modelId: string): Promise<TreeRow[]> {
  const frames = await queryDatasource(dsUid, { queryType: 'graph', modelId }, { from: 'now-1h', to: 'now' }, false);
  const col = (name: string, field: string) =>
    column(
      frames.find((f) => f.name === name),
      field
    ).map(String);
  const ids = col('nodes', 'id');
  const titles = col('nodes', 'title');
  const sources = col('edges', 'source');
  const targets = col('edges', 'target');
  return entityTree(
    ids.map((v, i) => ({ id: v, label: titles[i] || v })),
    sources.map((v, i) => ({ source: v, target: targets[i] }))
  );
}

/** The model's entities as a tree; undefined while they are read (and when they can't be). */
export function useEntities(dsUid: string | undefined, modelId: string): TreeRow[] | undefined {
  const [rows, setRows] = useState<TreeRow[]>();
  useEffect(() => {
    if (!dsUid) {
      return;
    }
    readEntityTree(dsUid, modelId)
      .then(setRows)
      .catch(() => undefined);
  }, [dsUid, modelId]);
  return rows;
}
