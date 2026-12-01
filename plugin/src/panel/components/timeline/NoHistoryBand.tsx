import React from 'react';
import { css, cx } from '@emotion/css';
import { GrafanaTheme2 } from '@grafana/data';
import { useStyles2 } from '@grafana/ui';

import { format } from '../historyRows';

interface Props {
  /** The band's share of the range (noHistoryBand); the part of the range before the source's retention. */
  share: number | undefined;
  /** The cut-off (ms) the band ends at. */
  cut: number | undefined;
  timeZone: string;
  /** On the axis: the dates stay readable over it, and a wide band says so. */
  axis?: boolean;
}

/** The part of the range before the source's retention has no history: a gray band over it, with the date. */
export function NoHistoryBand({ share, cut, timeZone, axis = false }: Props) {
  const s = useStyles2(getStyles);
  if (share === undefined) {
    return null;
  }
  return (
    <span
      className={cx(s.noHistory, axis && s.noHistoryAxis)}
      data-testid="no-history-band"
      style={{ width: `${share * 100}%` }}
      title={`No history before ${format(cut!, timeZone)}`}
    >
      {axis && share > 0.12 ? <span className={s.noHistoryText}>No history</span> : null}
    </span>
  );
}

const getStyles = (theme: GrafanaTheme2) => ({
  // The range before the source's retention: gray, over the bars, from the range's start
  noHistory: css`
    position: absolute;
    top: 0;
    bottom: 0;
    left: 0;
    display: flex;
    align-items: flex-end;
    background: repeating-linear-gradient(
      135deg,
      ${theme.colors.background.secondary},
      ${theme.colors.background.secondary} 6px,
      ${theme.colors.action.hover} 6px,
      ${theme.colors.action.hover} 12px
    );
    border-right: 1px dashed ${theme.colors.border.strong};
    pointer-events: none;
    z-index: 1;
  `,
  // On the axis the dates stay readable over it
  noHistoryAxis: css`
    z-index: 0;
    opacity: 0.5;
  `,
  noHistoryText: css`
    padding: 0 ${theme.spacing(1)};
    color: ${theme.colors.text.secondary};
    white-space: nowrap;
  `,
});
