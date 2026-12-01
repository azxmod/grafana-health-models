/**
 * The Health Graph panel (azxmod-healthmodels-panel): the model's graph like the portal's, or its timeline.
 *
 * Start here: data.ts (frames to nodes and edges: the frame with source and target is the edges; STATE_COLORS),
 * graphLayout.ts (the layout comes from the datasource's layout resource, pkg/engine/healthmodels/graphlayout, the one layout the
 * images use too: the panel sends the entities and links, gets the cards' places and the links' paths and draws them),
 * components/HealthGraphPanel.tsx (the graph view; mode.ts: dashboard, drawer or modelPage; pan and zoom, panzoom.ts;
 * focus, focus.ts), useCamera.ts (the camera: the view, its tween, drag and pick, one reducer in camera.ts) over fit.ts (the
 * views: home, a pick, Fit, pure), groups.ts (the layout reply's groups of cards: which group a card is in, a group's name for the hovers), root.ts (the model's root, the one definition), clickAction.ts (what a click on a card does, by mode: pure), fade.ts (the fade between model
 * pages), components/NodeCard.tsx (a card),
 * components/DailyStatusPanel.tsx (the timeline view's Daily status display over daily.ts: the dailyStatus query's frames as a cell
 * per day, each taking its share of the row; Rows Chosen entities queries on its own),
 * components/HealthTimelinePanel.tsx (the timeline view: TimelineRows over the model, collapsible, an entity's name
 * opens its drawer; the dashboard's annotations tagged azx-entity:<name> are diamonds on that entity's row;
 * noHistory.ts: the part of the range before the source's retention, meta.custom.historyFrom, is a gray "No history"
 * band), components/drawer/ (the quick-look drawer of the graph library panel: details, the entity's own state as one
 * strip, its signals), components/entity/ (the picked entity as one tile, EntityTile: EntityHeader, the tabs Timeline, Signals, Incidents, Data annotations, Resource Health and their content, on the dashboard's Entity view and in the app's Graph tab; the tab is `entityTab` in the address),
 * useTween.ts (the 350 ms ease of a pick and the zoom buttons), icons.ts (the cards' icons as inline SVG
 * paths, Grafana's Unicons, with no fetch after the panel has rendered).
 *
 * Invariants: a pick (the dashboard's Entity variable, or the app's Graph tab) moves the same layout's view: the old
 * view eases to the new one over 350 ms (instant with prefers-reduced-motion), the dim and the selection ring fade over
 * the same time, a pan or the wheel stays instant. A pick centers the card at the current scale; on the dashboard at
 * least PICK_SCALE (0.7 of natural size, the app drawer's), All and Fit show the whole graph. A press on the empty
 * background only drags the view; a pick ends with the Entity variable back to All or the root card
 * (the dashboard), or the root card (the model page); the picked card again centers it again (the drawer: closes it). The drawer runs the entity view's queries on the graph query's datasource and model, over the
 * dashboard's range; its time picker sets the dashboard's range and time zone through the URL (a panel can't reach
 * the v2 dashboard's scene objects). PanelRenderer applies standard overrides but not the table's custom.* ones, so
 * the drawer sets those on the fields (drawer/fieldConfig.ts: custom.hideFrom.viz, custom.tooltip as one object).
 * The drawer's tables' Name column is LABEL_WIDTH (components/timeline/layout.ts) minus the cells' padding, so the Type column
 * starts where the History track does. State changes closer than 2 % of the range are one counted marker.
 */
import { createElement } from 'react';
import { PanelPlugin, PanelProps } from '@grafana/data';
import { HealthGraphOptions } from './types';
import { HealthGraphPanel } from './components/HealthGraphPanel';
import { HealthTimelinePanel } from './components/HealthTimelinePanel';
import { DailyStatusPanel } from './components/DailyStatusPanel';
import { EntityTilePanel } from './components/entity/EntityTilePanel';
import { ObjectivesTable } from './components/ObjectivesTable';

// One panel, five views (separate components, so each keeps its own hooks)
const Panel = (props: PanelProps<HealthGraphOptions>) =>
  createElement(
    props.options.view === 'entity'
      ? EntityTilePanel
      : props.options.view === 'objectives'
        ? ObjectivesTable
        : props.options.view !== 'timeline'
          ? HealthGraphPanel
          : props.options.display === 'dailyStatus'
            ? DailyStatusPanel
            : HealthTimelinePanel,
    props
  );

// dataSupport.annotations: without it Grafana strips the dashboard's annotations from the panel's data (plugin.json's
// "annotations" doesn't do that), and the timeline view's diamonds have none to draw
export const plugin = new PanelPlugin<HealthGraphOptions>(Panel)
  .setDataSupport({ annotations: true })
  .setPanelOptions((builder) => {
    return builder
      .addRadio({
        path: 'view',
        name: 'View',
        description:
          'Graph: the graph of cards (graph query). Timeline: every entity over time, indented like the graph (model timeline query). Entity: the picked entity as one tile, its header, tabs and the picked tab (the entity header query names the model; the tabs read their own queries). Objectives: the objectives of the commitments (commitments query).',
        defaultValue: 'graph',
        settings: {
          options: [
            { value: 'graph', label: 'Graph' },
            { value: 'timeline', label: 'Timeline' },
            { value: 'entity', label: 'Entity' },
            { value: 'objectives', label: 'Objectives' },
          ],
        },
      })
      .addRadio({
        path: 'display',
        name: 'Display',
        description:
          'Continuous: every entity as a bar of its states (model timeline query). Daily status: a cell per day in the worst state of that day, (daily status query).',
        defaultValue: 'continuous',
        settings: {
          options: [
            { value: 'continuous', label: 'Continuous' },
            { value: 'dailyStatus', label: 'Daily status' },
          ],
        },
        showIf: (o) => o.view === 'timeline',
      })
      .addRadio({
        path: 'rows',
        name: 'Rows',
        description: 'Daily status: the commitments, or the entities you name.',
        defaultValue: 'commitments',
        settings: {
          options: [
            { value: 'commitments', label: 'Commitments' },
            { value: 'entities', label: 'Chosen entities' },
          ],
        },
        showIf: (o) => o.view === 'timeline' && o.display === 'dailyStatus',
      })
      .addTextInput({
        path: 'entities',
        name: 'Entities',
        description:
          'Entity names, separated by commas (up to 50). A multi-value dashboard variable works, e.g. ${entities}.',
        defaultValue: '',
        showIf: (o) => o.view === 'timeline' && o.display === 'dailyStatus' && o.rows === 'entities',
      })
      .addSelect({
        path: 'zoom',
        name: 'Zoom',
        description:
          'How big the graph starts. Fit: the whole graph, as big as the panel allows up to 150 %. A fixed zoom keeps the cards that size; drag to see the rest.',
        defaultValue: 0,
        settings: {
          options: [
            { value: 0, label: 'Fit' },
            { value: 0.5, label: '50 %' },
            { value: 0.75, label: '75 %' },
            { value: 1, label: '100 %' },
            { value: 1.25, label: '125 %' },
            { value: 1.5, label: '150 %' },
            { value: 2, label: '200 %' },
          ],
        },
        showIf: (o) => o.view !== 'timeline',
      })
      .addBooleanSwitch({
        path: 'drawer',
        name: 'Entity drawer',
        description:
          "A click on a card opens a quick-look drawer with the entity's details, its state over the time range as one strip and its signals; the card link becomes its Open in dashboard button, a nesting entity's link its Open nested entity button.",
        defaultValue: false,
      })
      .addTextInput({
        path: 'linkUrl',
        name: 'Card link',
        description: 'Opened when a card is clicked. ${__entity} is the node id; dashboard variables are interpolated.',
        defaultValue: '',
      })
      .addTextInput({
        path: 'nestedLinkUrl',
        name: 'Nested entity link',
        description:
          'Opened when a card that nests other entities is clicked. ${__model} is the ID of what it nests; dashboard variables are interpolated. Empty: the card link.',
        defaultValue: '',
      })
      .addTextInput({
        path: 'expandNested',
        name: 'Nested entities',
        description:
          'Open the nested entities: All (every nesting entity shows what it nests), Failing path (every Degraded or Unhealthy nesting entity shows what it nests down to the failing entities; healthy ones stay one card) or Off. A variable such as ${nested} works. With a focus entity, only below it. Reads the graph query again with them opened.',
        defaultValue: '',
        showIf: (o) => o.view !== 'timeline',
      })
      .addTextInput({
        path: 'nestingDepth',
        name: 'Nested depth',
        description:
          'How many levels of nested entities open, 1 to 10. Empty: the Nesting depth setting of AzX Health Models (default 4). Past it, one +N more card.',
        defaultValue: '',
        showIf: (o) => o.view !== 'timeline' && !!o.expandNested && o.expandNested !== 'Off',
      })
      .addNumberInput({
        path: 'fitMax',
        name: 'Enlarge a small graph up to',
        description:
          'With Zoom Fit: how far a graph smaller than the panel is enlarged to fill it, 1 = never (the cards keep their size), 1.5 = up to 150 %.',
        defaultValue: 1,
        settings: { min: 1, max: 3, step: 0.25 },
        showIf: (o) => o.view !== 'timeline' && !o.zoom,
      })
      .addBooleanSwitch({
        path: 'pickEntity',
        name: 'Card click picks the entity',
        description:
          "A click on a card sets the dashboard's Entity variable (a nested entity also sets Model), instead of opening the drawer or the card link.",
        defaultValue: false,
        showIf: (o) => o.view !== 'timeline',
      })
      .addTextInput({
        path: 'focusEntity',
        name: 'Focus entity',
        category: ['Focus'],
        description:
          'Entity name to focus on, e.g. ${focus}: the entity, what it depends on and its path to the root. Empty shows everything.',
        defaultValue: '',
      })
      .addBooleanSwitch({
        path: 'focusDim',
        name: 'Dim the rest',
        category: ['Focus'],
        description: 'Dim the entities and links outside the focused part.',
        defaultValue: true,
        showIf: (o) => !!o.focusEntity,
      })
      .addBooleanSwitch({
        path: 'focusZoom',
        name: 'Zoom to the focused part',
        category: ['Focus'],
        description: 'Start the view (and Fit) on the focused part instead of the whole graph.',
        defaultValue: true,
        showIf: (o) => !!o.focusEntity,
      });
  });
