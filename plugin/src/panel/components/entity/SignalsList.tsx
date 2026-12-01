import React from 'react';
import { css } from '@emotion/css';
import { DataFrame, dateTimeFormat, GrafanaTheme2 } from '@grafana/data';
import { Icon, useStyles2 } from '@grafana/ui';

import {
  tableEmpty,
  tableGrid,
  tableHead,
  tableHeader,
  tableList,
  tableRow,
  tableStateBar,
} from '../../../components/listTable';
import { STATE_COLORS } from '../../data';
import { plainInfo } from '../drawer/fieldConfig';
import { column } from '../../../frames';

/** One signal of the signals frame (frames_entity.go signalsFrame). */
export interface SignalRow {
  name: string;
  type: string;
  status: string;
  thresholds: string;
  result: string;
  resultInfo: string;
  info: string;
  evaluated?: number;
  error: string;
  /** The signal's query in Explore: only where the model's source has one. */
  exploreUrl: string;
  /** The entity the signal is of, when it is not the picked one: what a folded card shows of the entity it nests. */
  entity: string;
}

/** The frame's rows by column name; a column the frame lacks is empty. */
export function signalRows(frames: DataFrame[] | undefined): SignalRow[] {
  const f = frames?.[0];
  if (!f) {
    return [];
  }
  const col = (name: string) => column(f, name);
  const text = (name: string, i: number) => String(col(name)?.[i] ?? '');
  return Array.from({ length: f.length }, (_, i) => {
    const at = col('Last evaluated')?.[i];
    return {
      name: text('Name', i),
      type: text('Type', i),
      status: text('Status', i),
      thresholds: text('Thresholds (D/U)', i),
      result: text('Result', i),
      resultInfo: text('Result info', i),
      info: text('Info', i),
      evaluated: at === null || at === undefined ? undefined : Number(at),
      error: text('Error', i),
      exploreUrl: text('exploreUrl', i),
      entity: text('Entity', i),
    };
  });
}

/** When a signal was last evaluated: the time today, the day and time before. */
export function evaluatedText(at: number | undefined, timeZone: string, now = Date.now()): string {
  if (at === undefined) {
    return '–';
  }
  const day = (t: number) => dateTimeFormat(t, { format: 'YYYY-MM-DD', timeZone });
  return day(at) === day(now)
    ? dateTimeFormat(at, { format: 'HH:mm:ss', timeZone })
    : dateTimeFormat(at, { format: 'D MMM HH:mm', timeZone });
}

// Name, Type, Status, Thresholds, Result, Last evaluated, Query: the table scrolls sideways below MIN_WIDTH, so no
// column is ever cut
const COLUMNS = 'minmax(150px, 2fr) 120px 96px minmax(110px, 1fr) minmax(90px, 1fr) 96px 28px';
const MIN_WIDTH = 760;
// The drawer's room: no Type and no query icon, so the rest fits its width
const COMPACT_COLUMNS = 'minmax(90px, 2fr) 88px minmax(90px, 1.5fr) minmax(70px, 1fr) 80px';

/**
 * The entity's signals as a list in the plugin's list look (components/listTable.ts): a row per signal with its
 * state bar, name, type, status, thresholds, current value, when it was last evaluated and an icon that opens its query
 * in Explore; the error, when the signal has one, wraps in full under the row. The Info texts are the Name's and the
 * Result's tooltips.
 */
export function SignalsList({
  frames,
  timeZone,
  compact,
}: {
  frames: DataFrame[] | undefined;
  timeZone: string;
  /** The quick-look drawer's columns: the same list without Type and the query icon. */
  compact?: boolean;
}) {
  const s = useStyles2(getStyles);
  const rows = signalRows(frames);
  if (rows.length === 0) {
    return <div className={s.empty}>No signals</div>;
  }
  const template = { gridTemplateColumns: compact ? COMPACT_COLUMNS : COLUMNS };
  return (
    <div className={s.scroll} data-testid="signals-list">
      <div className={s.inner} style={compact ? { minWidth: 0 } : undefined}>
        <div className={`${s.grid} ${s.header}`} style={template}>
          <span>Name</span>
          {!compact && <span>Type</span>}
          <span>Status</span>
          <span>Thresholds (D/U)</span>
          <span className={s.right}>Result</span>
          <span>Last evaluated</span>
          {!compact && <span />}
        </div>
        <ul className={s.list}>
          {rows.map((r, i) => {
            const color = STATE_COLORS[r.status as keyof typeof STATE_COLORS] ?? STATE_COLORS.Unknown;
            return (
              <li key={`${r.name}-${i}`} className={s.row} data-testid="signal-row">
                <span className={s.bar} style={{ background: color }} />
                <div className={s.grid} style={template}>
                  <span
                    className={s.name}
                    title={r.info ? plainInfo(r.info) : r.entity ? `${r.entity} · ${r.name}` : r.name}
                  >
                    {r.entity && <span className={s.entity}>{r.entity} · </span>}
                    {r.name}
                    {r.info && <Icon name="info-circle" size="sm" className={s.info} />}
                  </span>
                  {!compact && (
                    <span className={s.cell} title={r.type}>
                      {r.type}
                    </span>
                  )}
                  <span className={s.cell} style={{ color }}>
                    ● {r.status}
                  </span>
                  <span className={s.cell}>{r.thresholds}</span>
                  <span className={`${s.cell} ${s.right}`} title={r.resultInfo ? plainInfo(r.resultInfo) : undefined}>
                    {r.result}
                    {r.resultInfo && <Icon name="info-circle" size="sm" className={s.info} />}
                  </span>
                  <span className={s.cell}>{evaluatedText(r.evaluated, timeZone)}</span>
                  {!compact && (
                    <span>
                      {r.exploreUrl && (
                        <a
                          href={r.exploreUrl}
                          target="_blank"
                          rel="noreferrer"
                          title="Open the signal's query in Explore"
                          aria-label={`Open the query of ${r.name} in Explore`}
                          className={s.link}
                        >
                          <Icon name="external-link-alt" size="md" />
                        </a>
                      )}
                    </span>
                  )}
                </div>
                {r.error && <div className={s.error}>{r.error}</div>}
              </li>
            );
          })}
        </ul>
      </div>
    </div>
  );
}

const getStyles = (theme: GrafanaTheme2) => ({
  scroll: css({ overflowX: 'auto' }),
  inner: css({ minWidth: MIN_WIDTH }),
  grid: css({ ...tableGrid(theme), gridTemplateColumns: COLUMNS }),
  header: css({ ...tableHeader(theme), ...tableHead(theme), gridTemplateColumns: COLUMNS }),
  list: css(tableList()),
  row: css({ ...tableRow(theme), paddingBottom: 0 }),
  bar: css(tableStateBar(theme)),
  name: css({ overflow: 'hidden', textOverflow: 'ellipsis', whiteSpace: 'nowrap' }),
  entity: css({ color: theme.colors.text.secondary }),
  cell: css({ overflow: 'hidden', textOverflow: 'ellipsis', whiteSpace: 'nowrap' }),
  right: css({ textAlign: 'right' }),
  info: css({ marginLeft: theme.spacing(0.5), color: theme.colors.text.secondary, verticalAlign: 'middle' }),
  link: css({ color: theme.colors.text.link, display: 'inline-flex' }),
  // The error as the source returned it, in full, under the row's cells and selectable
  error: css({
    padding: `0 var(--table-x, ${theme.spacing(2)}) ${theme.spacing(1)}`,
    color: theme.colors.text.secondary,
    fontSize: theme.typography.bodySmall.fontSize,
    whiteSpace: 'pre-wrap',
    overflowWrap: 'anywhere',
    userSelect: 'text',
  }),
  empty: css({ ...tableEmpty(theme), color: theme.colors.text.secondary }),
});
