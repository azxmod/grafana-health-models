import { useEffect, useState } from 'react';

import { readModelName } from './components/AppConfig/status';

/**
 * Model names by ID, remembered while the app is open: the Health models and Models pages fill it, so a page opened
 * from them has the name at once and its title doesn't change after it loads. A page opened by its address reads
 * the name (the datasource's model-name resource) and shows NAME_PLACEHOLDER until then: one rule for every place a
 * model's name is read (title, breadcrumbs, the browser tab, tabs, forms). The ID is shown only when no source names the model.
 */
export const NAME_PLACEHOLDER = '…';

const names = new Map<string, string>();
/** The IDs whose read ended without a name: no source has them. */
const unnamed = new Set<string>();

export function rememberModelNames(models: Array<{ id: string; name: string }>) {
  for (const m of models) {
    if (m.id && m.name) {
      names.set(m.id.toLowerCase(), m.name);
    }
  }
}

/** The names of several models (a page's breadcrumb): remembered, else read; NAME_PLACEHOLDER while it is read, the ID when no source names it. */
export function useModelNames(dsUid: string | undefined, ids: string[]): string[] {
  const [, reread] = useState(0);
  const key = ids.join('\n');
  useEffect(() => {
    if (!dsUid) {
      return;
    }
    let live = true;
    ids
      .filter((id) => id && !names.has(id.toLowerCase()))
      .forEach((id) =>
        readModelName(dsUid, id).then(
          (n) => {
            if (n) {
              names.set(id.toLowerCase(), n);
            } else {
              unnamed.add(id.toLowerCase());
            }
            live && reread((c) => c + 1);
          },
          () => {
            unnamed.add(id.toLowerCase());
            live && reread((c) => c + 1);
          }
        )
      );
    return () => {
      live = false;
    };
    // `key` is the IDs
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [dsUid, key]);
  return ids.map((id) => names.get(id.toLowerCase()) ?? (unnamed.has(id.toLowerCase()) ? id : NAME_PLACEHOLDER));
}

/**
 * The model's name: remembered, else read; NAME_PLACEHOLDER while reading, the ID when no source names it (`noSource`: the
 * caller knows there is no datasource to ask).
 */
export function useModelName(dsUid: string | undefined, id: string, noSource = false): string {
  const known = names.get(id.toLowerCase()) ?? '';
  // What the read gave, for which ID
  const [read, setRead] = useState<{ id: string; name: string }>();
  useEffect(() => {
    if (known || !id || !dsUid) {
      return;
    }
    let live = true;
    const done = (n: string) => {
      if (n) {
        names.set(id.toLowerCase(), n);
      }
      if (live) {
        setRead({ id, name: n || id });
      }
    };
    readModelName(dsUid, id).then(done, () => done(''));
    return () => {
      live = false;
    };
  }, [dsUid, id, known]);
  if (known) {
    return known;
  }
  if (noSource && !dsUid) {
    return id;
  }
  return dsUid && read?.id === id ? read.name : NAME_PLACEHOLDER;
}
