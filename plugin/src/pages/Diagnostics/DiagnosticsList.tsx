import React, { useState } from 'react';
import { css } from '@emotion/css';
import { GrafanaTheme2 } from '@grafana/data';
import { locationService } from '@grafana/runtime';
import { Badge, Icon, Text, useStyles2 } from '@grafana/ui';
import { tableGrid, tableHead, tableHeader, tableList, tableRow } from '../../components/listTable';
import { SortControl, SortHead } from '../../components/SortHead';

import { openInPlace } from '../../components/openInPlace';
import { DiagLine, diagLinkUrl } from '../../diagnostics';
import { formatUserTime, userTimeZone } from '../../userTime';
import { formatFired } from '../HealthModels/firing';

const SEVERITY = { critical: 'red', error: 'red', warning: 'orange', info: 'blue' } as const;
const SEVERITY_ICON = {
  critical: 'exclamation-circle',
  error: 'exclamation-circle',
  warning: 'exclamation-triangle',
  info: 'info-circle',
} as const;

/** Where a line is: its own place when it has one (a settings file line), else the model and its entity (once when they are the same). */
export function where(l: DiagLine): string {
  if (l.where) {
    return l.where;
  }
  return l.entity && l.entity !== l.modelName
    ? [l.modelName, l.entity].filter(Boolean).join(' / ')
    : (l.modelName ?? '');
}

/** The list's sortable columns (`?sort=`) and what each sorts by: the severity as its rank, the worst first. */
export const DIAG_SORT_KEYS = ['severity', 'what', 'where', 'since'] as const;
const SEVERITY_RANK = { critical: 0, error: 1, warning: 2, info: 3 } as const;
export const DIAG_SORT: Record<string, (l: DiagLine) => string | number | undefined> = {
  severity: (l) => SEVERITY_RANK[l.severity],
  what: (l) => l.what,
  where: (l) => where(l),
  since: (l) => (l.since ? Date.parse(l.since) : undefined),
};

/**
 * The diagnostic lines in the Teams tab's look: severity, what, where, since and an action link. The lines are in
 * the sort's order already (`sorting` is the header's).
 */
export function DiagnosticsList({ lines, sorting }: { lines: DiagLine[]; sorting?: SortControl }) {
  const s = useStyles2(getStyles);
  const [now] = useState(Date.now);
  const cols = '110px minmax(240px, 3fr) minmax(140px, 1.2fr) 150px 130px';
  const heads: Array<[string, string]> = [
    ['severity', 'Severity'],
    ['what', 'What'],
    ['where', 'Where'],
    ['since', 'Since'],
    ['', ''],
  ];
  return (
    <div data-testid="diagnostics-list">
      <div className={`${s.grid} ${s.header}`} style={{ gridTemplateColumns: cols }}>
        {heads.map(([key, label], i) => (
          <SortHead key={i} col={key || undefined} label={label} sorting={sorting} className={s.head} />
        ))}
      </div>
      <ul className={s.list}>
        {lines.map((l) => (
          <li
            key={l.id}
            className={`${s.grid} ${s.row}`}
            style={{ gridTemplateColumns: cols }}
            data-testid="diagnostic-row"
          >
            <span>
              <Badge
                text={l.severity.charAt(0).toUpperCase() + l.severity.slice(1)}
                color={SEVERITY[l.severity]}
                icon={SEVERITY_ICON[l.severity]}
              />
            </span>
            <span className={s.what}>{l.what}</span>
            <span className={s.clip} title={where(l)}>
              {where(l) || <Text color="secondary">{l.area}</Text>}
            </span>
            <span title={l.since ? formatUserTime(l.since) : undefined}>
              <Text color="secondary">{l.since ? formatFired(Date.parse(l.since), now, userTimeZone()) : ''}</Text>
            </span>
            <span>
              {l.link && (
                <a
                  href={diagLinkUrl(l.link)}
                  onClick={
                    l.link.kind === 'settings'
                      ? undefined
                      : openInPlace(() => locationService.push(diagLinkUrl(l.link!)))
                  }
                >
                  {l.link.label} <Icon name="angle-right" />
                </a>
              )}
            </span>
          </li>
        ))}
      </ul>
    </div>
  );
}

const getStyles = (theme: GrafanaTheme2) => ({
  list: css(tableList()),
  grid: css(tableGrid(theme)),
  row: css(tableRow(theme)),
  header: css(tableHeader(theme)),
  head: css(tableHead(theme)),
  what: css({ wordBreak: 'break-word' }),
  clip: css({ overflow: 'hidden', textOverflow: 'ellipsis', whiteSpace: 'nowrap' }),
});
