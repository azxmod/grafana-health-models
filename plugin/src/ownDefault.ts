/**
 * Each viewer's own default model: kept in Grafana's user storage for the plugin (usePluginUserStorage, the Default
 * toggle on the Favorites tab), with a copy in the browser so the dashboards' model variable, which runs outside React, reads it at
 * once (the variable support, datasource/variables.ts). The Favorites tab writes both, and refreshes the copy from user
 * storage; the favorites have a copy of their own for the same reason.
 */
import { useCallback, useEffect, useRef, useState } from 'react';
import { usePluginUserStorage } from '@grafana/runtime';

/** The key in user storage. */
export const OWN_DEFAULT_KEY = 'defaultModel';

/** The browser's copy. */
const COPY_KEY = 'azxmod-healthmodels-own-default-model';

/** The viewer's own default model from the browser's copy; none: none chosen (or no storage). */
export function ownDefaultCopy(): string | undefined {
  try {
    return window.localStorage.getItem(COPY_KEY) || undefined;
  } catch {
    return undefined;
  }
}

function setCopy(id: string | undefined) {
  try {
    if (id) {
      window.localStorage.setItem(COPY_KEY, id);
    } else {
      window.localStorage.removeItem(COPY_KEY);
    }
  } catch {
    // No storage: the dashboards start on the owner's default instead
  }
}

/** The viewer's own default model and how to change it (undefined: none). */
export function useOwnDefault(): [string | undefined, (id: string | undefined) => void] {
  const storage = usePluginUserStorage();
  const [own, setOwn] = useState<string | undefined>(ownDefaultCopy);
  useEffect(() => {
    storage
      .getItem(OWN_DEFAULT_KEY)
      .then((v) => {
        setOwn(v || undefined);
        setCopy(v || undefined);
      })
      .catch(() => undefined);
    // The storage object is the plugin's, the same for the page's life
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);
  const change = useCallback(
    (id: string | undefined) => {
      setOwn(id);
      setCopy(id);
      storage.setItem(OWN_DEFAULT_KEY, id ?? '').catch(() => undefined);
    },
    [storage]
  );
  return [own, change];
}

/** The browser's copy of the favorites, for the dashboard's model list. */
const FAVORITES_COPY_KEY = 'azxmod-healthmodels-favorite-models';

/** The viewer's favorite models from the browser's copy; none: none starred here (or no storage). */
export function favoritesCopy(): string[] {
  try {
    return parseFavorites(window.localStorage.getItem(FAVORITES_COPY_KEY));
  } catch {
    return [];
  }
}

function setFavoritesCopy(list: string[]) {
  try {
    window.localStorage.setItem(FAVORITES_COPY_KEY, JSON.stringify(list));
  } catch {
    // No storage: the dashboard's list has no Favorites first
  }
}

/** The key of the favorite models in user storage: a JSON list of model IDs. */
export const FAVORITES_KEY = 'favoriteModels';

/** The favorite model IDs a stored value holds; anything unreadable is none. */
export function parseFavorites(v: string | null | undefined): string[] {
  try {
    const l = JSON.parse(v || '[]');
    return Array.isArray(l) ? l.filter((x): x is string => typeof x === 'string') : [];
  } catch {
    return [];
  }
}

/** The list with the model added, or removed when it is in (IDs compare without case). */
export function toggleFavorite(list: string[], id: string): string[] {
  const has = list.some((x) => x.toLowerCase() === id.toLowerCase());
  return has ? list.filter((x) => x.toLowerCase() !== id.toLowerCase()) : [...list, id];
}

/** The viewer's favorite models (the stars) in user storage, and how to star or unstar one. */
export function useFavorites(): { list: string[]; loaded: boolean; toggle: (id: string) => void } {
  const storage = usePluginUserStorage();
  const [state, setState] = useState<{ list: string[]; loaded: boolean }>({ list: [], loaded: false });
  // The latest list, for the write: a click before the stored list is read waits for it (loaded)
  const current = useRef<string[]>([]);
  useEffect(() => {
    storage
      .getItem(FAVORITES_KEY)
      .then((v) => {
        current.current = parseFavorites(v);
        setFavoritesCopy(current.current);
        setState({ list: current.current, loaded: true });
      })
      .catch(() => setState((s) => ({ ...s, loaded: true })));
    // The storage object is the plugin's, the same for the page's life
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);
  const loaded = state.loaded;
  const toggle = useCallback(
    (id: string) => {
      if (!loaded) {
        return;
      }
      const next = toggleFavorite(current.current, id);
      current.current = next;
      setFavoritesCopy(next);
      setState({ list: next, loaded: true });
      storage.setItem(FAVORITES_KEY, JSON.stringify(next)).catch(() => undefined);
    },
    [storage, loaded]
  );
  return { list: state.list, loaded, toggle };
}
