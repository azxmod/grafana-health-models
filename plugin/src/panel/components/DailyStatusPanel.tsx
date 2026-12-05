import React, { useState } from 'react';
import { SkeletonTimeline } from '../../components/Skeleton';
import { createPortal } from 'react-dom';
import { css, cx } from '@emotion/css';
import { dateTimeFormat, GrafanaTheme2, PanelProps } from '@grafana/data';
import { NoDataView } from './NoDataView';
import { Alert, useStyles2 } from '@grafana/ui';

import { dashboardZone } from '../../dashboardZone';
import { STATE_COLORS } from '../data';
import { axisLabels, DailyRow, DayCell, formatSeconds, isDaily, toDailyRows } from '../daily';
import { HealthGraphOptions } from '../types';
import { cardLinks } from './drawer/links';
import { useFrames } from './drawer/queries';
import { IconSvg } from './InlineIcon';

const CELL_GAP = 2;
/** A row's height: it grows with the panel (the panel's height is the dashboard's, not the rows'), up to this. */
const ROW_MAX = 44;
/** Below this width a day's cell can't hold the wrench: maintenance is a bar along its bottom edge. */
const WRENCH_MIN = 12;

/** The entity names of the Rows: Chosen entities setting (comma or line separated). */
export const chosenEntities = (text: string | undefined) =>
  (text ?? '')
    .split(/[,\n]/)
    .map((n) => n.trim())
    .filter(Boolean);

/**
 * The timeline view's Daily status display: a row per entity (the commitments, or the chosen entities) and a cell per day
 * in the day's worst state. The commitments are the panel's own query (dailyStatus);
 * chosen entities are queried here, as the panel's query can't take the option.
 */
export function DailyStatusPanel({
  options,
  data,
  width,
  height,
  fieldConfig,
  id,
  replaceVariables,
  timeZone,
}: PanelProps<HealthGraphOptions>) {
  const s = useStyles2(getStyles);
  const [hover, setHover] = useState<{ row: DailyRow; day: DayCell; x: number; y: number }>();
  const target = data.request?.targets[0] as { datasource?: { uid?: string }; modelId?: string } | undefined;
  const chosen = options.rows === 'entities';
  const own = chosen || !isDaily(data.series);
  const names = chosenEntities(replaceVariables(options.entities ?? '', {}, 'csv'));
  const noChoice = chosen && names.length === 0;
  const canQuery = !!(target?.datasource?.uid && target.modelId) && !noChoice;
  // With Chosen entities the panel's own dailyStatus query (the commitments) runs as well as this one, because a
  // panel option can't change what the dashboard asks; its answer is not used. The backend serves both from the
  // recorded history, so the second read is cheap.
  const result = useFrames(
    replaceVariables(target?.datasource?.uid ?? ''),
    replaceVariables(target?.modelId ?? ''),
    '',
    data.timeRange,
    0,
    own && canQuery ? [['A', 'dailyStatus']] : [],
    { entities: chosen ? names : [], timezone: dashboardZone(timeZone) }
  );
  const frames = own ? result.data : data.series;
  if (noChoice) {
    return <div className={s.notice}>Choose the entities</div>;
  }
  if (own && canQuery && !result.data && !result.error) {
    return <SkeletonTimeline count={1} />;
  }
  if (!frames?.length && !result.error) {
    return <NoDataView fieldConfig={fieldConfig} id={id} data={data} />;
  }
  const rows = toDailyRows(frames ?? []);
  const { entityLink } = cardLinks(options, replaceVariables);
  const from = data.timeRange.from.valueOf();
  const to = data.timeRange.to.valueOf();
  const date = (t: number) => dateTimeFormat(t, { format: 'MMM D', timeZone });
  const [left, right] = axisLabels(from, to, data.timeRange.raw.to === 'now', date);
  const labelW = Math.max(90, Math.min(220, Math.round(width * 0.3)));
  const dayCount = Math.max(1, ...rows.map((r) => r.days.length));
  const cellW = (width - labelW - 24) / dayCount - CELL_GAP;
  const notices = frames?.[0]?.meta?.notices ?? [];
  return (
    <div className={s.container} style={{ width, height }}>
      {result.error && (
        <Alert severity="error" title="Can't read the daily status">
          {result.error}
        </Alert>
      )}
      {notices.map((n) => (
        <div key={n.text} className={s.notice}>
          {n.text}
        </div>
      ))}
      <div className={s.row}>
        <div style={{ width: labelW }} className={s.fixed} />
        <div className={s.axis} data-testid="daily-axis">
          <span>{left}</span>
          <span className={s.axisLine} />
          <span>{right}</span>
        </div>
      </div>
      {rows.map((r) => (
        <a
          key={r.entity}
          className={cx(s.row, s.dataRow, s.rowLink)}
          data-testid="daily-row"
          href={entityLink({ id: r.entity }) || undefined}
          title={`${r.title}: ${r.state} now`}
        >
          <div className={s.name} style={{ width: labelW }}>
            <span className={s.dot} style={{ background: STATE_COLORS[r.state] }} />
            <span className={s.nameText}>{r.title}</span>
          </div>
          <div className={s.cells} onMouseLeave={() => setHover(undefined)}>
            {r.days.map((d) => (
              <span
                key={d.start}
                className={s.cell}
                data-testid="daily-cell"
                style={{ background: STATE_COLORS[d.state] }}
                onMouseMove={(e) => setHover({ row: r, day: d, x: e.clientX, y: e.clientY })}
              >
                {d.seconds.Maintenance > 0 &&
                  (cellW >= WRENCH_MIN ? (
                    <IconSvg name="wrench" px={Math.min(12, Math.floor(cellW) - 2)} style={{ color: '#fff' }} />
                  ) : (
                    <span className={s.maintenanceBar} />
                  ))}
              </span>
            ))}
          </div>
        </a>
      ))}
      {hover &&
        createPortal(
          <div className={s.tooltip} style={{ left: hover.x + 12, top: hover.y + 12 }} role="tooltip">
            <strong>{dateTimeFormat(hover.day.start, { format: 'ddd, MMM D YYYY', timeZone })}</strong>
            {(['Degraded', 'Unhealthy', 'Unknown', 'Maintenance'] as const).map((k) => (
              <div key={k} className={s.tipRow}>
                <span>{k === 'Maintenance' ? 'In maintenance' : k === 'Unknown' ? 'No data (Unknown)' : k}</span>
                <span>{hover.day.seconds[k] > 0 ? formatSeconds(hover.day.seconds[k]) : '–'}</span>
              </div>
            ))}
          </div>,
          document.body
        )}
    </div>
  );
}

const getStyles = (theme: GrafanaTheme2) => ({
  container: css`
    display: flex;
    flex-direction: column;
    overflow: auto;
    padding: ${theme.spacing(0, 1)};
  `,
  row: css`
    display: flex;
    align-items: center;
    gap: ${theme.spacing(1)};
    min-height: 28px;
  `,
  // The commitments' rows share the panel's height, so a panel taller than its rows has no empty area under them
  dataRow: css`
    flex: 1 1 34px;
    min-height: 34px;
    max-height: ${ROW_MAX}px;
  `,
  fixed: css`
    flex: none;
  `,
  notice: css`
    color: ${theme.colors.text.secondary};
    font-size: ${theme.typography.bodySmall.fontSize};
  `,
  axis: css`
    flex: 1;
    min-width: 0;
    display: flex;
    align-items: center;
    gap: ${theme.spacing(1)};
    color: ${theme.colors.text.secondary};
    font-size: ${theme.typography.bodySmall.fontSize};
    white-space: nowrap;
  `,
  axisLine: css`
    flex: 1;
    height: 1px;
    background: ${theme.colors.border.medium};
  `,
  name: css`
    flex: none;
    display: flex;
    align-items: center;
    gap: ${theme.spacing(1)};
    min-width: 0;
  `,
  // The whole row opens the entity view
  rowLink: css`
    color: ${theme.colors.text.primary};
    &:hover {
      color: ${theme.colors.text.primary};
      background: ${theme.colors.action.hover};
    }
  `,
  nameText: css`
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  `,
  dot: css`
    flex: none;
    width: 8px;
    height: 8px;
    border-radius: 50%;
  `,
  cells: css`
    flex: 1;
    min-width: 0;
    display: flex;
    gap: ${CELL_GAP}px;
    height: 26px;
  `,
  cell: css`
    position: relative;
    flex: 1 1 0;
    min-width: 1px;
    display: flex;
    align-items: center;
    justify-content: center;
    border-radius: 2px;
    overflow: hidden;
  `,
  maintenanceBar: css`
    position: absolute;
    left: 0;
    right: 0;
    bottom: 0;
    height: 3px;
    background: #fff;
    opacity: 0.85;
  `,
  tooltip: css`
    position: fixed;
    z-index: ${theme.zIndex.tooltip};
    min-width: 180px;
    padding: ${theme.spacing(1)};
    background: ${theme.colors.background.elevated};
    border: 1px solid ${theme.colors.border.weak};
    border-radius: ${theme.shape.radius.default};
    box-shadow: ${theme.shadows.z3};
    font-size: ${theme.typography.bodySmall.fontSize};
    pointer-events: none;
  `,
  tipRow: css`
    display: flex;
    justify-content: space-between;
    gap: ${theme.spacing(2)};
  `,
});
