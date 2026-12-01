import { useEffect, useRef, useState } from 'react';

import { errorMessage } from '../../backend';
import { readModelSources, readModelStatus } from '../../components/AppConfig/status';
import { rememberModelNames } from '../../modelNames';
import { mergeReads, ReadsMerge, DatasourceRead } from './reads';

/** A read with the key it is kept under (datasource and source) and its place in the list. */
export interface KeyedRead extends DatasourceRead {
  key: string;
  seq: number;
}

/** The read under `read.key` replaced (or added), the others kept. */
export function upsertRead(reads: KeyedRead[], read: KeyedRead): KeyedRead[] {
  const i = reads.findIndex((r) => r.key === read.key);
  return i < 0 ? [...reads, read] : reads.map((r, j) => (j === i ? read : r));
}

/** The datasource's reads that are not among `keep` dropped: sources it no longer lists. */
export function dropStale(reads: KeyedRead[], dsUid: string, keep: string[]): KeyedRead[] {
  return reads.filter((r) => r.dsUid !== dsUid || keep.includes(r.key));
}

/**
 * The models of every AzX Health Models datasource (one per connection), again on every reload. Each datasource is asked
 * for its sources (modelSources), then every source for its models (modelStatus with `source`), all in parallel. What
 * is returned changes once per read, when every source has answered, so a list never gains rows one source at a time:
 * until the first read is complete `loaded` is false and there are no models, and a refresh keeps the last complete
 * list until its own is. A source that fails is a notice (an error only when all do) and keeps what it answered before.
 */
export function useModels(
  datasources: Array<{ uid: string; name: string }>,
  reload: number
): ReadsMerge & { loading: boolean; loaded: boolean } {
  // The answers so far (kept out of state: nothing shows until the read is complete), and the last complete list
  const reads = useRef<KeyedRead[]>([]);
  const [last, setLast] = useState<{ key: string; models: ReadsMerge; read: number }>();
  const key = datasources.map((d) => d.uid).join(',');
  useEffect(() => {
    if (!datasources.length) {
      return;
    }
    let live = true;
    const update = (fn: (all: KeyedRead[]) => KeyedRead[]) => {
      if (live) {
        reads.current = fn(reads.current);
      }
    };
    if (last?.key !== key) {
      reads.current = [];
    }
    Promise.all(
      datasources.map(async (d, di) => {
        const base = di * 1000;
        const dsKey = `${d.uid}|`;
        let sources;
        try {
          sources = await readModelSources(d.uid);
        } catch (e) {
          // What its sources answered before stays beside the failure
          update((all) =>
            upsertRead(all, { key: dsKey, seq: base, dsUid: d.uid, dsName: d.name, error: errorMessage(e) })
          );
          return;
        }
        const keys = sources.map((s) => `${d.uid}|${s.key}`);
        update((all) => dropStale(all, d.uid, keys));
        await Promise.all(
          sources.map(async (s, si) => {
            const at = { key: keys[si], seq: base + si + 1, dsUid: d.uid, dsName: d.name, source: s.name };
            try {
              const { models } = await readModelStatus(d.uid, s.key);
              rememberModelNames(models);
              update((all) => upsertRead(all, { ...at, models }));
            } catch (e) {
              // The models this source answered before stay (a refresh that fails doesn't take them away)
              update((all) =>
                upsertRead(all, { ...at, models: all.find((r) => r.key === at.key)?.models, error: errorMessage(e) })
              );
            }
          })
        );
      })
    ).then(() => {
      if (live) {
        const models = mergeReads([...reads.current].sort((a, b) => a.seq - b.seq));
        setLast({ key, models, read: reload });
      }
    });
    return () => {
      live = false;
    };
    // `last` only says whether the answers kept belong to this datasource set
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [key, reload]);
  const kept = last?.key === key ? last : undefined;
  return {
    ...(kept?.models ?? { models: [] }),
    loading: !!datasources.length && kept?.read !== reload,
    loaded: !!kept,
  };
}
