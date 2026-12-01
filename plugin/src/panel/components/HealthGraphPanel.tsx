import React, { useEffect, useMemo, useState } from 'react';
import { GrafanaTheme2 } from '@grafana/data';
import { NoDataView } from './NoDataView';
import { Alert, useStyles2 } from '@grafana/ui';
import { css } from '@emotion/css';
import { ofAnotherModel, parseFrames } from '../data';
import { Layout, layoutSource, useGraphLayout } from '../graphLayout';
import { alertsNoteOf, readAtOf, readNote, useNow } from '../readAt';
import { focusSet } from '../focus';
import { defaultMode, modeConfig } from '../mode';
import { FIT_MAX, graphViewBox, naturalViewBox } from '../panzoom';
import { dashboardBox, FitParams, graphBoxOf, ownBox as ownBoxOf } from '../fit';
import { Remembered, useCamera } from '../useCamera';
import { EntityDrawer } from './drawer/EntityDrawer';
import { cardLinks, drawerSourceOf } from './drawer/links';
import { NodeCard } from './NodeCard';
import type { NestedOpen } from '../clickAction';
import type { Props } from './GraphPanelProps';
import { groupName } from '../groups';
import { rootOf } from '../root';
import { expandModeOf, useExpanded } from './useExpanded';
import { Outlines } from './Outlines';
import { LayoutErrorNote, GraphToolbar, ReadNote, StateLegend } from './GraphChrome';
import { useCardClick } from './useCardClick';
import { useDimming } from './useDimming';
import { useGraphFade } from './useGraphFade';
import { useNodeMaps } from './useNodeMaps';
import { GraphLinks, linkGroups } from './GraphLinks';
import { GraphSearch } from './GraphSearch';

export type { NestedOpen };

/**
 * What the graph of each model last drew at rest (its view, focus and size), for the panel that replaces it: the
 * dashboard shows another panel for an entity than for All.
 */
const drawnBefore = new Map<string, Remembered & { at: number }>();
// A panel mounted within this long of its predecessor's last drawing continues from it
const REMOUNT_WITHIN_MS = 5000;

export const HealthGraphPanel: React.FC<Props> = ({
  options,
  data,
  width,
  height,
  fieldConfig,
  id,
  replaceVariables,
  timeZone,
  title,
  mode: hostMode,
  onPickEntity,
  onOpenNested,
  onLeaving,
  fadeIn,
  onFadedIn,
  modelLabel,
  context,
}) => {
  const styles = useStyles2(getStyles);
  const mode = modeConfig(hostMode ?? defaultMode(options.drawer));
  // The model the dashboard asks for now, and the one the data is of (the graph frame says). They differ while the
  // dashboard's model changes: Grafana keeps the last model's data until the new one's arrives, so nothing of the
  // last model is drawn then, and its open drawer doesn't ask the new model for the old entity.
  const askedQuery = data.request?.targets[0] as { modelId?: string } | undefined;
  const askedModel = `${replaceVariables(askedQuery?.modelId ?? '')}`;

  // The entity whose drawer is open, of the model it was opened in
  const [selection, setSelection] = useState<{ model: string; id: string }>();
  const selected = selection?.model === askedModel ? selection.id : undefined;
  const setSelected = (next: string | undefined | ((s: string | undefined) => string | undefined)) =>
    setSelection((s) => {
      const id = typeof next === 'function' ? next(s?.model === askedModel ? s.id : undefined) : next;
      return id === undefined ? undefined : { model: askedModel, id };
    });

  // With Expand nested models, the same query again with the nested models opened along the failing path
  const expanded = useExpanded(
    expandModeOf(options.expandNested, replaceVariables),
    data,
    replaceVariables(options.focusEntity ?? '') === '*' ? '' : replaceVariables(options.focusEntity ?? ''),
    replaceVariables(options.nestingDepth ?? '')
  );
  const series = expanded ?? data.series;
  // When the source's poll last read the model, if it has one: the states are as old as that (renewed each minute)
  const readAt = readAtOf(ofAnotherModel(data.series, askedModel) ? [] : data.series);
  const now = useNow(readAt !== undefined);
  const note = readNote(readAt, now);
  const alertsNote = alertsNoteOf(ofAnotherModel(data.series, askedModel) ? [] : data.series);
  const graph = useMemo(() => parseFrames(ofAnotherModel(series, askedModel) ? [] : series), [series, askedModel]);
  // A panel Grafana mounts again (the dashboard reloads it when the picked entity changes the query) starts from what
  // its predecessor drew: its layout until its own is laid out (no blank frame), its view and focus
  const [mountedAt] = useState(Date.now);
  const saved = drawnBefore.get(askedModel);
  const before = saved && mountedAt - saved.at < REMOUNT_WITHIN_MS ? saved : undefined;
  const {
    layout: laidOutNow,
    pending,
    error: layoutError,
    tooLarge,
  } = useGraphLayout(
    layoutSource(data.request?.targets),
    graph.nodes,
    graph.edges,
    data.request?.requestId,
    mode.contextRows
  );
  const layout: Layout = laidOutNow.nodes.length === 0 && before ? before.layout : laidOutNow;

  // Focus on one entity: the rest of the graph is dimmed and the view fits the focused part (alert screenshots
  // per commitment). The dashboard's Entity variable says All as "*": no focus
  const focusAsked = replaceVariables(options.focusEntity ?? '');
  // A folded card (a nesting entity drawn with the entity it nests) is picked by that entity's key, which the address may
  // say; the card is the nesting entity's
  const focusEntity = focusAsked === '*' ? '' : (graph.nodes.find((n) => n.folds === focusAsked)?.id ?? focusAsked);
  const focused = useMemo(
    () =>
      focusSet(
        focusEntity,
        layout.nodes.map((n) => n.id),
        layout.edges
      ),
    [focusEntity, layout]
  );
  // A dashboard panel shrinks a graph that is too big to fit (never enlarges one), or draws it at the panel's fixed zoom.
  const zoom = options.zoom ?? 0;
  const graphBox = useMemo(
    () => graphBoxOf({ width: layout.width, height: layout.height }),
    [layout.width, layout.height]
  );
  // With context drawn, the fitted view is of the model's own cards and, on each side that has context, the nearest
  // row of it (so that row is whole), not what lies beyond
  const ownBox = useMemo(
    () => ownBoxOf(layout.nodes, graphBox, mode.contextRows),
    [layout.nodes, graphBox, mode.contextRows]
  );
  const vb = mode.natural
    ? naturalViewBox(graphBox, { width, height })
    : graphViewBox(
        zoom > 0 ? graphBox : dashboardBox(graphBox, layout.outlines, { width, height }, options.fitMax ?? FIT_MAX),
        { width, height },
        zoom,
        options.fitMax
      );
  const { x: vbX, y: vbY, width: vbWidth, height: vbHeight } = vb;
  const fit = useMemo<FitParams>(
    () => ({
      nodes: layout.nodes,
      edges: layout.edges,
      viewBox: { x: vbX, y: vbY, width: vbWidth, height: vbHeight },
      panel: { width, height },
      ownBox,
      natural: mode.natural,
      context: mode.contextRows,
      appPick: mode.hostPicks,
      focusZoom: options.focusZoom,
    }),
    [layout, vbX, vbY, vbWidth, vbHeight, width, height, ownBox, mode, options.focusZoom]
  );

  // The view belongs to a home (the focus, the graph's size and the panel's): when that changes, the view starts at the
  // new home
  const sizeKey = `${options.focusZoom !== false}|${zoom}|${layout.width}x${layout.height}|${width}x${height}`;
  const {
    svgRef,
    svgProps,
    view: shown,
    homeKey,
    rest,
    tween,
    settled,
    dragging,
    markPicked,
    zoomButton,
    actualSize,
    fitWhole,
    userSet,
  } = useCamera({
    layout,
    fit,
    focused,
    focusEntity,
    sizeKey,
    modelKey: askedModel,
    pickZoom: !!options.pickEntity && !mode.hostPicks,
    before,
  });
  useEffect(() => {
    if (rest) {
      drawnBefore.set(askedModel, {
        at: Date.now(),
        layout,
        key: homeKey,
        size: sizeKey,
        view: shown,
        focused,
        focusEntity,
      });
    }
  });

  const laidOut = layout.nodes.length > 0;
  const { leaving, fadeStyle, leave } = useGraphFade(fadeIn, laidOut, onFadedIn);
  const { stateOf, titleOf, groupOfCard, nestedName, inNestedModel, modelOf, impactOf, foldedIds, nodeById } =
    useNodeMaps(layout);
  const { dim, ringOf } = useDimming({
    mode,
    focusDim: options.focusDim,
    tween,
    settled,
    focused,
    focusEntity,
    inNestedModel,
  });

  const drawerSource = mode.quickLook ? drawerSourceOf(options, data, replaceVariables) : undefined;
  const selectedNode = drawerSource && layout.nodes.find((n) => n.id === selected);
  // The root: the model's own card that nothing of the model points to (root.ts)
  const rootId = useMemo(() => rootOf(layout.nodes, layout.edges), [layout.nodes, layout.edges]);
  const { entityLink, nestedLink } = cardLinks(options, replaceVariables);

  // An entity of a nested model in an expanded graph isn't one of this model's: its card opens that model
  const inNested = (n: { modelId?: string }) => !!n.modelId && !!options.nestedLinkUrl;
  const linkable = (n: { nestedModel?: string; modelId?: string }) =>
    !!options.pickEntity ||
    mode.hostPicks ||
    (!!(drawerSource || options.linkUrl || (n.nestedModel && options.nestedLinkUrl)) && (!n.modelId || inNested(n)));
  const { onClick: onCardClick, onOpenFolded } = useCardClick({
    options,
    mode,
    nodeById,
    rootId,
    focusEntity,
    drawer: !!drawerSource,
    groupOfCard,
    titleOf,
    nestedLink,
    entityLink,
    leaving,
    leave,
    markPicked,
    setSelected,
    onPickEntity,
    onOpenNested,
    onLeaving,
  });
  // The outline round each model (this model's own on the model page, then each opened nested model), outer first: the layout has them
  const outlines = layout.outlines;
  // The model each outline is round, for its hover: its group's name
  const outlineNames = useMemo(() => {
    const byKey = new Map(layout.groups.map((g) => [g.key, g]));
    return new Map(
      outlines.map((o) => {
        const group = byKey.get(o.key);
        return [o.key, group ? groupName(group, modelLabel, nodeById) : ''];
      })
    );
  }, [outlines, layout.groups, modelLabel, nodeById]);
  // The picked entity's group: the outline of the nested group it is in is lit (the model's own group and the root have none)
  const pickedIn = focusEntity ? groupOfCard.get(focusEntity) : undefined;
  const pickedGroup = pickedIn?.kind === 'nested' ? { key: pickedIn.key } : undefined;
  const groups = linkGroups(layout.edges, stateOf, inNestedModel, mode.dimsContext, dim, impactOf);
  const [finding, setFinding] = useState(false);
  const zoomLabel = zoom > 0 ? `Back to ${Math.round(zoom * 100)} %` : userSet ? 'Reset zoom' : 'Fit to panel';

  if (layout.nodes.length === 0) {
    // Nothing laid out yet: the layout is on its way, or the data is the last model's (the layout kept is its)
    if (pending || ofAnotherModel(series, askedModel) || (graph.nodes.length > 0 && !layoutError)) {
      return <div style={{ width, height }} />;
    }
    if (layoutError) {
      return (
        <Alert
          severity={tooLarge ? 'warning' : 'error'}
          title={tooLarge ? 'Too large to lay out' : "Can't lay out the graph"}
        >
          {layoutError}
        </Alert>
      );
    }
    return <NoDataView fieldConfig={fieldConfig} id={id} data={data} />;
  }

  return (
    <div className={styles.container} style={{ width, height }}>
      <svg
        ref={svgRef}
        width={width}
        height={height}
        viewBox={`${vbX} ${vbY} ${vbWidth} ${vbHeight}`}
        preserveAspectRatio="xMidYMid meet"
        className={dragging ? styles.dragging : styles.pannable}
        {...svgProps}
      >
        <g transform={`translate(${shown.x}, ${shown.y}) scale(${shown.k})`} style={fadeStyle}>
          <Outlines outlines={outlines} names={outlineNames} picked={pickedGroup?.key} />
          <GraphLinks groups={groups} stateOf={stateOf} modelOf={modelOf} foldedIds={foldedIds} impactOf={impactOf} />
          {layout.nodes.map((n) => (
            <NodeCard
              key={n.id}
              node={n}
              ring={ringOf(n.id, selectedNode?.id === n.id)}
              opacity={dim(n.id)}
              clickable={linkable(n)}
              hint={mode.opensNested && n.modelId ? `Opens ${nestedName(n)}` : undefined}
              onClick={onCardClick}
              onOpenFolded={onOpenFolded}
            />
          ))}
        </g>
      </svg>
      <GraphToolbar
        untitled={!title}
        context={context}
        zoomLabel={zoomLabel}
        userSet={userSet}
        finding={finding}
        onFinding={setFinding}
        onZoom={zoomButton}
        onFit={fitWhole}
        onActualSize={actualSize}
      />
      {finding && (
        <GraphSearch
          nodes={layout.nodes.filter((n) => linkable(n))}
          onPick={(pickedId) => {
            onCardClick(pickedId);
          }}
          onClose={() => setFinding(false)}
        />
      )}
      {layoutError && layout.nodes.length > 0 && <LayoutErrorNote error={layoutError} />}
      {mode.legend && <StateLegend />}
      {(note || alertsNote) && (
        <ReadNote text={[note?.text, alertsNote].filter(Boolean).join(' · ')} stale={!!(note?.stale || alertsNote)} />
      )}
      {selectedNode && drawerSource && (
        <EntityDrawer
          key={selectedNode.id}
          entity={{ ...selectedNode, root: selectedNode.id === rootId }}
          {...drawerSource}
          timeRange={data.timeRange}
          timeZone={timeZone}
          entityUrl={entityLink(selectedNode) || undefined}
          nestedUrl={nestedLink(selectedNode) || undefined}
          onClose={() => setSelected(undefined)}
        />
      )}
    </div>
  );
};

const getStyles = (_theme: GrafanaTheme2) => ({
  container: css({ position: 'relative', overflow: 'hidden' }),
  pannable: css({ cursor: 'grab', touchAction: 'none', userSelect: 'none' }),
  dragging: css({ cursor: 'grabbing', touchAction: 'none', userSelect: 'none' }),
});
