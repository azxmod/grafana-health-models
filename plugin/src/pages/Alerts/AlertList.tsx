import React from 'react';
import { css } from '@emotion/css';
import { GrafanaTheme2 } from '@grafana/data';
import { Badge, Text, Tooltip, useStyles2 } from '@grafana/ui';
import {
  SortValue,
  tableEmpty,
  tableGrid,
  tableHead,
  tableHeader,
  tableList,
  tableRow,
} from '../../components/listTable';
import { SortControl, SortHead } from '../../components/SortHead';

import { PlaceholderRows } from '../../components/HomeBox';
import { openInPlace } from '../../components/openInPlace';
import { formatUserTime, userTimeZone } from '../../userTime';
import { FiringAlert, firingFor, formatFired } from '../HealthModels/firing';
import { AlertStatus, AlertStatusBadge } from './AlertStatusBadge';

/** An alert of the history: it has fired, and was resolved at `resolved` (ms), or is still firing (0). */
export interface HistoryAlert extends FiringAlert {
  resolved: number;
  /** How it ended, from the app's events: recovered, resolved (manually), or why its card was closed; none when they don't tell. */
  ending?: string;
}

interface Props {
  alerts: Array<FiringAlert | HistoryAlert>;
  /** Firing: how long each has fired as of `now`. History: when each was resolved. */
  mode: 'firing' | 'history';
  /** When the alerts were read (ms). */
  now: number;
  /** Opens the alert's drawer in place (a click on the row), and the address that does it. */
  onOpen: (alert: FiringAlert | HistoryAlert) => void;
  href: (alert: FiringAlert | HistoryAlert) => string;
  /** The alert's status, the badge of its row. */
  statusOf: (alert: FiringAlert | HistoryAlert) => AlertStatus;
  /** What to say when there are no alerts. */
  empty: string;
  /** Whether the alerts are read yet. */
  ready: boolean;
  /** The tenant to say under the model's name (a model's ID to its tenant's name); none: the models share one tenant. */
  tenantOf?: (modelId: string) => string | undefined;
  /** Without the Model column: the list of one model (its drawer's Alerts tab). */
  withoutModel?: boolean;
  /** The header's sort (the alerts are in its order already). */
  sorting?: SortControl;
}

/** The alert columns' sort keys; the same in the page and in a model's page. */
export const ALERT_SORT_KEYS = ['incident', 'severity', 'status', 'model', 'entity', 'fired', 'last'] as const;

/** What each alert column sorts by: Sev0 first, the status as its word, "Firing for" by the start (the shortest first). */
export function alertSortBy(
  mode: 'firing' | 'history',
  statusOf: (a: FiringAlert | HistoryAlert) => string
): Record<string, (a: FiringAlert | HistoryAlert) => SortValue> {
  return {
    incident: (a) => a.incident,
    severity: (a) => {
      const m = /^sev(\d)$/i.exec(a.severity);
      return m ? Number(m[1]) : 9;
    },
    status: statusOf,
    model: (a) => a.modelName,
    entity: (a) => (a.entity && a.entityName !== a.modelName ? a.entity : ''),
    fired: (a) => a.fired,
    last: (a) => (mode === 'firing' ? (a.fired ? -a.fired : undefined) : 'resolved' in a ? a.resolved : undefined),
  };
}

const COLUMNS = (mode: Props['mode'], withoutModel?: boolean) => [
  { key: 'incident', label: 'Incident' },
  { key: 'severity', label: 'Severity' },
  { key: 'status', label: 'Status' },
  ...(withoutModel ? [] : [{ key: 'model', label: 'Model' }]),
  { key: 'entity', label: 'Entity' },
  { key: 'fired', label: 'Fired' },
  { key: 'last', label: mode === 'firing' ? 'Firing for' : 'Resolved' },
];

/**
 * The alerts as rows in the lists' look: severity, model, entity (Model for an alert of the model itself), when it fired and, for the firing ones, for how
 * long, for the history when it was resolved. The status is a badge (AlertStatusBadge). A click on a row opens the alert's drawer (HandleDrawer).
 */
export function AlertList({
  alerts,
  mode,
  now,
  onOpen,
  href,
  statusOf,
  empty,
  ready,
  withoutModel,
  tenantOf,
  sorting,
}: Props) {
  const s = useStyles2(getStyles);
  const grid = withoutModel ? GRID_ONE_MODEL : GRID;
  const gap = withoutModel ? 8 : undefined;
  const tz = userTimeZone();
  return (
    <div data-testid="alert-list">
      <div className={s.head} data-testid="alert-list-header" style={{ gridTemplateColumns: grid, columnGap: gap }}>
        {COLUMNS(mode, withoutModel).map((c) => (
          <SortHead key={c.key} col={c.key} label={c.label} sorting={sorting} className={s.headCell} />
        ))}
      </div>
      {!ready ? (
        <PlaceholderRows />
      ) : alerts.length === 0 ? (
        <div className={s.empty}>
          <Text color="secondary">{empty}</Text>
        </div>
      ) : (
        <ul className={s.list}>
          {alerts.map((a) => {
            const tenant = tenantOf?.(a.modelId);
            return (
              <li
                key={`${a.modelId}|${a.entityName}|${a.fired}|${a.severity}`}
                className={s.row}
                style={{ gridTemplateColumns: grid, columnGap: gap }}
                data-testid="alert-row"
              >
                <a
                  className={s.cover}
                  href={href(a)}
                  onClick={openInPlace(() => onOpen(a))}
                  aria-label={`Open ${a.modelName} ${a.entity}`.trim()}
                />
                <span data-col="incident">{a.incident ? <Text color="secondary">{`#${a.incident}`}</Text> : null}</span>
                <span data-col="severity">
                  <Badge color={severityColor(a.severity)} text={a.severity || 'Unrated'} />
                </span>
                <span data-col="status">
                  <AlertStatusBadge status={statusOf(a)} />
                </span>
                {!withoutModel && (
                  <span data-col="model" className={s.model}>
                    <Text>{a.modelName}</Text>
                    {tenant && (
                      <div>
                        <Text variant="bodySmall" color="secondary">
                          {tenant}
                        </Text>
                      </div>
                    )}
                  </span>
                )}
                <span data-col="entity" className={s.model}>
                  <Text>{a.entity || a.entityName}</Text>
                </span>
                <span data-col="fired">
                  {a.fired ? (
                    <Tooltip content={formatUserTime(a.fired)}>
                      <span className={s.raised} tabIndex={0}>
                        <Text color="secondary">{formatFired(a.fired, now, tz)}</Text>
                      </span>
                    </Tooltip>
                  ) : null}
                </span>
                <span data-col="last">
                  {mode === 'firing' ? (
                    <Text color="secondary">{a.fired ? firingFor(a.fired, now) : ''}</Text>
                  ) : 'resolved' in a && a.resolved ? (
                    <Text color="secondary">{formatFired(a.resolved, now, tz)}</Text>
                  ) : null}
                </span>
              </li>
            );
          })}
        </ul>
      )}
    </div>
  );
}

/** Azure's Sev0 and Sev1 red, Sev2 orange, the rest blue; the Unrated gray. */
export function severityColor(sev: string): 'red' | 'orange' | 'blue' | 'darkgrey' {
  if (/^sev[01]$/i.test(sev)) {
    return 'red';
  }
  if (/^sev2$/i.test(sev)) {
    return 'orange';
  }
  return /^sev\d$/i.test(sev) ? 'blue' : 'darkgrey';
}

/** The columns, left to right: incident number, severity, status, model, entity, when it fired, how long it has fired / when it was resolved. */
const GRID = '80px 96px 140px minmax(0, 1fr) minmax(0, 1fr) 140px 120px';
/** In a model's page (about 600 px) the columns are narrower and the gaps half, so all of them fit. */
const GRID_ONE_MODEL = '56px 72px 96px minmax(0, 1fr) 112px 112px';

const getStyles = (theme: GrafanaTheme2) => ({
  list: css(tableList()),
  // The column names, as the model list's: small grey text, a weak line under it, the rows' grid
  head: css({ ...tableHeader(theme), gridTemplateColumns: GRID }),
  headCell: css(tableHead(theme)),
  row: css({ ...tableGrid(theme), ...tableRow(theme), gridTemplateColumns: GRID }),
  cover: css({ position: 'absolute', inset: 0, zIndex: 0 }),
  raised: css({ position: 'relative', zIndex: 1 }),
  model: css({ overflow: 'hidden', textOverflow: 'ellipsis', whiteSpace: 'nowrap' }),
  empty: css(tableEmpty(theme)),
});
