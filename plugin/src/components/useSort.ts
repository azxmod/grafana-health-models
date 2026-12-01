import { useCallback, useState } from 'react';
import { useSearchParams } from 'react-router-dom';

import { nextSort, parseSort, Sort, sortValue } from './listTable';
import { withoutPage } from './paging';
import type { SortControl } from './SortHead';

/** The sort of a page's list, in the address as `?sort=<column>` (`-<column>` downward); a value that isn't one of `keys` is none. */
export function useSort(keys: readonly string[]): SortControl {
  const [params, setParams] = useSearchParams();
  const sort = parseSort(params.get('sort'), keys);
  const onSort = useCallback(
    (key: string) =>
      setParams(
        (p) => {
          const next = withoutPage(p);
          const value = sortValue(nextSort(parseSort(p.get('sort'), keys), key));
          if (value) {
            next.set('sort', value);
          } else {
            next.delete('sort');
          }
          return next;
        },
        { replace: true }
      ),
    [keys, setParams]
  );
  return { sort, onSort };
}

/** The sort of a list in a drawer, which keeps it in the component: the address is the page's. */
export function useLocalSort(): SortControl {
  const [sort, setSort] = useState<Sort>();
  const onSort = useCallback((key: string) => setSort((s) => nextSort(s, key)), []);
  return { sort, onSort };
}
