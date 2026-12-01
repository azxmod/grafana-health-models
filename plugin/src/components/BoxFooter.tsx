import React, { ReactNode } from 'react';
import { css } from '@emotion/css';
import { GrafanaTheme2 } from '@grafana/data';
import { useStyles2 } from '@grafana/ui';

/**
 * The bottom row of a Section box that saves: the last change at the left, the box's Save (and its "Unsaved changes"
 * or "Saved" note) at the right, on one row when they fit, the Save under the line when they don't.
 */
export function BoxFooter({ change, children }: { change?: ReactNode; children?: ReactNode }) {
  const s = useStyles2(getStyles);
  if (!change && !children) {
    return null;
  }
  return (
    <div className={s.row}>
      <div className={s.change}>{change}</div>
      <div className={s.save}>{children}</div>
    </div>
  );
}

const getStyles = (theme: GrafanaTheme2) => ({
  row: css({
    display: 'flex',
    flexWrap: 'wrap',
    alignItems: 'center',
    justifyContent: 'space-between',
    gap: theme.spacing(1, 2),
  }),
  change: css({ flex: '1 1 auto', minWidth: 0 }),
  save: css({ display: 'flex', alignItems: 'center', gap: theme.spacing(2), marginLeft: 'auto' }),
});
