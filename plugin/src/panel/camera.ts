import { Box } from './fit';
import { View } from './panzoom';

/**
 * The camera's state and its transitions: a reducer, so every change has one place and the hook (`useCamera`) holds no
 * other state of the view. The view itself is derived: the manual view while it belongs to the current home (the focus
 * and the graph's and panel's size), else the target the pick asks for.
 *
 * Once the viewer has set the view (a zoom button, the wheel, a drag: `userSet`) their scale stays, but a pick still centers the card (every pick does, the picked card again too, whatever the
 * view shows); a refresh or a new layout of the same model keeps the view (`clampView`), another model starts at its
 * home, and Fit hands the view back to the automatic behavior.
 */

/** What a moment at rest drew: the starting point of the next transition, and the scale a pick keeps. */
export interface Settled {
  view: View;
  focused: Set<string>;
  focusEntity: string;
}

/** A view the viewer set (pan, wheel, a zoom button) and the home it belongs to. */
export interface Manual {
  key: string;
  size: string;
  view: View;
}

export interface CameraState {
  manual: Manual;
  settled: Settled;
  /** The focus the tween last ran for: it follows the focus once the graph is laid out. */
  seenFocus: string;
  /** Counts the eased moves of the zoom buttons: with the focus it is the tween's key. */
  moveSeq: number;
  /** The viewer picked on this graph (a pick in the address when it opened is not one). */
  picked: boolean;
  /** The viewer set the zoom or the position themselves, and Fit has not given it back. */
  userSet: boolean;
  /** The model the graph is of: another one starts over. */
  model: string;
}

export type CameraAction =
  | { type: 'sync'; focus: string; model: string; adopt?: Manual }
  | { type: 'settle'; settled: Settled }
  | { type: 'set'; manual: Manual }
  | { type: 'ease'; from: View; manual: Manual; reset?: boolean }
  | { type: 'picked' };

export function cameraReducer(s: CameraState, a: CameraAction): CameraState {
  switch (a.type) {
    case 'sync':
      return {
        ...s,
        seenFocus: a.focus,
        manual: a.adopt ?? s.manual,
        model: a.model,
        userSet: a.model === s.model && s.userSet,
      };
    case 'settle':
      return { ...s, settled: a.settled };
    case 'set':
      return { ...s, manual: a.manual, userSet: true };
    case 'ease':
      return {
        ...s,
        settled: { ...s.settled, view: a.from },
        moveSeq: s.moveSeq + 1,
        manual: a.manual,
        userSet: !a.reset,
      };
    case 'picked':
      return s.picked ? s : { ...s, picked: true };
  }
}

/** A view moved so that the graph can't be lost: at least `keep` of the view box shows part of the graph box. */
export function clampView(view: View, vb: Box, graph: Box, keep = 48): View {
  const left = view.x + view.k * graph.x;
  const right = left + view.k * graph.width;
  const top = view.y + view.k * graph.y;
  const bottom = top + view.k * graph.height;
  let { x, y } = view;
  if (right < vb.x + keep) {
    x += vb.x + keep - right;
  } else if (left > vb.x + vb.width - keep) {
    x -= left - (vb.x + vb.width - keep);
  }
  if (bottom < vb.y + keep) {
    y += vb.y + keep - bottom;
  } else if (top > vb.y + vb.height - keep) {
    y -= top - (vb.y + vb.height - keep);
  }
  return x === view.x && y === view.y ? view : { ...view, x, y };
}
