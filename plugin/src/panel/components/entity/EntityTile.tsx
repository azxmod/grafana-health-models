import React, { useMemo } from 'react';
import { css } from '@emotion/css';
import { DataFrame, GrafanaTheme2, LoadingState, PanelProps, TimeRange } from '@grafana/data';
import { PanelRenderer } from '@grafana/runtime';
import { Alert, Tab, TabsBar, useStyles2 } from '@grafana/ui';

import { SkeletonRows } from '../../../components/Skeleton';
import { HealthGraphOptions } from '../../types';
import { EntityHeader } from '../EntityHeader';
import { TimelineRows } from '../TimelineRows';
import { useNested } from '../useNested';
import { AnnotationNotes } from '../drawer/AnnotationNotes';
import { NONE, RESOURCE_HEALTH, withConfig } from '../drawer/fieldConfig';
import { rows, useWidth } from '../drawer/queries';
import { IncidentsList } from './IncidentsList';
import { SignalsList, signalRows } from './SignalsList';
import { EntityTabId, useEntityTab } from './useEntityTab';
import { useEntityData } from './useEntityData';
import { custom } from '../../../frames';

interface Props {
  dsUid: string;
  modelId: string;
  /** The picked entity: its ID in the graph (a nested model's by its path). */
  entity: string;
  /** The time range the tabs show; the tile reads again when it changes. */
  timeRange: TimeRange;
  timeZone: string;
  /** Reads again when it changes (the dashboard's Refresh). */
  run?: unknown;
  /** Open model, for an entity that nests one, and where that is (the model page's way; the dashboard changes its variable). */
  onOpenModel?: (modelId: string) => void;
  modelHref?: (modelId: string) => string;
  /** Schedule maintenance for the entity (its name); none: the link to the Maintenance page. */
  onSchedule?: (entityName: string) => void;
  /** The × (Back to the model). */
  onClose?: () => void;
  /** The height the tile fills, its tab's content scrolling inside; none: as tall as the content. */
  height?: number;
  /** Draw the tile's own box (the model page); the dashboard's panel is the box. */
  box?: boolean;
}

/** The timeline's frames before they are read: one constant, so the rows don't start over. */
const EMPTY: DataFrame[] = [];

/** The height of the last tile drawn: a tile still reading is as tall. */
let lastHeight: number | undefined;

/**
 * The picked entity's details as one tile, on the Health model dashboard (the panel's Entity view) and on the model
 * page's Graph tab: the header (icon, name, state, the buttons at the right, the facts under them), the tabs Timeline,
 * Signals, Incidents, Data annotations and Resource Health (a tab only where the entity and its model's source have
 * it), and the picked tab's content filling the rest with no box of its own. The tab is in the address
 * (`entityTab`, useEntityTab). Every part is read on its own (useEntityData): one that fails shows its error in its
 * place and the others still show.
 */
export function EntityTile({
  dsUid,
  modelId,
  entity,
  timeRange,
  timeZone,
  run,
  onOpenModel,
  modelHref,
  onSchedule,
  onClose,
  height,
  box,
}: Props) {
  const s = useStyles2(getStyles);
  const range = useMemo(
    () => ({ from: String(timeRange.from.valueOf()), to: String(timeRange.to.valueOf()) }),
    [timeRange]
  );
  const nested = useNested(dsUid, range);
  const { data, loading } = useEntityData(dsUid, modelId, entity, range, run);
  const [tab, setTab] = useEntityTab();
  const [ref, width] = useWidth();
  const frames = data?.frames;
  const errors = data?.errors ?? {};

  const tabs: Array<{ id: EntityTabId; label: string }> = frames
    ? [
        { id: 'timeline', label: 'Timeline' },
        // Only an entity that has signals
        ...(signalRows(frames.signals).length > 0 || errors.signals
          ? [{ id: 'signals' as const, label: 'Signals' }]
          : []),
        { id: 'incidents', label: 'Incidents' },
        ...(data?.features.includes('annotations') ? [{ id: 'annotations' as const, label: 'Data annotations' }] : []),
        ...(frames.resourceHealth || errors.resourceHealth
          ? [{ id: 'resourceHealth' as const, label: 'Resource Health' }]
          : []),
      ]
    : [];
  const open = tabs.find((t) => t.id === tab) ?? tabs[0];

  // Without the header and the entity there is nothing to show the rest on
  const headError = errors.header ?? errors.entity;
  if (headError !== undefined && !loading) {
    return (
      <Alert severity="error" title="Can't read the entity">
        {headError}
      </Alert>
    );
  }
  if (!frames) {
    // As tall as the last tile was, so what is below does not jump when the next entity arrives
    return (
      <div style={{ minHeight: height ?? lastHeight }}>
        <SkeletonRows count={3} />
      </div>
    );
  }
  // The header takes a panel's props; it reads only the data
  const header = {
    data: { state: LoadingState.Done, series: [...(frames.header ?? []), ...(frames.entity ?? [])], timeRange },
  } as unknown as PanelProps<HealthGraphOptions>;
  const health = {
    state: LoadingState.Done,
    series: withConfig(frames.resourceHealth ?? [], RESOURCE_HEALTH),
    timeRange,
  };
  // The Resource Health answer says when Azure has none for the resource's type (the frame's meta)
  const unsupported = (frames.resourceHealth ?? []).some((f) => custom(f).unsupported);
  const failed = (id: string, title: string) =>
    errors[id] !== undefined && (
      <Alert severity="error" title={title}>
        {errors[id]}
      </Alert>
    );
  return (
    <div
      className={`${s.tile} ${box ? s.box : ''} ${loading ? s.loading : ''}`}
      style={height ? { height } : undefined}
      data-testid="entity-tile"
      aria-busy={loading}
      ref={(el) => {
        if (el && !height) {
          lastHeight = el.offsetHeight;
        }
      }}
    >
      <div className={s.head}>
        <EntityHeader
          {...header}
          onOpenModel={onOpenModel}
          modelHref={modelHref}
          onSchedule={onSchedule}
          onClose={onClose}
        />
      </div>
      <div className={s.tabs}>
        <TabsBar>
          {tabs.map((t) => (
            <Tab
              key={t.id}
              label={t.label}
              active={t.id === open?.id}
              onChangeTab={() => setTab(t.id)}
              data-testid={`entity-tab-${t.id}`}
            />
          ))}
        </TabsBar>
      </div>
      <div
        className={`${s.content} ${open?.id === 'signals' || open?.id === 'incidents' ? s.list : ''}`}
        ref={ref}
        data-testid={`entity-tab-content-${open?.id}`}
      >
        {open?.id === 'timeline' &&
          (failed('timeline', "Can't read the timeline") || (
            <TimelineRows
              legend={false}
              {...nested}
              scope={`${modelId}|${entity}|${String(timeRange.raw.from)}|${String(timeRange.raw.to)}`}
              own={{ modelId, entity }}
              frames={frames.timeline ?? EMPTY}
              annotations={frames.annotations ?? []}
              timeRange={timeRange}
              timeZone={timeZone}
            />
          ))}
        {open?.id === 'signals' &&
          (failed('signals', "Can't read the signals") || <SignalsList frames={frames.signals} timeZone={timeZone} />)}
        {open?.id === 'incidents' &&
          (failed('alerts', "Can't read the incidents") || (
            <IncidentsList frames={frames.alerts} timeZone={timeZone} />
          ))}
        {open?.id === 'annotations' &&
          (failed('annotations', "Can't read the data annotations") || (
            <AnnotationNotes frames={frames.annotations as DataFrame[]} timeZone={timeZone} />
          ))}
        {open?.id === 'resourceHealth' &&
          (failed('resourceHealth', "Can't read Resource Health") ||
            (unsupported ? (
              <span className={s.none}>Resource Health doesn&apos;t cover this resource type</span>
            ) : rows(health) > 0 ? (
              <PanelRenderer
                title="Resource Health events"
                pluginId="table"
                data={health}
                width={Math.max(width, 300)}
                height={Math.min(rows(health), 10) * 33 + 44}
                options={{ cellHeight: 'sm' }}
                fieldConfig={NONE}
                timeZone={timeZone}
              />
            ) : (
              <span className={s.none}>No Resource Health events</span>
            )))}
      </div>
    </div>
  );
}

const getStyles = (theme: GrafanaTheme2) => ({
  tile: css({ display: 'flex', flexDirection: 'column', minHeight: 0, minWidth: 0 }),
  box: css({
    border: `1px solid ${theme.colors.border.weak}`,
    borderRadius: theme.shape.radius.default,
    background: theme.colors.background.primary,
  }),
  head: css({ flex: 'none', padding: theme.spacing(1.5, 2, 1) }),
  tabs: css({ flex: 'none', padding: theme.spacing(0, 2) }),
  // The tab's content fills the rest, no box of its own; the lists' first column starts at the tile's padding
  content: css({
    flex: '1 1 auto',
    minHeight: 0,
    overflow: 'auto',
    padding: theme.spacing(1, 2, 2),
    '[role="grid"]': { '--rdg-border-color': 'transparent' },
  }),
  // The lists pad their own rows (the state bar stands in the tile's padding)
  list: css({ padding: theme.spacing(0, 0, 1) }),
  loading: css({ opacity: 0.6, transition: 'opacity 0.2s 0.1s' }),
  none: css({ color: theme.colors.text.secondary }),
});
