import React from 'react';
import { css } from '@emotion/css';
import { GrafanaTheme2 } from '@grafana/data';
import { Tooltip, useStyles2 } from '@grafana/ui';

import { STATE_COLORS } from '../../data';
import { changeClusters, format, Mark, Row } from '../historyRows';
import { SignalChart } from '../SignalChart';
import { Scale } from './layout';
import { NoHistoryBand } from './NoHistoryBand';

/** State changes closer together than this share of the range are one marker with their count, like the portal's. */
const CLUSTER_SHARE = 0.02;

interface Props {
  row: Row;
  scale: Scale;
  /** The data annotations on the row's entity. */
  marks: Mark[];
  noHistory: { share: number | undefined; cut: number | undefined };
}

/** The row's time track: a signal's chart, or the bar of its states with maintenance bands, notes and change counts. */
export function TimelineTrack({ row: r, scale, marks, noHistory }: Props) {
  const s = useStyles2(getStyles);
  const { from, to, timeZone, at } = scale;
  const band = <NoHistoryBand share={noHistory.share} cut={noHistory.cut} timeZone={timeZone} />;
  if (r.values) {
    return (
      <div className={s.chartTrack}>
        {band}
        <SignalChart row={r} from={from} to={to} timeZone={timeZone} />
      </div>
    );
  }
  return (
    <div className={s.track}>
      {band}
      <div
        className={s.bar}
        style={r.kind === 'dependencies' && r.segments.length === 0 ? { background: 'transparent' } : undefined}
      >
        {r.segments.map((g) => (
          <span
            key={g.from}
            className={s.segment}
            style={{ left: at(g.from), width: at(from + g.to - g.from), background: STATE_COLORS[g.state] }}
            title={`${g.state} · ${format(g.from, timeZone)} – ${format(g.to, timeZone)}`}
          />
        ))}
      </div>
      {marks
        .filter((m) => m.end !== undefined && m.end > from && m.at < to)
        .map((m, i) => {
          // A region (a maintenance window) is a tinted band over the row, clipped to the range
          const start = Math.max(m.at, from);
          const label = [`${format(m.at, timeZone)} – ${format(m.end!, timeZone)}`, m.text, ...m.tags]
            .filter(Boolean)
            .join('\n');
          const width = at(from + Math.min(m.end!, to) - start);
          return (
            <React.Fragment key={`band-${m.at}-${i}`}>
              <span className={s.band} style={{ left: at(start), width }} aria-hidden />
              <Tooltip content={<div className={s.markText}>{label}</div>}>
                <span
                  role="img"
                  tabIndex={0}
                  aria-label={`Maintenance, ${format(m.at, timeZone)} to ${format(m.end!, timeZone)}: ${m.text}`}
                  className={s.bandHandle}
                  data-testid="maintenance-band"
                  style={{ left: at(start), width }}
                />
              </Tooltip>
            </React.Fragment>
          );
        })}
      {marks
        .filter((m) => m.end === undefined && m.at >= from && m.at <= to)
        .map((m, i) => {
          const label = [format(m.at, timeZone), m.text, ...m.tags].filter(Boolean).join('\n');
          return (
            <Tooltip key={`${m.at}-${i}`} content={<div className={s.markText}>{label}</div>}>
              <span
                role="img"
                tabIndex={0}
                aria-label={`Data annotation, ${format(m.at, timeZone)}: ${m.text}`}
                className={s.mark}
                style={{ left: at(m.at) }}
              />
            </Tooltip>
          );
        })}
      {changeClusters(r.segments, (to - from) * CLUSTER_SHARE).map((c) => (
        <span
          key={c.at}
          className={s.cluster}
          style={{ left: at(c.at) }}
          title={c.changes.map((ch) => `${format(ch.at, timeZone)}  ${ch.from} → ${ch.to}`).join('\n')}
        >
          {c.changes.length}
        </span>
      ))}
    </div>
  );
}

const getStyles = (theme: GrafanaTheme2) => ({
  chartTrack: css`
    position: relative;
    flex: 1;
    height: 56px;
    margin: ${theme.spacing(0.5, 2, 0.5, 0)};
  `,
  track: css`
    position: relative;
    flex: 1;
    display: flex;
    align-items: center;
    height: 28px;
    margin-right: ${theme.spacing(2)};
  `,
  cluster: css`
    position: absolute;
    top: 50%;
    transform: translate(-50%, -50%);
    min-width: 20px;
    padding: 0 ${theme.spacing(0.5)};
    border: 1px solid ${theme.colors.border.strong};
    border-radius: ${theme.shape.radius.default};
    background: ${theme.colors.background.primary};
    font-size: ${theme.typography.bodySmall.fontSize};
    line-height: 18px;
    text-align: center;
    cursor: default;
    /* Above the markers, bands and the no-history stretch (z-index 1): the count stays readable */
    z-index: 2;
  `,
  // A note on the entity: a diamond over the bar, like Grafana's annotation markers
  mark: css`
    position: absolute;
    top: 50%;
    width: 9px;
    height: 9px;
    transform: translate(-50%, -50%) rotate(45deg);
    border: 1px solid ${theme.colors.background.primary};
    background: ${theme.colors.primary.main};
    cursor: default;
    z-index: 1;
  `,
  // A region on the entity (a maintenance window): a tinted band over the whole row, behind the bar
  band: css`
    position: absolute;
    top: 0;
    bottom: 0;
    background: ${theme.colors.primary.transparent};
    border-left: 1px dashed ${theme.colors.primary.border};
    border-right: 1px dashed ${theme.colors.primary.border};
    pointer-events: none;
    z-index: 1;
  `,
  // The band lets the bar's own tooltips through; its tooltip is on a strip along its top edge
  bandHandle: css`
    position: absolute;
    top: 0;
    height: 5px;
    background: ${theme.colors.primary.main};
    opacity: 0.7;
    cursor: default;
    z-index: 1;
  `,
  markText: css`
    white-space: pre-wrap;
    max-width: 360px;
  `,
  bar: css`
    position: relative;
    flex: 1;
    height: 10px;
    border-radius: 5px;
    overflow: hidden;
    background: ${STATE_COLORS.Unknown};
  `,
  segment: css`
    position: absolute;
    top: 0;
    bottom: 0;
  `,
});
