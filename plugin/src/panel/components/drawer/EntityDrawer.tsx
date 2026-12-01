import React, { useState } from 'react';
import { SkeletonDetails } from '../../../components/Skeleton';
import { css, cx, injectGlobal } from '@emotion/css';
import { GrafanaTheme2, rangeUtil, TimeRange } from '@grafana/data';
import { config, locationService } from '@grafana/runtime';
import { Alert, Button, Drawer, LinkButton, RefreshPicker, TimeRangePicker, useStyles2 } from '@grafana/ui';

import { shiftRange, urlRange, zoomOutRange } from '../../timeRange';
import { useSavedNote } from '../../../components/SavedNote';
import { GraphNode } from '../../types';
import { Section } from '../../../components/Section';
import { cardIcon } from '../../icons';
import { IconSvg } from '../InlineIcon';
import { DetailsSection } from './DetailsSection';
import { HistorySection } from './HistorySection';
import { MaintenanceForm } from '../../../components/maintenance/MaintenanceForm';
import { ScheduleMaintenance } from './ScheduleMaintenance';
import { SignalsSection, SignalsSkeleton } from './SignalsSection';
import { useFrames, useWidth } from './queries';

interface Props {
  entity: GraphNode;
  /** The graph's datasource and model: the drawer queries the same ones. */
  datasource: string;
  modelId: string;
  timeRange: TimeRange;
  timeZone: string;
  /** The entity's own page, for the drawer's link; none: no link. */
  entityUrl?: string;
  /** A nested model's entity: that model's overview, for the Health model row's View graph and View timeline. */
  nestedUrl?: string;
  onClose: () => void;
}

/**
 * A quick look at an entity in a drawer next to the graph: its details, its own state over the time range as one row
 * (the model lists' state strip) and its signals with their state and current value (the entity view's queries and field
 * config, fieldConfig.ts, drawn by Grafana's table). The dashboard has the rest: the timeline, incidents and data
 * annotations. One component per section: DetailsSection, HistorySection, SignalsSection. The header has
 * the dashboard's time picker and Refresh: the picker sets the dashboard's range and time zone (through the URL: a
 * panel can't reach the dashboard's scene objects), Refresh runs the drawer's queries again.
 */
export function EntityDrawer({
  entity,
  datasource,
  modelId,
  timeRange,
  timeZone,
  entityUrl,
  nestedUrl,
  onClose,
}: Props) {
  const s = useStyles2(getStyles);
  // Refresh: a relative range evaluated again, until the dashboard's range changes
  const [refreshed, setRefreshed] = useState<{ base: TimeRange; range: TimeRange; count: number }>();
  const range = refreshed?.base === timeRange ? refreshed.range : timeRange;
  const refresh = () =>
    setRefreshed({
      base: timeRange,
      range: rangeUtil.convertRawToRange(timeRange.raw, timeZone),
      count: (refreshed?.count ?? 0) + 1,
    });
  const setRange = (r: TimeRange) => locationService.partial(urlRange(r));
  const run = refreshed?.count ?? 0;
  const frames = useFrames(datasource, modelId, entity.id, range, run, [
    ['details', 'entity'],
    ['signals', 'signals'],
  ]);
  const history = useFrames(datasource, modelId, entity.id, range, run, [['history', 'entityHistory']]);
  const [ref, width] = useWidth();
  // The maintenance form shown in place of the entity, with the outcome of the last save
  const [scheduling, setScheduling] = useState(false);
  const saved = useSavedNote();
  const [warning, setWarning] = useState<string>();

  return (
    <Drawer
      title={
        // The title and subtitle as the Drawer draws them, with the dashboard's time controls on the right
        <div className={s.header}>
          <div className={s.titles}>
            <div className={s.titleRow}>
              <span className={s.titleIcon}>
                <IconSvg name={cardIcon(entity.typeIcon, entity.icon, !!entity.root)} px={18} />
              </span>
              <h3 className={s.title} title={entity.id}>
                Entity: {entity.title}
              </h3>
            </div>
            <div className={s.subtitle}>
              {entityUrl && (
                <LinkButton href={entityUrl} variant="secondary" size="sm" icon="external-link-alt" fill="outline">
                  Open in dashboard
                </LinkButton>
              )}
              <ScheduleMaintenance role={config.bootData.user.orgRole} onClick={() => setScheduling(true)} />
            </div>
          </div>
          <div className={cx(s.controls, TIME_CONTROLS)}>
            <TimeRangePicker
              value={range}
              timeZone={timeZone}
              onChange={setRange}
              onMoveBackward={() => setRange(shiftRange(range, -1))}
              onMoveForward={() => setRange(shiftRange(range, 1))}
              onZoom={() => setRange(zoomOutRange(range))}
              onChangeTimeZone={(timezone) => locationService.partial({ timezone })}
              isOnCanvas
            />
            <RefreshPicker
              noIntervalPicker
              text="Refresh"
              tooltip="Refresh"
              onRefresh={refresh}
              onIntervalChanged={() => {}}
              isOnCanvas
            />
          </div>
        </div>
      }
      size="md"
      onClose={onClose}
    >
      {scheduling && (
        <div>
          <Button variant="secondary" fill="text" icon="arrow-left" onClick={() => setScheduling(false)}>
            Back
          </Button>
          <h4 className={s.heading}>
            {entity.root ? 'Schedule maintenance for all entities' : 'Schedule maintenance'}
          </h4>
          <MaintenanceForm
            dsUid={datasource}
            initialModel={modelId}
            initialEntity={entity.root ? undefined : entity.id}
            onCancel={() => setScheduling(false)}
            onSaved={(w) => {
              if (w.warning) {
                setWarning(w.warning);
              } else {
                setWarning(undefined);
                saved.show('Saved');
              }
              setScheduling(false);
            }}
          />
        </div>
      )}
      <div ref={ref} className={s.noBorders} hidden={scheduling}>
        {saved.note}
        {warning && <Alert severity="warning" title={warning} onRemove={() => setWarning(undefined)} />}
        {frames.error && (
          <Alert severity="error" title="Can't read the entity">
            {frames.error}
          </Alert>
        )}
        {!frames.data && !frames.error && (
          <>
            <Section title="Entity details">
              <SkeletonDetails rows={5} />
            </Section>
            <HistorySection range={range} />
            <SignalsSkeleton />
          </>
        )}
        {frames.data && width > 0 && (
          <>
            <Section title="Entity details">
              <DetailsSection
                entity={entity}
                frame={frames.data.find((f) => f.refId === 'details')}
                nestedUrl={nestedUrl}
              />
            </Section>
            <HistorySection data={history.data} error={history.error} range={range} />
            <SignalsSection data={frames.data} timeZone={timeZone} />
          </>
        )}
      </div>
    </Drawer>
  );
}

// Grafana's Drawer leaves a transform on its wrapper, which makes position: fixed relative to the drawer, so the time
// picker's time zone list would open off-screen. No transform while the picker is open (its content is a section).
const TIME_CONTROLS = 'azxmod-entity-drawer-time-controls';
injectGlobal({ [`.rc-drawer-content-wrapper:has(.${TIME_CONTROLS} section)`]: { transform: 'none !important' } });

const getStyles = (theme: GrafanaTheme2) => ({
  // The Drawer's own header layout, the time controls clear of its close button
  header: css`
    display: flex;
    align-items: flex-start;
    justify-content: space-between;
    gap: ${theme.spacing(2)};
    padding-right: ${theme.spacing(4)};
  `,
  titles: css`
    min-width: 0;
  `,
  titleRow: css`
    display: flex;
    align-items: center;
    gap: ${theme.spacing(1)};
    margin: 0 0 ${theme.spacing(1)};
    min-width: 0;
  `,
  titleIcon: css`
    display: inline-flex;
    flex: none;
  `,
  title: css`
    margin: 0;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  `,
  controls: css`
    display: flex;
    gap: ${theme.spacing(1)};
    flex: none;
  `,
  subtitle: css`
    display: flex;
    align-items: center;
    gap: ${theme.spacing(2)};
    color: ${theme.colors.text.secondary};
  `,
  // The tables without their grid lines, like the portal's pane (the table sets the color on its grid)
  noBorders: css`
    display: flex;
    flex-direction: column;
    gap: ${theme.spacing(2)};
    [role='grid'] {
      --rdg-border-color: transparent !important;
    }
  `,
  heading: css`
    margin: ${theme.spacing(2, 0, 1)};
  `,
});
