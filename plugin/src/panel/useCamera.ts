import React, { useEffect, useLayoutEffect, useMemo, useReducer, useRef, useState } from 'react';

import { CameraState, cameraReducer, clampView, Manual, Settled } from './camera';
import { FitParams, graphBoxOf, homeFor, pickScaleOf, pickTarget } from './fit';
import { Layout } from './graphLayout';
import { panBy, View, zoomAt } from './panzoom';
import { mixView, useTween } from './useTween';

// A press that moves less than this (screen pixels) is a click, not a drag
const DRAG_THRESHOLD = 4;
export const BUTTON_ZOOM = 1.25;

/** What a graph of this model last drew at rest, for the panel that replaces it. */
export interface Remembered extends Settled {
  layout: Layout;
  key: string;
  size: string;
}

export interface CameraInput {
  layout: Layout;
  /** The views' inputs (memoized by the caller: the camera recomputes them when it changes). */
  fit: FitParams;
  focused: Set<string>;
  focusEntity: string;
  /** What the home depends on besides the focus: the graph's and the panel's size. */
  sizeKey: string;
  /** The model the graph is of: another one starts at its fitted view, whatever zoom the viewer had set. */
  modelKey?: string;
  /** A dashboard pick brings the cards to PICK_SCALE at least. */
  pickZoom: boolean;
  /** What the panel's predecessor drew (a panel Grafana mounts again). */
  before?: Remembered;
}

/**
 * The camera of the graph: the view (settled, eased between two picks, dragged) and the pick's tween. State is one reducer (`camera.ts`); the view and the tween's progress are
 * derived from it and the props, and the few changes that follow a render (the layout arriving, a pick's end) are
 * dispatched from layout effects, never while rendering.
 */
export function useCamera(input: CameraInput) {
  const { layout, fit, focused, focusEntity, sizeKey, modelKey = '', pickZoom, before } = input;
  const { viewBox: vb, panel } = fit;
  const homeKey = `${focusEntity}|${sizeKey}`;
  const laidOut = layout.nodes.length > 0;
  const [openedOn] = useState(focusEntity);

  const home = useMemo(() => homeFor(fit, focused, focusEntity), [fit, focused, focusEntity]);
  const whole = useMemo(() => homeFor(fit, new Set(), '', false), [fit]);
  const pickScale = pickScaleOf(vb, panel);
  const card = focusEntity ? layout.nodes.find((n) => n.id === focusEntity) : undefined;

  // A pick made on this page moves to the card; a page opened on a pick (a link, a reload) opens on the fitted view
  // The viewer's own zoom (`own`) keeps its scale; else a dashboard pick brings the cards to PICK_SCALE at least
  const scaleOf = (k: number, own: boolean) =>
    !own && pickZoom && Number.isFinite(pickScale) ? Math.max(k, pickScale) : k;
  const targetAt = (k: number, picked: boolean, own = false): View => {
    const fromAddress = !picked && focusEntity === openedOn;
    if (!card || (fit.appPick && fromAddress)) {
      return home;
    }
    return pickTarget(fit, card, scaleOf(k, own), focused);
  };

  const [state, dispatch] = useReducer(cameraReducer, undefined, (): CameraState => ({
    manual: {
      key: before?.key ?? homeKey,
      size: before?.size ?? sizeKey,
      view: before?.view ?? targetAt((before ?? { view: home }).view.k, false),
    },
    settled: before ?? { view: home, focused, focusEntity },
    seenFocus: before?.focusEntity ?? focusEntity,
    moveSeq: 0,
    picked: false,
    userSet: false,
    model: modelKey,
  }));
  // Every pick centers the card, the viewer's own position included; their zoom keeps its scale
  const target = useMemo(
    () => targetAt(state.settled.view.k, state.picked, state.userSet),
    // eslint-disable-next-line react-hooks/exhaustive-deps
    [card, state.settled.view.k, state.picked, state.userSet, vb, panel, home, fit, focused, pickZoom]
  );
  const view = state.manual.key === homeKey ? state.manual.view : target;

  // Picking another entity moves the same layout's view: the old view eases to the new one. Another graph or panel
  // size starts at its home at once, and so does a manual pan or zoom. While the layout is redone after a pick (no
  // cards yet) the view and the focus the transition runs for stay as they were.
  const tween = useTween(`${state.seenFocus}|${state.moveSeq}`, state.manual.size === sizeKey);
  const moving = (state.manual.key !== homeKey || state.moveSeq > 0) && tween < 1;
  const shown = moving ? mixView(state.settled.view, view, tween) : view;
  const rest = laidOut && state.seenFocus === focusEntity && tween === 1;

  // The latest values for the handlers that outlive a render (timers, native listeners)
  const latest = useRef({ view, shown });
  const svgRef = useRef<SVGSVGElement>(null);
  const toViewBox = (clientX: number, clientY: number) => {
    const m = svgRef.current?.getScreenCTM();
    return m ? { x: (clientX - m.e) / m.a, y: (clientY - m.f) / m.d, scale: m.a } : null;
  };
  const manualOf = (v: View): Manual => ({ key: homeKey, size: sizeKey, view: v });
  /** Sets the view at once (the pointer's own pan, the wheel). */
  const setView = (next: View | ((v: View) => View)) => {
    const v = typeof next === 'function' ? next(latest.current.view) : next;
    latest.current.view = v;
    dispatch({ type: 'set', manual: manualOf(v) });
  };
  /** Moves the view with the same ease as a pick (the zoom buttons, Fit). */
  const ease = (next: View | ((v: View) => View), reset = false) => {
    const v = typeof next === 'function' ? next(latest.current.view) : next;
    latest.current.view = v;
    dispatch({ type: 'ease', from: latest.current.shown, manual: manualOf(v), reset });
  };

  useLayoutEffect(() => {
    latest.current = { view, shown };
  });

  // The layout is in: the view follows the focus, and a graph of another size starts at its home
  useLayoutEffect(() => {
    if (!laidOut) {
      return;
    }
    const another = state.model !== modelKey;
    const resized = state.manual.size !== sizeKey || another;
    if (state.seenFocus !== focusEntity || resized || another) {
      // The viewer's zoom survives a new layout of the same model (a refresh), moved back into reach if need be
      const kept =
        state.userSet && !another ? manualOf(clampView(state.manual.view, vb, graphBoxOf(layout))) : undefined;
      dispatch({
        type: 'sync',
        focus: focusEntity,
        model: modelKey,
        adopt: resized ? (kept ?? manualOf(another ? home : target)) : undefined,
      });
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [laidOut, focusEntity, sizeKey, modelKey, state.seenFocus, state.manual.size, state.model]);

  // At rest: what was drawn is where the next transition starts
  useLayoutEffect(() => {
    if (
      rest &&
      (state.settled.view !== view || state.settled.focused !== focused || state.settled.focusEntity !== focusEntity)
    ) {
      dispatch({ type: 'settle', settled: { view, focused, focusEntity } });
    }
  });

  // Pan and zoom by the pointer
  const drag = useRef<{ pointer: number; x: number; y: number; view: View; moved: boolean } | null>(null);
  const justDragged = useRef(false);
  const [dragging, setDragging] = useState(false);

  // Ctrl/⌘ + wheel (and trackpad pinch, which sends ctrlKey) zooms at the cursor; a plain wheel scrolls the dashboard.
  // React's onWheel is passive, so preventDefault needs a native listener.
  useEffect(() => {
    const svg = svgRef.current;
    if (!svg) {
      return;
    }
    const onWheel = (e: WheelEvent) => {
      if (!e.ctrlKey && !e.metaKey) {
        return;
      }
      e.preventDefault();
      const p = toViewBox(e.clientX, e.clientY);
      if (p) {
        // Capped per event: a mouse wheel notch (~100) zooms ~1.28×, a pinch sends many small steps
        setView((v) => zoomAt(v, p, Math.exp(-Math.max(-25, Math.min(25, e.deltaY)) * 0.01)));
      }
    };
    svg.addEventListener('wheel', onWheel, { passive: false });
    return () => svg.removeEventListener('wheel', onWheel);
  });

  const svgProps = {
    onPointerDown: (e: React.PointerEvent<SVGSVGElement>) => {
      if (e.button === 0) {
        drag.current = { pointer: e.pointerId, x: e.clientX, y: e.clientY, view: shown, moved: false };
      }
    },
    onPointerMove: (e: React.PointerEvent<SVGSVGElement>) => {
      const d = drag.current;
      const m = toViewBox(0, 0);
      if (!d || d.pointer !== e.pointerId || !m) {
        return;
      }
      const [dx, dy] = [e.clientX - d.x, e.clientY - d.y];
      if (!d.moved && Math.hypot(dx, dy) < DRAG_THRESHOLD) {
        return;
      }
      if (!d.moved) {
        // Capture only once it's a drag, so a plain click still reaches the card under the pointer
        d.moved = true;
        setDragging(true);
        e.currentTarget.setPointerCapture(e.pointerId);
      }
      setView(panBy(d.view, dx / m.scale, dy / m.scale));
    },
    onPointerUp: () => {
      justDragged.current = !!drag.current?.moved;
      drag.current = null;
      setDragging(false);
    },
    // A drag that ends on a card isn't a click on it
    onClickCapture: (e: React.MouseEvent) => {
      if (justDragged.current) {
        e.stopPropagation();
        justDragged.current = false;
      }
    },
  };

  const center = { x: vb.x + vb.width / 2, y: vb.y + vb.height / 2 };
  return {
    svgRef,
    svgProps: { ...svgProps, onPointerCancel: svgProps.onPointerUp },
    /** The view drawn now (eased, dragged, or at rest). */
    view: shown,
    homeKey,
    rest,
    tween,
    moving,
    dragging,
    settled: state.settled,
    /**
     * The viewer picked on this graph: a click on a card (undefined: the root, All). Picking what is picked already
     * changes no focus, so the view is eased to the card (or home) here.
     */
    markPicked: (id?: string) => {
      dispatch({ type: 'picked' });
      if ((id ?? '') !== focusEntity) {
        return;
      }
      if (!card) {
        ease(home, true);
        return;
      }
      ease(pickTarget(fit, card, scaleOf(latest.current.view.k, state.userSet), focused), !state.userSet);
    },
    zoomButton: (factor: number) => ease((v) => zoomAt(v, center, factor)),
    // 1:1: the cards at their natural size on screen, around the middle of what is shown
    actualSize: () => {
      const m = toViewBox(0, 0);
      if (m) {
        ease((v) => zoomAt(v, center, 1 / m.scale / v.k));
      }
    },
    /** Fit shows the whole graph whatever is picked. */
    fitWhole: () => ease(whole, true),
    /** The viewer's own zoom or position is set: Fit hands the view back to the automatic one. */
    userSet: state.userSet,
    /** The camera's reading of the screen scale: the view box drawn on the panel ("meet"). */
    onScreen: Math.min(panel.width / vb.width, panel.height / vb.height) || 1,
  };
}
