import React from 'react';
import { css } from '@emotion/css';
import { DataFrame, GrafanaTheme2, PanelProps } from '@grafana/data';
import { locationService } from '@grafana/runtime';
import { NoDataView } from './NoDataView';
import { useStyles2 } from '@grafana/ui';

import { STATE_COLORS } from '../data';
import { formatSeconds } from '../daily';
import { HealthGraphOptions } from '../types';
import { columns } from '../../frames';

interface Row {
  name: string;
  title: string;
  objective?: number;
  achieved?: number;
  degraded?: number;
  unhealthy?: number;
  incidents: number;
}

/** The commitments query's frame (pkg/datasource/alerts frames_alerts.go commitmentsFrame) as rows. */
export function objectiveRows(frame?: DataFrame): Row[] {
  if (!frame) {
    return [];
  }
  const num = (v: unknown) => (typeof v === 'number' ? v : undefined);
  const [titles, names, objectives, achieved, degraded, unhealthy, raised] = columns(
    frame,
    'Commitment',
    'name',
    'Health objective',
    'Achieved',
    'Degraded',
    'Unhealthy',
    'Raised alerts'
  );
  return titles.map((t, i) => ({
    name: String(names[i]),
    title: String(t),
    objective: num(objectives[i]),
    achieved: num(achieved[i]),
    degraded: num(degraded[i]),
    unhealthy: num(unhealthy[i]),
    incidents: num(raised[i]) ?? 0,
  }));
}

/** What the graph's cards say: achieved over the objective, "98.99/99.50 %". */
export function objectiveText(r: Pick<Row, 'objective' | 'achieved'>): string {
  if (r.objective === undefined) {
    return '–';
  }
  return r.achieved === undefined
    ? `${r.objective.toFixed(2)} %`
    : `${r.achieved.toFixed(2)}/${r.objective.toFixed(2)} %`;
}

/**
 * The model's commitments over the time range (the panel's Objectives view): the objective as the graph's cards say it,
 * red when below it and green otherwise, then how long each was degraded and unhealthy and its incidents. A name picks
 * the entity.
 */
export function ObjectivesTable({ data, fieldConfig, id }: PanelProps<HealthGraphOptions>) {
  const s = useStyles2(getStyles);
  const rows = objectiveRows(data.series[0]);
  if (!rows.length) {
    return <NoDataView fieldConfig={fieldConfig} id={id} data={data} />;
  }
  const seconds = (v?: number) => (v === undefined ? '–' : formatSeconds(v));
  return (
    <table className={s.table} data-testid="objectives">
      <thead>
        <tr>
          <th>Commitment</th>
          <th className={s.number} style={RIGHT}>
            Degraded
          </th>
          <th className={s.number} style={RIGHT}>
            Unhealthy
          </th>
          <th className={s.number} style={RIGHT}>
            Incidents
          </th>
          <th className={s.number} style={RIGHT}>
            Objective
          </th>
        </tr>
      </thead>
      <tbody>
        {rows.map((r) => {
          const below = r.objective !== undefined && r.achieved !== undefined && r.achieved < r.objective;
          return (
            <tr key={r.name}>
              <td>
                <a
                  href={`?var-entity=${encodeURIComponent(r.name)}`}
                  onClick={(e) => {
                    e.preventDefault();
                    locationService.partial({ 'var-entity': r.name }, false);
                  }}
                >
                  {r.title}
                </a>
              </td>
              <td className={s.number} style={RIGHT}>
                {seconds(r.degraded)}
              </td>
              <td className={s.number} style={RIGHT}>
                {seconds(r.unhealthy)}
              </td>
              <td className={s.number} style={RIGHT}>
                {r.incidents}
              </td>
              <td
                className={s.number}
                style={{ ...RIGHT, color: below ? STATE_COLORS.Unhealthy : STATE_COLORS.Healthy }}
              >
                {objectiveText(r)}
              </td>
            </tr>
          );
        })}
      </tbody>
    </table>
  );
}

const RIGHT = { textAlign: 'right' } as const;

const getStyles = (theme: GrafanaTheme2) => ({
  table: css({
    width: '100%',
    borderCollapse: 'collapse',
    th: {
      textAlign: 'left',
      padding: theme.spacing(0.75, 1),
      fontWeight: theme.typography.fontWeightMedium,
      color: theme.colors.text.secondary,
      borderBottom: `1px solid ${theme.colors.border.weak}`,
    },
    td: { padding: theme.spacing(0.75, 1), borderBottom: `1px solid ${theme.colors.border.weak}` },
    'tbody tr:last-child td': { borderBottom: 'none' },
    a: { color: theme.colors.text.link, cursor: 'pointer', '&:hover': { textDecoration: 'underline' } },
  }),
  number: css({ textAlign: 'right', whiteSpace: 'nowrap', fontVariantNumeric: 'tabular-nums' }),
});
