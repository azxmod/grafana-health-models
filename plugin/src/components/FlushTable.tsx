import React, { ReactNode } from 'react';
import { css } from '@emotion/css';
import { GrafanaTheme2 } from '@grafana/data';
import { useStyles2 } from '@grafana/ui';

/**
 * A page's list shown inside a Section box (the model page's Commitments tab): the rows and the header have no side inset, so
 * the first column starts where the box's title does, the last ends at its right edge, and the row lines are as wide as
 * the header's. A state bar stands at the left edge of the first column, under the header's first letter, and the first cell's text
 * follows after it (--table-bar-pad). The lists read the variables --table-x, --table-bar and --table-bar-pad
 * (listTable.ts).
 */
export function FlushTable({ children }: { children: ReactNode }) {
  const s = useStyles2(getStyles);
  return <div className={s.flush}>{children}</div>;
}

const getStyles = (theme: GrafanaTheme2) => ({
  flush: css({ '--table-x': '0px', '--table-bar': '0px', '--table-bar-pad': theme.spacing(2) }),
});
