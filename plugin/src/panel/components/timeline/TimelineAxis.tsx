import React from 'react';
import { css } from '@emotion/css';
import { GrafanaTheme2 } from '@grafana/data';
import { useStyles2 } from '@grafana/ui';

import { STATE_COLORS } from '../../data';
import { HealthState } from '../../types';
import type { timeTicks } from '../historyRows';
import { LABEL_WIDTH, Scale } from './layout';
import { NoHistoryBand } from './NoHistoryBand';

/** The state legend above the rows. */
export function TimelineLegend() {
  const s = useStyles2(getStyles);
  return (
    <div className={s.legend}>
      <span className={s.legendItems}>
        {(Object.keys(STATE_COLORS) as HealthState[]).map((state) => (
          <span key={state} className={s.legendItem}>
            <span className={s.swatch} style={{ background: STATE_COLORS[state] }} />
            {state}
          </span>
        ))}
      </span>
    </div>
  );
}

interface AxisProps {
  scale: Scale;
  ticks: ReturnType<typeof timeTicks>;
  /** The no-history band's share of the range and its cut-off. */
  noHistory: { share: number | undefined; cut: number | undefined };
}

/** The time axis: the date ticks over the range, with the no-history band behind them. */
export function TimelineAxis({ scale, ticks, noHistory }: AxisProps) {
  const s = useStyles2(getStyles);
  return (
    <div className={s.row}>
      <div className={s.header} />
      <div className={s.axis}>
        <NoHistoryBand share={noHistory.share} cut={noHistory.cut} timeZone={scale.timeZone} axis />
        {ticks.map((t) => (
          <span key={t.at} className={s.tick} style={{ left: scale.at(t.at) }}>
            {t.label}
            <span className={s.tickMark} />
          </span>
        ))}
      </div>
    </div>
  );
}

const getStyles = (theme: GrafanaTheme2) => ({
  legend: css`
    display: flex;
    align-items: center;
    justify-content: flex-end;
    gap: ${theme.spacing(2)};
    margin: 0 ${theme.spacing(2)} ${theme.spacing(0.5)} 0;
  `,
  legendItems: css`
    display: flex;
    align-items: center;
    gap: ${theme.spacing(2)};
  `,
  legendItem: css`
    display: flex;
    align-items: center;
    gap: ${theme.spacing(0.5)};
  `,
  swatch: css`
    width: 10px;
    height: 10px;
    border-radius: 2px;
  `,
  row: css`
    display: flex;
    align-items: center;
    min-height: 32px;
  `,
  header: css`
    flex: 0 0 ${LABEL_WIDTH}px;
    display: flex;
    align-items: center;
    gap: ${theme.spacing(0.5)};
    font-weight: ${theme.typography.fontWeightMedium};
  `,
  axis: css`
    position: relative;
    flex: 1;
    height: 30px;
    margin-right: ${theme.spacing(2)};
  `,
  tick: css`
    position: absolute;
    z-index: 3;
    transform: translateX(-50%);
    color: ${theme.colors.text.secondary};
    white-space: nowrap;
  `,
  tickMark: css`
    display: block;
    width: 1px;
    height: 6px;
    margin: 2px auto 0;
    background: ${theme.colors.text.secondary};
  `,
});
