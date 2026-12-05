import React from 'react';
import { GrafanaTheme2 } from '@grafana/data';
import { css } from '@emotion/css';
import { useStyles2, useTheme2 } from '@grafana/ui';

import { STATE_COLORS } from '../data';
import { HealthState } from '../types';
import { format, Row } from './historyRows';

/**
 * A signal's values over the row, like the portal's chart rows: the line and a faint area in the state of each
 * stretch, Unknown time grayed behind it, the Degraded and Unhealthy thresholds dashed in their colors.
 */
export function SignalChart({ row, from, to, timeZone }: { row: Row; from: number; to: number; timeZone: string }) {
  const s = useStyles2(getStyles);
  const theme = useTheme2();
  const { points, rules, note } = row.values!;
  const live = (row.values!.live ?? []).filter(([t]) => t >= from && t <= to);
  const thresholds = [rules.degraded?.threshold, rules.unhealthy?.threshold].filter((t): t is number => t != null);
  const values = [...points.map((p) => p[1]), ...live.map((p) => p[1])];
  const lo = Math.min(0, ...values, ...thresholds);
  const hi = Math.max(...values, ...thresholds);
  const top = hi === lo ? lo + 1 : hi + (hi - lo) * 0.1;
  const x = (t: number) => ((t - from) / (to - from)) * 1000;
  const y = (v: number) => 100 - ((v - lo) / (top - lo)) * 100;
  const xy = ([t, v]: [number, number, HealthState]) => `${x(t).toFixed(1)},${y(v).toFixed(1)}`;
  // The line in the state of each stretch, like the portal's: runs of points in one state, each joined to the next
  const runs: Array<{ state: HealthState; points: Array<[number, number, HealthState]> }> = [];
  points.forEach((p, i) => {
    const run = runs[runs.length - 1];
    if (run && run.state === p[2]) {
      run.points.push(p);
    } else {
      runs.push({ state: p[2], points: i > 0 ? [points[i - 1], p] : [p] });
    }
  });
  const last = points[points.length - 1];
  return (
    <>
      <svg
        viewBox="0 0 1000 100"
        preserveAspectRatio="none"
        className={s.chart}
        style={note ? { height: 'calc(100% - 14px)' } : undefined}
      >
        <title>{`${row.label}: ${last[1]} (${last[2]}) at ${format(last[0], timeZone)}`}</title>
        {row.segments
          .filter((g) => g.state === 'Unknown')
          .map((g) => (
            <rect
              key={g.from}
              x={x(g.from)}
              y={0}
              width={x(g.to) - x(g.from)}
              height={100}
              fill={STATE_COLORS.Unknown}
              opacity={0.15}
            />
          ))}
        {runs.map((r, i) => (
          <g key={i}>
            <polygon
              points={`${x(r.points[0][0])},100 ${r.points.map(xy).join(' ')} ${x(r.points[r.points.length - 1][0])},100`}
              fill={STATE_COLORS[r.state]}
              opacity={0.15}
            />
            <polyline
              points={r.points.map(xy).join(' ')}
              fill="none"
              stroke={STATE_COLORS[r.state]}
              strokeWidth={1.5}
              vectorEffect="non-scaling-stroke"
            />
          </g>
        ))}
        {(['degraded', 'unhealthy'] as const).map((k) =>
          rules[k] ? (
            <line
              key={k}
              x1={0}
              x2={1000}
              y1={y(rules[k]!.threshold)}
              y2={y(rules[k]!.threshold)}
              stroke={STATE_COLORS[k === 'degraded' ? 'Degraded' : 'Unhealthy']}
              strokeWidth={1}
              strokeDasharray="4 4"
              vectorEffect="non-scaling-stroke"
            />
          ) : null
        )}
        {live.length > 1 && (
          <polyline
            points={live.map(([t, v]) => `${x(t).toFixed(1)},${y(v).toFixed(1)}`).join(' ')}
            fill="none"
            stroke={theme.colors.primary.text}
            strokeWidth={1.5}
            vectorEffect="non-scaling-stroke"
          />
        )}
      </svg>
      {note && <div className={s.note}>{note}</div>}
    </>
  );
}

const getStyles = (theme: GrafanaTheme2) => ({
  note: css`
    position: absolute;
    left: 0;
    bottom: 0;
    max-width: 100%;
    overflow: hidden;
    white-space: nowrap;
    text-overflow: ellipsis;
    font-size: ${theme.typography.size.sm};
    color: ${theme.colors.text.secondary};
  `,
  chart: css`
    display: block;
    width: 100%;
    height: 100%;
  `,
});
