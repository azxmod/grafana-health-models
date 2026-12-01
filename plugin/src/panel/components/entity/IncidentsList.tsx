import React from 'react';
import { css } from '@emotion/css';
import { DataFrame, dateTimeFormat, GrafanaTheme2 } from '@grafana/data';
import { config, locationService } from '@grafana/runtime';
import { useStyles2 } from '@grafana/ui';

import { alertUrl } from '../../../routes';
import { tableEmpty, tableGrid, tableHead, tableHeader, tableList, tableRow } from '../../../components/listTable';
import { column } from '../../../frames';

/** One incident of the alerts frame. */
export interface IncidentRow {
  incident?: number;
  severity: string;
  fired: number;
  resolved?: number;
  ending: string;
  description: string;
  /** The incident in the app's alert drawer. */
  href: string;
}

const ENDINGS: Record<string, string> = { recovered: 'Recovered', resolved: 'Resolved manually', paused: 'Paused' };

/** How an incident ended, as the Alerts page's status badge says it; empty while it is open. */
export const endingText = (ending: string) => (ending ? (ENDINGS[ending] ?? 'Closed') : '');

/** The frame's rows (the alerts query's), newest as the datasource sends them. */
export function incidentRows(frames: DataFrame[] | undefined): IncidentRow[] {
  const f = frames?.[0];
  if (!f) {
    return [];
  }
  const col = (name: string) => column(f, name);
  const opt = (name: string, i: number) => {
    const v = col(name)?.[i];
    return v === null || v === undefined || v === '' ? undefined : Number(v);
  };
  return Array.from({ length: f.length }, (_, i) => {
    const text = (name: string) => String(col(name)?.[i] ?? '');
    const fired = opt('Fired', i) ?? 0;
    const firedMs = opt('firedMs', i) ?? fired;
    return {
      incident: opt('Incident', i),
      severity: text('Severity'),
      fired,
      resolved: opt('Resolved', i),
      ending: text('Ending'),
      description: text('Description'),
      href: alertUrl(text('modelId'), text('entityName'), firedMs),
    };
  });
}

const SEVERITY_COLORS: Record<string, string> = {
  Sev0: '#F2495C',
  Sev1: '#FF7383',
  Sev2: '#FFBF00',
  Sev3: '#8AB8FF',
  Sev4: '#8E8E8E',
};
const COLUMNS = '70px 80px 140px 140px minmax(120px, 160px) minmax(160px, 1fr)';
const MIN_WIDTH = 760;

/** The entity's incidents in the plugin's list look; a click on the Fired time opens the incident's drawer. */
export function IncidentsList({ frames, timeZone }: { frames: DataFrame[] | undefined; timeZone: string }) {
  const s = useStyles2(getStyles);
  const rows = incidentRows(frames);
  if (rows.length === 0) {
    return <div className={s.empty}>No incidents</div>;
  }
  const time = (at?: number) => (at === undefined ? '–' : dateTimeFormat(at, { format: 'D MMM HH:mm', timeZone }));
  return (
    <div className={s.scroll} data-testid="incidents-list">
      <div className={s.inner}>
        <div className={s.header}>
          <span>Incident</span>
          <span>Severity</span>
          <span>Fired</span>
          <span>Resolved</span>
          <span>Ending</span>
          <span>Description</span>
        </div>
        <ul className={s.list}>
          {rows.map((r, i) => (
            <li key={`${r.fired}-${i}`} className={`${s.row} ${s.grid}`} data-testid="incident-row">
              <span className={s.cell}>{r.incident === undefined ? '' : `#${r.incident}`}</span>
              <span className={s.cell} style={{ color: SEVERITY_COLORS[r.severity] }}>
                {r.severity}
              </span>
              <a
                className={s.link}
                href={`${config.appSubUrl}${r.href}`}
                title="Open the incident"
                onClick={(e) => {
                  if (!e.metaKey && !e.ctrlKey && e.button === 0) {
                    e.preventDefault();
                    locationService.push(r.href);
                  }
                }}
              >
                {time(r.fired)}
              </a>
              <span className={s.cell}>{time(r.resolved)}</span>
              <span className={s.cell}>{endingText(r.ending) || '–'}</span>
              <span className={s.wrap}>{r.description || '–'}</span>
            </li>
          ))}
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
  row: css(tableRow(theme)),
  cell: css({ overflow: 'hidden', textOverflow: 'ellipsis', whiteSpace: 'nowrap' }),
  wrap: css({ overflowWrap: 'anywhere', color: theme.colors.text.secondary }),
  link: css({ color: theme.colors.text.link, ':hover': { textDecoration: 'underline' } }),
  empty: css({ ...tableEmpty(theme), color: theme.colors.text.secondary }),
});
