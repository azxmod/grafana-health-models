import React from 'react';
import { css } from '@emotion/css';
import { GrafanaTheme2, IconName } from '@grafana/data';
import { Checkbox, Icon, IconButton, useStyles2 } from '@grafana/ui';

interface Props {
  /** The entity's ID: its title (hover) when it isn't covered by a pick above it. */
  id: string;
  label: string;
  /** The row's left padding (px): its depth. */
  indent: number;
  /** Picked, or included by a pick above it. */
  checked: boolean;
  /** Covered by a pick above it: shown checked, disabled and dimmed. */
  included: boolean;
  /** The checkbox's accessible name. */
  ariaLabel: string;
  onCheck: (checked: boolean) => void;
  /** The expand/collapse arrow of a parent; without it the arrow's place stays empty. */
  chevron?: { open: boolean; onToggle: () => void };
  /** The resource type's icon. */
  icon?: IconName;
}

/** One entity of a tree to pick from: [arrow] checkbox [icon] label. A pick above it covers it (`included`). */
export function EntityTreeRow({ id, label, indent, checked, included, ariaLabel, onCheck, chevron, icon }: Props) {
  const s = useStyles2(getStyles);
  return (
    <li
      role="treeitem"
      aria-selected={checked}
      className={s.row}
      style={{ paddingLeft: indent }}
      title={included ? 'Included: a pick above it covers everything below' : id}
    >
      {chevron ? (
        <IconButton
          name={chevron.open ? 'angle-down' : 'angle-right'}
          aria-label={`${chevron.open ? 'Collapse' : 'Expand'} ${label}`}
          onClick={chevron.onToggle}
        />
      ) : (
        <span className={s.spacer} />
      )}
      <Checkbox
        value={checked}
        disabled={included}
        aria-label={ariaLabel}
        onChange={(e) => onCheck(e.currentTarget.checked)}
      />
      {icon && <Icon name={icon} size="sm" />}
      <span className={included ? s.included : undefined}>{label}</span>
    </li>
  );
}

const getStyles = (theme: GrafanaTheme2) => ({
  row: css({
    display: 'flex',
    alignItems: 'center',
    gap: theme.spacing(0.75),
    minHeight: 30,
    '&:hover': { background: theme.colors.action.hover },
  }),
  spacer: css({ display: 'inline-block', width: 24, flex: '0 0 24px' }),
  included: css({ color: theme.colors.text.secondary }),
});
