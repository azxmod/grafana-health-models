import React from 'react';
import { css, cx } from '@emotion/css';
import { GrafanaTheme2 } from '@grafana/data';
import { Icon, IconButton, Spinner, useStyles2 } from '@grafana/ui';

import { Row } from '../historyRows';
import { LABEL_WIDTH } from './layout';

interface Props {
  row: Row;
  /** Whether the row has rows under it (an arrow collapses them), and whether they are collapsed now. */
  hasChildren: boolean;
  collapsed: boolean;
  /** The row's nested entities are being read. */
  busy?: boolean;
  onToggle: (key: string) => void;
  /** Rows of entities show their name as a link to this (the entity's drawer). */
  onSelect?: (row: Row) => void;
}

/** The row's name column: the collapse arrow, the resource type's icon and the name, indented by depth. */
export function TimelineLabel({ row: r, hasChildren, collapsed, busy, onToggle, onSelect }: Props) {
  const s = useStyles2(getStyles);
  return (
    <div className={s.label} style={{ paddingLeft: r.depth * 20 }}>
      {busy ? (
        <span className={s.noChevron}>
          <Spinner size="sm" />
        </span>
      ) : hasChildren ? (
        <IconButton
          name={collapsed ? 'angle-right' : 'angle-down'}
          size="sm"
          aria-label={collapsed ? `Expand ${r.label}` : `Collapse ${r.label}`}
          onClick={() => onToggle(r.key)}
        />
      ) : (
        <span className={s.noChevron} />
      )}
      <Icon name={r.icon} className={s.icon} />
      {onSelect && r.entity ? (
        <button type="button" className={cx(s.name, s.link)} title={r.label} onClick={() => onSelect(r)}>
          {r.label}
        </button>
      ) : (
        <span className={s.name} title={r.label}>
          {r.label}
        </span>
      )}
    </div>
  );
}

const getStyles = (theme: GrafanaTheme2) => ({
  label: css`
    flex: 0 0 ${LABEL_WIDTH}px;
    display: flex;
    align-items: center;
    gap: ${theme.spacing(0.5)};
    min-width: 0;
  `,
  link: css`
    padding: 0;
    border: none;
    background: none;
    color: ${theme.colors.text.link};
    text-align: left;
    cursor: pointer;
    &:hover {
      text-decoration: underline;
    }
  `,
  noChevron: css`
    width: 16px;
    flex: none;
  `,
  icon: css`
    flex: none;
    color: ${theme.colors.text.secondary};
  `,
  name: css`
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  `,
});
