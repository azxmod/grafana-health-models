import React from 'react';
import { css } from '@emotion/css';
import { GrafanaTheme2 } from '@grafana/data';
import { Icon, Input, useStyles2 } from '@grafana/ui';

interface Props {
  /** The search box above the tree. */
  search: {
    value: string;
    onChange: (value: string) => void;
    placeholder: string;
    ariaLabel: string;
    autoFocus?: boolean;
  };
  /** The tree's accessible name. */
  label: string;
  /** The scroll area's height cap (a CSS length). */
  maxHeight: string;
  /** Room under the tree (when something follows it). */
  spaced?: boolean;
  /** The tree's items (`EntityTreeRow`s and the model rows around them). */
  children: React.ReactNode;
  /** Something under the tree. */
  footer?: React.ReactNode;
}

/** The left pane of the entity pickers: a search box over a scrolling tree. The right pane is `SelectedPane`. */
export function EntityTreePane({ search, label, maxHeight, spaced, children, footer }: Props) {
  const s = useStyles2(getStyles);
  return (
    <div className={s.left}>
      <div className={s.search}>
        <Input
          autoFocus={search.autoFocus}
          prefix={<Icon name="search" />}
          placeholder={search.placeholder}
          aria-label={search.ariaLabel}
          value={search.value}
          onChange={(e) => search.onChange(e.currentTarget.value)}
        />
      </div>
      <ul className={s.list} style={{ maxHeight, marginBottom: spaced ? undefined : 0 }} role="tree" aria-label={label}>
        {children}
      </ul>
      {footer}
    </div>
  );
}

const getStyles = (theme: GrafanaTheme2) => ({
  left: css({ flex: '1 1 55%', minWidth: 0 }),
  search: css({ marginBottom: theme.spacing(1.5) }),
  list: css({
    margin: 0,
    padding: theme.spacing(0.5),
    listStyle: 'none',
    overflowY: 'auto',
    border: `1px solid ${theme.colors.border.weak}`,
    borderRadius: theme.shape.radius.default,
    marginBottom: theme.spacing(1.5),
  }),
});
