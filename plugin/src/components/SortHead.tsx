import React from 'react';
import { css } from '@emotion/css';
import { Icon, useStyles2 } from '@grafana/ui';

import { Sort, tableSortButton } from './listTable';

/** What a list's header needs to sort: the sort now and what a click on a column does. */
export interface SortControl {
  sort?: Sort;
  onSort: (key: string) => void;
}

/**
 * A column name of a list's header. With `sorting` the name is a button that sorts by the column (`sortKey`, else `col`)
 * and shows an arrow while it is the sort; without it, or with `sortable={false}`, plain text.
 */
export function SortHead({
  col,
  label,
  sorting,
  sortKey,
  sortable = true,
  className,
}: {
  /** The cell's `data-col`. */
  col?: string;
  label: string;
  sorting?: SortControl;
  sortKey?: string;
  sortable?: boolean;
  className?: string;
}) {
  const s = useStyles2((theme) => ({ button: css(tableSortButton(theme)) }));
  const key = sortKey ?? col ?? label;
  const active = sorting?.sort?.key === key ? sorting.sort : undefined;
  return (
    <span data-col={col} className={className}>
      {sorting && sortable && label ? (
        <button
          type="button"
          className={s.button}
          aria-pressed={!!active}
          title={active ? (active.desc ? 'Sorted downward' : 'Sorted upward') : `Sort by ${label.toLowerCase()}`}
          onClick={() => sorting.onSort(key)}
          data-testid={`sort-${key}`}
        >
          {label}
          {active && <Icon name={active.desc ? 'arrow-down' : 'arrow-up'} size="xs" />}
        </button>
      ) : (
        label
      )}
    </span>
  );
}
