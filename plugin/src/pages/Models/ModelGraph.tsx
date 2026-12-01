import { locationService, usePluginUserStorage } from '@grafana/runtime';
import React, { useEffect, useMemo, useRef, useState } from 'react';
import { css } from '@emotion/css';
import { DataFrame, dateTime, GrafanaTheme2, LoadingState, PanelData, PanelProps, TimeRange } from '@grafana/data';
import { Alert, useStyles2 } from '@grafana/ui';

import { errorMessage } from '../../backend';
import { SkeletonGraph } from '../../components/Skeleton';
import { HealthGraphPanel } from '../../panel/components/HealthGraphPanel';
import { parseFrames } from '../../panel/data';
import type { HealthGraphOptions } from '../../panel/types';
import { useLocation, useNavigate } from 'react-router-dom';
import { EntityTile } from '../../panel/components/entity/EntityTile';
import { modelUrl, stepTrail, Trail } from '../../routes';
import { OVERVIEW_UID } from './models';
import { FADE_OUT_MS } from '../../panel/fade';
import { rootOf } from '../../panel/root';
import { firstRowBelow, RANGE, readGraph, rememberForBack, warmedValue, warmGraph } from './graphData';

interface Props {
  /** The model's ID. */
  id: string;
  /** The datasource (tenant) that lists it. */
  dsUid: string;
  /** The model's name, the label of the outline round its cards. */
  name: string;
  /** The picked entity (its ID in the graph; `&entity=` in the URL); none: the root, the model itself. */
  entity?: string;
  onEntity: (entity?: string) => void;
  /** Schedule maintenance (the entity part's button): for the entity's name, or for the model (all entities) with none. */
  onSchedule: (entityName?: string) => void;
  /** The way here through the graph's context (`from` in the address): a click on a context card extends it. */
  trail: Trail;
  /** Counts the page's refreshes: each reads the graph again. */
  reload?: number;
}

/** Whether the context was drawn on the last model page (the next page's first render knows before the stored value is read). */
let lastContext: boolean | undefined;
let lastSize: { width: number; room: number } | undefined;

const SPLIT_KEY = 'modelGraphSplit';
const CONTEXT_KEY = 'modelGraphContext';
// The page changes within this long of the click on a card of another model (the graph fades out, the next model is read)
const NAVIGATE_WITHIN_MS = 1000;
/** The graph box's share of the room, for every model, until the viewer drags the divider. */
const DEFAULT_SPLIT = 0.72;
const MIN_SPLIT = 0.2;
const MAX_SPLIT = 0.8;

/**
 * The model page's Graph tab, stacked: the dashboard's graph panel (HealthGraphPanel) over the graph query with the
 * nested models opened along the failing path (`expandNested`, as the card images) on top at the page's full width,
 * a divider you drag, and the entity below at full width (EntityTile: the dashboard's tile, header, tabs and content). The graph
 * takes 72 % of the window's height below the tabs, whatever the model's size (a small graph is centered, never enlarged past natural size); the split is kept in the viewer's user storage. The lower part is never
 * empty: with nothing picked it is the root entity, the model itself. A click on a card picks the entity (the
 * graph pans to it, no zoom) and swaps the lower part's content in place; the root or the card again goes back to the root. Schedule maintenance is the entity part's button, for the root the model (all
 * entities) and for a picked entity that entity. The graph's cards link to the dashboard and a nested model's page.
 */
export function ModelGraph({ id, dsUid, name, entity, onEntity, onSchedule, trail, reload }: Props) {
  const s = useStyles2(getStyles);
  // Arriving from another model's page (the router state of this entry): the graph fades in, at its fitted view
  const location = useLocation();
  const navigate = useNavigate();
  const [arriving] = useState(() => !!(location.state as { fade?: boolean } | null)?.fade);
  const consumeFade = () => navigate(`${location.pathname}${location.search}`, { replace: true, state: null });
  const box = useRef<HTMLDivElement>(null);
  // The next model's reads, started when the view begins to leave
  const warming = useRef<Promise<unknown> | undefined>(undefined);
  const storage = usePluginUserStorage();
  const [size, setSize] = useState<{ width: number; room: number } | undefined>(() =>
    arriving ? lastSize : undefined
  );
  // The split the viewer chose (none: DEFAULT_SPLIT)
  const [split, setSplit] = useState<number | undefined>(undefined);
  const [graph, setGraph] = useState<DataFrame[] | undefined>(() => (arriving ? warmedValue(dsUid, id) : undefined));
  const [error, setError] = useState<string>();
  // Whether the context is drawn (on by default, remembered per user); undefined until the stored value is read
  const [context, setContext] = useState<boolean | undefined>(() => (arriving ? lastContext : undefined));

  useEffect(() => {
    storage.getItem(CONTEXT_KEY).then(
      (v) => setContext(v !== '0'),
      () => setContext(true)
    );
    storage.getItem(SPLIT_KEY).then(
      (v) => {
        const n = Number(v);
        if (n >= MIN_SPLIT && n <= MAX_SPLIT) {
          setSplit(n);
        }
      },
      () => undefined
    );
    // The storage object is the plugin's, the same for the page's life
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);

  // The room the split divides: what is left of the window below the tab's top edge
  useEffect(() => {
    const el = box.current;
    if (!el) {
      return;
    }
    const measure = () =>
      setSize({
        width: el.clientWidth,
        room: Math.max(400, window.innerHeight - el.getBoundingClientRect().top - 16),
      });
    measure();
    const observer = new ResizeObserver(measure);
    observer.observe(el);
    window.addEventListener('resize', measure);
    return () => {
      observer.disconnect();
      window.removeEventListener('resize', measure);
    };
  }, []);

  // The model's graph, with the nested models below its nesting entities one level and the models above when the context is
  // on (drawn dimmed and left out of the fitted view)
  useEffect(() => {
    if (context === undefined) {
      return;
    }
    let live = true;
    readGraph(dsUid, id, context).then(
      (frames) => live && setGraph(frames),
      (e) => live && setError(errorMessage(e))
    );
    return () => {
      live = false;
    };
  }, [dsUid, id, context, reload]);

  // The root: the model's own card that nothing points to
  const root = useMemo(() => {
    const { nodes, edges } = parseFrames(graph ?? []);
    return rootOf(nodes, edges);
  }, [graph]);

  const series = useMemo(() => graph && firstRowBelow(graph), [graph]);

  // What the next model page starts from (written when this one has rendered, not while it renders)
  useEffect(() => {
    lastSize = size;
    lastContext = context;
  });
  // Whether this graph is still on the page when a read it waited for comes in
  const alive = useRef(true);
  useEffect(() => {
    alive.current = true;
    return () => {
      alive.current = false;
    };
  }, []);

  const drag = (e: React.PointerEvent) => {
    if (!size || !box.current) {
      return;
    }
    const top = box.current.getBoundingClientRect().top;
    const at = (clientY: number) => Math.min(MAX_SPLIT, Math.max(MIN_SPLIT, (clientY - top) / size.room));
    let last = split ?? DEFAULT_SPLIT;
    const move = (m: PointerEvent) => {
      last = at(m.clientY);
      setSplit(last);
    };
    const up = () => {
      window.removeEventListener('pointermove', move);
      window.removeEventListener('pointerup', up);
      storage.setItem(SPLIT_KEY, String(last)).catch(() => undefined);
    };
    window.addEventListener('pointermove', move);
    window.addEventListener('pointerup', up);
    e.preventDefault();
  };

  const changeContext = (on: boolean) => {
    setContext(on);
    storage.setItem(CONTEXT_KEY, on ? '1' : '0').catch(() => undefined);
  };

  const ds = encodeURIComponent(dsUid);
  const options: HealthGraphOptions = {
    view: 'graph',
    focusEntity: entity ?? '',
    linkUrl: `/d/${OVERVIEW_UID}?var-ds=${ds}&var-model=${encodeURIComponent(id)}&from=${RANGE.from}&to=${RANGE.to}&var-entity=\${__entity}`,
    nestedLinkUrl: `/d/${OVERVIEW_UID}?var-ds=${ds}&var-model=\${__model}&from=${RANGE.from}&to=${RANGE.to}`,
  };
  // The same data object (and time range) until the series change: a range that moved with every render made the
  // panel ask again, without end
  const data = useMemo<PanelData | undefined>(() => {
    const now = dateTime();
    return (
      series && {
        state: LoadingState.Done,
        series,
        timeRange: { from: dateTime(now).subtract(24, 'hours'), to: now, raw: RANGE },
        request: { targets: [{ refId: 'A', datasource: { uid: dsUid }, queryType: 'graph', modelId: id }] } as never,
      }
    );
  }, [series, dsUid, id]);

  const height = size ? Math.round(size.room * (split ?? DEFAULT_SPLIT)) : 0;
  const shown = entity ?? root;
  // The tile's range: the last 24 hours as of the pick (the model page has no time picker)
  const tileRange = useMemo<TimeRange>(() => {
    const now = dateTime();
    return { from: dateTime(now).subtract(24, 'hours'), to: now, raw: RANGE };
  }, [shown]); // eslint-disable-line react-hooks/exhaustive-deps
  return (
    <div ref={box} data-testid="model-graph">
      {error && (
        <Alert severity="error" title="Can't read the graph">
          {error}
        </Alert>
      )}
      {/* The box has its height from the start, so what is below it doesn't move when the graph comes in */}
      {!data && !error && (
        <div className={s.box} style={{ height: height || undefined }}>
          {!arriving && <SkeletonGraph />}
        </div>
      )}
      {data && size && (
        <div className={s.box}>
          <HealthGraphPanel
            mode="modelPage"
            onPickEntity={onEntity}
            modelLabel={name}
            onLeaving={(to) => {
              warming.current = warmGraph(dsUid, to.modelId);
            }}
            onOpenNested={async (to) => {
              // The next model's reads were started at the click and the graph has faded out: the page changes once
              // they are in (a second after the click at most)
              await Promise.race([
                warming.current ?? warmGraph(dsUid, to.modelId),
                new Promise((resolve) => window.setTimeout(resolve, NAVIGATE_WITHIN_MS - FADE_OUT_MS)),
              ]);
              if (!alive.current) {
                return undefined;
              }
              // This page's own graph is kept for a while, so Back arrives with it at once
              if (graph) {
                rememberForBack(dsUid, id, graph);
              }
              // This page's entry and the next one's say the graph fades in on arrival (Back too)
              const history = locationService.getHistory();
              const was = history.location;
              history.replace({ ...was, state: { fade: true } });
              history.push(
                modelUrl(
                  to.modelId,
                  'graph',
                  to.entity,
                  stepTrail(trail, { modelId: id, via: to.via, entity: to.fromEntity ?? entity }, to.modelId)
                ),
                {
                  fade: true,
                }
              );
              // A guard (unsaved changes on the page) may have refused: this entry keeps what it had, the graph stays
              if (history.location.pathname === was.pathname) {
                history.replace(was);
                return false;
              }
              return undefined;
            }}
            fadeIn={arriving}
            onFadedIn={consumeFade}
            context={context === undefined ? undefined : { on: context, onChange: changeContext }}
            {...({
              options,
              data,
              width: size.width - 2,
              height: height - 2,
              fieldConfig: { defaults: {}, overrides: [] },
              id: 0,
              title: '',
              timeZone: 'browser',
              replaceVariables: (v: string) => v,
            } as unknown as PanelProps<HealthGraphOptions>)}
          />
        </div>
      )}
      {data && (
        <div
          className={s.divider}
          role="separator"
          aria-orientation="horizontal"
          aria-label="Resize the graph"
          data-testid="graph-divider"
          onPointerDown={drag}
        />
      )}
      {shown && size && (
        <EntityTile
          box
          dsUid={dsUid}
          modelId={id}
          entity={shown}
          timeRange={tileRange}
          timeZone="browser"
          onClose={entity ? () => onEntity(undefined) : undefined}
          onSchedule={(name) => onSchedule(entity ? name : undefined)}
          modelHref={(m) => modelUrl(m, 'graph')}
          onOpenModel={(model) => locationService.push(modelUrl(model, 'graph'))}
        />
      )}
    </div>
  );
}

const getStyles = (theme: GrafanaTheme2) => ({
  // The graph in a box like the other tabs' sections
  box: css({
    border: `1px solid ${theme.colors.border.weak}`,
    borderRadius: theme.shape.radius.default,
    background: theme.colors.background.primary,
    overflow: 'hidden',
  }),
  // The grip between the graph box and the entity box: the box spacing, no line
  divider: css({ height: theme.spacing(2), cursor: 'row-resize', touchAction: 'none' }),
});
