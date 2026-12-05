import React, { Fragment } from 'react';
import { css } from '@emotion/css';
import { DataFrame, GrafanaTheme2 } from '@grafana/data';
import { Icon, TextLink, Tooltip, useStyles2 } from '@grafana/ui';

import { STATE_COLORS, toState } from '../../data';
import { HEALTH_MODEL_ICON } from '../../icons';
import { GraphNode } from '../../types';
import { MAINTENANCE_URL, maintenanceUntilText } from '../../maintenance';
import { LABEL_WIDTH } from '../TimelineRows';

interface Props {
  entity: GraphNode;
  /** The entity query's frame (pkg/datasource/graph frames_entity.go entityFrame). */
  frame?: DataFrame;
  /** A nested model's entity: that model's overview, for the Health model row's View graph and View timeline. */
  nestedUrl?: string;
  /** Where View timeline goes; default: the nested model's overview with its View tab on Timeline (the drawer's). */
  nestedTimelineUrl?: string;
  /** Pairs side by side in columns across the width (the dashboard's entity header), without the name and state rows it already says. */
  compact?: boolean;
}

/**
 * Entity details as one grid, like the portal's pane: the health state colored, links as Grafana text links (the
 * portal's with the external-link icon), the tags as badges (the frame has them as "key : value, …").
 */
export function DetailsSection({ entity, frame, nestedUrl, nestedTimelineUrl, compact }: Props) {
  const s = useStyles2(getStyles);
  const details = detailRows(frame).filter(
    (r) => !compact || (r.property !== 'Display name' && r.property !== 'Health state')
  );
  // A label and its value: two grid cells, or in columns one block of its own
  const pair = (key: string, label: string, value: React.ReactNode) =>
    compact ? (
      <div key={key} className={s.pair}>
        <span className={s.label}>{label}</span>
        <span>{value}</span>
      </div>
    ) : (
      <Fragment key={key}>
        <span className={s.property}>{label}</span>
        <span>{value}</span>
      </Fragment>
    );
  const tags = (details.find((r) => r.property === 'Tags')?.value ?? '')
    .split(', ')
    .filter(Boolean)
    .map((t) => t.replace(' : ', ': '));
  return (
    <div className={compact ? s.columns : s.details}>
      {details
        .filter((r) => r.property !== 'Tags')
        .map((r) =>
          pair(
            r.property,
            r.property,
            r.property === 'Health state' ? (
              <span style={{ color: STATE_COLORS[toState(r.value)] }}>● {r.value}</span>
            ) : r.link ? (
              // The rows' links (entityFrame): resources and workspaces to the Azure portal; linkTitle says where
              <span className={s.linkRow}>
                {/* A nested model's resource is a health model: the model's heart, as in the portal */}
                {entity.nestedModel && r.property === 'Azure resource' && (
                  <Icon name={HEALTH_MODEL_ICON} className={s.modelIcon} />
                )}
                <DetailLink row={r} />
              </span>
            ) : (
              r.value
            )
          )
        )}
      {entity.maintenance &&
        pair(
          'maintenance',
          'Maintenance',
          <TextLink href={MAINTENANCE_URL} inline={false}>
            {maintenanceUntilText(entity.maintenance)}
          </TextLink>
        )}
      {nestedUrl &&
        pair(
          'entities',
          'Entities',
          <span className={s.nested}>
            {entity.nestedEntity && <span>Entity: {entity.nestedEntity}</span>}
            <TextLink href={nestedUrl} inline={false}>
              View graph
            </TextLink>
            {/* The overview's tabs (plugin/dashboards/main.go, row "View") */}
            <TextLink href={nestedTimelineUrl ?? `${nestedUrl}&View-dtab=Timeline`} inline={false}>
              View timeline
            </TextLink>
          </span>
        )}
      {tags.length > 0 &&
        pair(
          'tags',
          'Tags',
          <span className={s.tagList}>
            {tags.map((t) => (
              <span key={t} className={s.tag}>
                {t}
              </span>
            ))}
          </span>
        )}
    </div>
  );
}

export interface DetailRow {
  property: string;
  value: string;
  link: string;
  /** Where the link goes, for its tooltip ("Open in the Azure portal"). */
  linkTitle: string;
}

/** The entity query's Property, Value, link and linkTitle rows (pkg/datasource/graph frames_entity.go entityFrame). */
export function detailRows(f?: DataFrame): DetailRow[] {
  const [property, value, link, linkTitle] = f?.fields ?? [];
  return (property?.values ?? []).map((p, i) => ({
    property: String(p),
    value: String(value?.values[i] ?? ''),
    link: String(link?.values[i] ?? ''),
    linkTitle: String(linkTitle?.values[i] ?? ''),
  }));
}

/** A detail row's link: external (icon, new tab) for absolute URLs, a Grafana link for its own pages (/d/…). */
export function DetailLink({ row }: { row: DetailRow }) {
  const link = (
    <TextLink href={row.link} external={/^https?:\/\//.test(row.link)} inline={false}>
      {row.value}
    </TextLink>
  );
  return row.linkTitle && row.linkTitle !== row.value ? <Tooltip content={row.linkTitle}>{link}</Tooltip> : link;
}

const getStyles = (theme: GrafanaTheme2) => ({
  // Property and value, the portal's spacing; the Property column fits "Dependencies configuration"
  details: css`
    display: grid;
    grid-template-columns: ${LABEL_WIDTH}px 1fr;
    gap: ${theme.spacing(1.5, 2)};
    align-items: start;
    padding: ${theme.spacing(0.5, 1)};
  `,
  // The columns of the dashboard's entity header: each pair a label over its value
  columns: css`
    display: grid;
    grid-template-columns: repeat(auto-fill, minmax(280px, 1fr));
    gap: ${theme.spacing(1.5, 3)};
    padding: ${theme.spacing(0.5, 1)};
  `,
  pair: css`
    display: flex;
    flex-direction: column;
    gap: ${theme.spacing(0.25)};
    min-width: 0;
    word-break: break-word;
  `,
  label: css`
    color: ${theme.colors.text.secondary};
    font-size: ${theme.typography.bodySmall.fontSize};
  `,
  linkRow: css`
    display: inline-flex;
    align-items: center;
    gap: ${theme.spacing(0.75)};
  `,
  modelIcon: css`
    color: ${theme.colors.text.secondary};
  `,
  property: css`
    color: ${theme.colors.text.primary};
  `,
  nested: css`
    display: flex;
    flex-direction: column;
    gap: ${theme.spacing(0.5)};
  `,
  tagList: css`
    display: flex;
    flex-wrap: wrap;
    gap: ${theme.spacing(0.5)};
  `,
  // One color for every tag, like the portal's (Grafana's TagList colors by name: a red tag reads as an alert)
  tag: css`
    padding: ${theme.spacing(0.25, 1)};
    border-radius: ${theme.shape.radius.default};
    background: ${theme.colors.primary.transparent};
    color: ${theme.colors.primary.text};
    font-size: ${theme.typography.bodySmall.fontSize};
  `,
});
