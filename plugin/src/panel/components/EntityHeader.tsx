import React, { useEffect, useRef, useState } from 'react';
import { GrafanaTheme2, PanelProps } from '@grafana/data';
import { locationService } from '@grafana/runtime';
import { Button, LinkButton, useStyles2 } from '@grafana/ui';
import { css } from '@emotion/css';

import { STATE_COLORS } from '../data';
import { cardIcon } from '../icons';
import { reducedImpact } from '../impact';
import { scheduleMaintenanceUrl } from '../../routes';
import { HealthGraphOptions, HealthState } from '../types';
import { IconSvg } from './InlineIcon';
import { DetailLink, detailRows } from './drawer/DetailsSection';
import { headerOf } from './headerRow';

/** What the app's Graph tab adds: its own way to open the model the entity nests, and to schedule maintenance. */
export interface EntityHeaderExtras {
  /** Open model: replaces the dashboard's variable change. */
  onOpenModel?: (modelId: string) => void;
  /** The × (Back to the model); none: no button (the model page's root has nothing to go back to). */
  onClose?: () => void;
  /** Where a model is in the app, for the "Model" fact's link. */
  modelHref?: (modelId: string) => string;
  /** Schedule maintenance for the entity (its name): replaces the link to the Maintenance page. */
  onSchedule?: (entityName: string) => void;
}

/**
 * The entity's header on the Health model dashboard (the panel's Entity header view, over the entityHeader query and
 * the entity query): the title (the entity's icon and name, its state as one badge) with the buttons at the right, then
 * a row of facts, each a value under a small gray label: for a commitment its objective, what it achieved and its
 * incidents, then the impact, the roll-up rule, the resource type (for an entity that nests a model, the model, a
 * link), the Azure resource (its name, the path in a tooltip, a portal link) and the tags. A fact that doesn't apply
 * is left out.
 */
export const EntityHeader: React.FC<PanelProps<HealthGraphOptions> & EntityHeaderExtras> = ({
  data,
  onOpenModel,
  modelHref,
  onSchedule,
  onClose,
}) => {
  const styles = useStyles2(getStyles);
  // The buttons show their labels while the title row has room for them, else only their icons (the titles say what
  // they do): measured from the row, and left again when it grows back to the width the labels needed
  const h = headerOf(data.series);
  const hasHeader = !!h;
  const titleRef = useRef<HTMLDivElement>(null);
  const needed = useRef(0);
  const [measured, setCompact] = useState(false);
  const compact = measured;
  useEffect(() => {
    const el = titleRef.current;
    if (!el) {
      return;
    }
    const check = () => {
      const cut = Math.max(
        el.scrollWidth - el.clientWidth,
        (el.querySelector('h4')?.scrollWidth ?? 0) - (el.querySelector('h4')?.clientWidth ?? 0)
      );
      setCompact((was) => {
        if (was) {
          return el.clientWidth < needed.current;
        }
        if (cut > 0) {
          needed.current = el.clientWidth + cut;
          return true;
        }
        return false;
      });
    };
    const observer = new ResizeObserver(check);
    observer.observe(el);
    return () => observer.disconnect();
  }, [hasHeader]);
  if (!h) {
    return null;
  }
  const state = (h.state in STATE_COLORS ? h.state : 'Unknown') as HealthState;
  const rows = detailRows(data.series.find((f) => f.name === 'entity'));
  const row = (name: string) => rows.find((r) => r.property === name);
  const tags = (row('Tags')?.value ?? '')
    .split(', ')
    .filter(Boolean)
    .map((t) => t.replace(' : ', ': '));
  // The model a nested entity is in, or the one an entity nests: where Open its model goes
  const opensModel = h.nestedModel ?? (h.nested ? h.modelId : undefined);
  const met = h.objective !== undefined && h.achieved !== undefined ? h.achieved >= h.objective : undefined;
  // The nested model by the title of the entity that stands for it
  const modelLabel = h.name || h.nestedModelName || h.nestedModel;
  const openModel = () =>
    opensModel &&
    (onOpenModel
      ? onOpenModel(opensModel)
      : locationService.partial({ 'var-model': opensModel, 'var-entity': '$__all' }, false));
  // As the graph's cards say it: achieved over the objective, red below it
  const objective =
    h.objective === undefined
      ? undefined
      : (() => {
          const text =
            h.achieved !== undefined
              ? `${h.achieved.toFixed(2)}/${h.objective.toFixed(2)} %`
              : `${h.objective.toFixed(2)} %`;
          return (
            <span
              style={{ color: met === undefined ? undefined : met ? STATE_COLORS.Healthy : STATE_COLORS.Unhealthy }}
            >
              {text}
            </span>
          );
        })();
  // The Azure resource by its name (the path in the tooltip), else a workspace: the first resource row the entity has
  const resource = ['Azure resource', 'Log Analytics workspace', 'Azure Monitor workspace'].map(row).find(Boolean);
  const path = resource?.value;
  const resourceName = path?.split('/').filter(Boolean).pop() ?? '';
  const none = '–';
  const facts: Array<{ label: string; value: React.ReactNode; title?: string; span?: number }> = [
    // (undefined entries are dropped below)
    // Only a commitment has an objective and counts incidents
    ...(h.commitment ? [{ label: 'Objective', value: objective ?? none }] : []),
    ...(h.commitment ? [{ label: 'Incidents', value: h.incidents }] : []),
    // Only a Limited or Suppressed impact is worth a fact: Standard is the line as it is
    ...(reducedImpact(row('Impact')?.value)
      ? [{ label: 'Impact', value: row('Impact')?.value, title: row('Impact')?.value }]
      : []),
    {
      label: 'Roll-up',
      value: row('Dependencies configuration')?.value ?? none,
      title: row('Dependencies configuration')?.value,
    },
    h.nestedModel
      ? {
          label: 'Model',
          value: (
            <a
              className={styles.link}
              href={modelHref?.(h.nestedModel) ?? '#'}
              onClick={(e) => {
                if (!e.metaKey && !e.ctrlKey && e.button === 0) {
                  e.preventDefault();
                  openModel();
                }
              }}
            >
              {modelLabel}
            </a>
          ),
          title: h.nestedModelName,
        }
      : h.type
        ? { label: 'Resource type', value: h.type, title: h.type }
        : undefined,
    // The resource and workspace only where the model's source has them (Azure)
    ...(h.resources && resource
      ? [
          {
            label: resource?.property ?? 'Azure resource',
            span: 2,
            value: resource ? (
              resource.link ? (
                <DetailLink row={{ ...resource, value: resourceName, linkTitle: path ?? '' }} />
              ) : (
                resourceName
              )
            ) : (
              none
            ),
            title: path,
          },
        ]
      : []),
    ...(tags.length > 0
      ? [
          {
            label: 'Tags',
            span: 2,
            value: (
              <span className={styles.tags}>
                {tags.map((t) => (
                  <span key={t} className={styles.tag}>
                    {t}
                  </span>
                ))}
              </span>
            ),
          },
        ]
      : []),
  ].filter((f): f is NonNullable<typeof f> => !!f);
  return (
    <div className={styles.container} data-testid="entity-header">
      <div ref={titleRef} className={styles.title}>
        <>
          <span className={styles.icon}>
            <IconSvg name={cardIcon(h.typeIcon, h.icon, false)} px={20} />
          </span>
          <h4 className={styles.name}>{h.name}</h4>
          <span className={styles.badge} style={{ color: STATE_COLORS[state] }}>
            ● {state}
          </span>
        </>
        <div className={styles.buttons}>
          {h.modelId && h.entityName && onSchedule && (
            <Button
              variant="secondary"
              size="sm"
              icon="wrench"
              fill="outline"
              title="Schedule maintenance"
              onClick={() => onSchedule(h.entityName!)}
            >
              <span className={compact ? styles.btnHidden : undefined}>Schedule maintenance</span>
            </Button>
          )}
          {h.modelId && h.entityName && !onSchedule && (
            <LinkButton
              variant="secondary"
              size="sm"
              icon="wrench"
              fill="outline"
              title="Schedule maintenance"
              href={scheduleMaintenanceUrl(h.modelId, h.entityName)}
            >
              <span className={compact ? styles.btnHidden : undefined}>Schedule maintenance</span>
            </LinkButton>
          )}
          {h.resourceUrl && (
            <LinkButton
              variant="secondary"
              size="sm"
              icon="external-link-alt"
              fill="outline"
              title="Azure resource"
              href={h.resourceUrl}
              target="_blank"
            >
              <span className={compact ? styles.btnHidden : undefined}>Azure resource</span>
            </LinkButton>
          )}
          {opensModel && (
            <Button variant="secondary" size="sm" icon="sitemap" fill="outline" title="Open model" onClick={openModel}>
              <span className={compact ? styles.btnHidden : undefined}>Open model</span>
            </Button>
          )}
          {onClose && (
            <Button
              variant="secondary"
              size="sm"
              icon="times"
              fill="outline"
              title="Back to the model"
              aria-label="Back to the model"
              data-testid="entity-header-close"
              onClick={onClose}
            />
          )}
        </div>
      </div>
      {
        <div className={styles.facts}>
          {facts.map((f) => (
            <div key={f.label} className={styles.fact} style={{ gridColumn: `span ${f.span ?? 1}` }}>
              <span className={styles.label}>{f.label}</span>
              <span className={styles.value} title={f.title}>
                {f.value}
              </span>
            </div>
          ))}
        </div>
      }
    </div>
  );
};

const getStyles = (theme: GrafanaTheme2) => ({
  container: css({
    display: 'flex',
    flexDirection: 'column',
    gap: theme.spacing(1.5),
    padding: theme.spacing(0.5, 1),
    overflow: 'auto',
    height: '100%',
  }),
  title: css({ display: 'flex', alignItems: 'center', gap: theme.spacing(1.5) }),
  icon: css({ display: 'inline-flex', color: theme.colors.text.secondary }),
  name: css({ margin: 0, minWidth: 0, overflow: 'hidden', textOverflow: 'ellipsis', whiteSpace: 'nowrap' }),
  link: css({ color: theme.colors.text.link, ':hover': { textDecoration: 'underline' } }),
  badge: css({ fontWeight: theme.typography.fontWeightMedium }),
  buttons: css({ display: 'flex', gap: theme.spacing(1), marginLeft: 'auto', flex: 'none' }),
  btnHidden: css({ display: 'none' }),
  // The slots: equal columns in a fixed order, so a fact that wraps sits under the columns above; the long ones take two
  facts: css({
    display: 'grid',
    gridTemplateColumns: 'repeat(auto-fill, minmax(140px, 1fr))',
    gap: theme.spacing(0.5, 3),
  }),
  fact: css({ display: 'flex', flexDirection: 'column', gap: theme.spacing(0.25), minWidth: 0 }),
  value: css({ overflow: 'hidden', textOverflow: 'ellipsis', whiteSpace: 'nowrap', minWidth: 0 }),
  label: css({ color: theme.colors.text.secondary, fontSize: theme.typography.bodySmall.fontSize }),
  tags: css({ display: 'flex', flexWrap: 'wrap', gap: theme.spacing(0.5), whiteSpace: 'normal' }),
  // One color for every tag, like the portal's
  tag: css({
    padding: theme.spacing(0.25, 1),
    borderRadius: theme.shape.radius.default,
    background: theme.colors.primary.transparent,
    color: theme.colors.primary.text,
    fontSize: theme.typography.bodySmall.fontSize,
  }),
});
