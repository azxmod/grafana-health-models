import React from 'react';
import { css } from '@emotion/css';
import { GrafanaTheme2 } from '@grafana/data';
import { Icon, IconName, Tooltip, useStyles2 } from '@grafana/ui';

/**
 * What a team is to a model, as the card's header says it: a muted icon and a word. Owner gets the cards no other team
 * acts on; Acts on gets the card instead of the owner; Follows gets a read-only copy.
 */
export type Mode = 'owner' | 'assigned' | 'following';

const MODES: Record<Mode, { icon: IconName; text: string; tooltip: string }> = {
  owner: { icon: 'user', text: 'Owner', tooltip: 'The team owns this model' },
  assigned: { icon: 'user-arrows', text: 'Acts on', tooltip: 'Gets the card instead of the owner' },
  following: { icon: 'eye', text: 'Follows', tooltip: 'Gets a read-only copy of the card' },
};

export function ModeLabel({ mode, tooltip }: { mode: Mode; tooltip?: string }) {
  const s = useStyles2(styles);
  const m = MODES[mode];
  return (
    <Tooltip content={tooltip ?? m.tooltip}>
      <span className={s.label} data-testid="mode-label">
        <Icon name={m.icon} size="sm" />
        {m.text}
      </span>
    </Tooltip>
  );
}

const styles = (theme: GrafanaTheme2) => ({
  label: css({
    display: 'inline-flex',
    alignItems: 'center',
    gap: theme.spacing(0.5),
    color: theme.colors.text.secondary,
    fontSize: theme.typography.size.sm,
  }),
});
