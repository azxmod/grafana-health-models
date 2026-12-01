import { useEffect, useState } from 'react';
import { locationService } from '@grafana/runtime';

export type EntityTabId = 'timeline' | 'signals' | 'incidents' | 'annotations' | 'resourceHealth';

export const ENTITY_TAB_PARAM = 'entityTab';
const IDS: EntityTabId[] = ['timeline', 'signals', 'incidents', 'annotations', 'resourceHealth'];

const fromUrl = (): EntityTabId | undefined => {
  const v = locationService.getSearchObject()[ENTITY_TAB_PARAM];
  return IDS.find((id) => id === v);
};

/**
 * The tile's picked tab, kept in the address (`entityTab=signals`) so a link opens a tab and the tab stays while the
 * next entity is picked. A link that changes the address while the tile is open moves it too.
 */
export function useEntityTab(): [EntityTabId | undefined, (tab: EntityTabId) => void] {
  const [tab, setTab] = useState(fromUrl);
  useEffect(() => {
    const sub = locationService.getLocationObservable().subscribe(() => setTab(fromUrl()));
    return () => sub.unsubscribe();
  }, []);
  return [
    tab,
    (next) => {
      setTab(next);
      locationService.partial({ [ENTITY_TAB_PARAM]: next }, true);
    },
  ];
}
