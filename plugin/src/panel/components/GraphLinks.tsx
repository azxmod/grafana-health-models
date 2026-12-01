import { useTheme2 } from '@grafana/ui';
import React from 'react';

import { STATE_COLORS } from '../data';
import { RoutedEdge } from '../graphLayout';
import { IMPACT_DASH, LABEL_SIZE, SUPPRESSED_FACTOR, impactLabelAt, reducedImpact } from '../impact';
import { HealthState } from '../types';
import { DIMMED } from './Outlines';

// Opacity of healthy links
const HEALTHY_LINK_OPACITY = 0.65;
const isFailing = (state?: HealthState) => state === 'Degraded' || state === 'Unhealthy';

interface Group {
  bad: boolean;
  ctx: boolean;
  /** Suppressed links: drawn faded, their labels not */
  faded: boolean;
  opacity: number;
  edges: RoutedEdge[];
}

/**
 * The links by failing or not and opacity (focus dimming, healthy links lighter), the failing ones last. A link into
 * or out of a card of another model is as dim as those cards (`context`), so this model's own links stand out.
 */
export function linkGroups(
  edges: RoutedEdge[],
  stateOf: Map<string, HealthState>,
  inNestedModel: Set<string>,
  context: boolean,
  dim: (...ids: string[]) => number,
  impactOf: Map<string, string | undefined> = new Map()
): Group[] {
  const byKey = new Map<string, Group>();
  for (const e of edges) {
    const target = stateOf.get(e.target);
    const bad = isFailing(target);
    const ctx = context && (inNestedModel.has(e.source) || inNestedModel.has(e.target));
    const opacity = ctx ? DIMMED : dim(e.source, e.target) * (bad || target === 'Unknown' ? 1 : HEALTHY_LINK_OPACITY);
    const faded = impactOf.get(e.target) === 'Suppressed';
    const key = `${bad}|${ctx}|${faded}|${opacity}`;
    (byKey.get(key) ?? byKey.set(key, { bad, ctx, faded, opacity, edges: [] }).get(key)!).edges.push(e);
  }
  return [...byKey.values()].sort((a, b) => Number(a.bad) - Number(b.bad) || a.opacity - b.opacity);
}

/** The dashes of a link: 6 on, 4 off. */
const DASH = [6, 4];
const DASH_PERIOD = DASH[0] + DASH[1];

/**
 * Anchors the dash pattern at the end of the link instead of its start, so the links that end in one card (and share
 * the last stretch to it, a merged link) draw their dashes in step there: two dashed lines of another phase on one
 * stretch would read as a solid line.
 */
export function anchorDashAtEnd(path: SVGPathElement | null, period = DASH_PERIOD) {
  if (path && typeof path.getTotalLength === 'function') {
    const length = path.getTotalLength();
    path.setAttribute('stroke-dashoffset', String((period - (length % period)) % period));
  }
}

interface Props {
  groups: Group[];
  stateOf: Map<string, HealthState>;
  /** A dashed connector marks where the model changes along an edge. */
  modelOf: Map<string, string | undefined>;
  /** A child's impact: Limited or Suppressed links are dashed, with a label near the child. */
  impactOf: Map<string, string | undefined>;
  /** The cards that stand for a nested entity as well as their own (a folded card): its links to the nested model's entities are that model's own. */
  foldedIds: Set<string>;
}

/** Whether a link crosses from one model into another: the models differ, unless the source is a card that folds the nested model's root, whose links are that model's own. */
export const crossesModel = (
  modelOf: Map<string, string | undefined>,
  foldedIds: Set<string>,
  source: string,
  target: string
) => !foldedIds.has(source) && (modelOf.get(source) ?? '') !== (modelOf.get(target) ?? '');

/** A group per opacity, so a stretch that several links share looks like one link. */
export function GraphLinks({ groups, stateOf, modelOf, foldedIds, impactOf }: Props) {
  const theme = useTheme2();
  return (
    <>
      {groups.map((g, i) => (
        <React.Fragment key={`${g.bad}|${g.ctx}|${g.faded}|${i}`}>
          <g style={{ opacity: g.opacity * (g.faded ? SUPPRESSED_FACTOR : 1) }}>
            {g.edges.map((e) => {
              const dash = reducedImpact(impactOf.get(e.target))
                ? IMPACT_DASH
                : stateOf.get(e.target) === 'Unknown' || crossesModel(modelOf, foldedIds, e.source, e.target)
                  ? DASH
                  : undefined;
              return (
                <path
                  key={`${e.source}->${e.target}`}
                  d={e.path}
                  fill="none"
                  stroke={STATE_COLORS[stateOf.get(e.target)!]}
                  strokeWidth={2}
                  strokeLinejoin="round"
                  ref={(el) => anchorDashAtEnd(el, dash ? dash[0] + dash[1] : undefined)}
                  strokeDasharray={dash?.join(' ')}
                />
              );
            })}
          </g>
          <g style={{ opacity: g.opacity }} pointerEvents="none">
            {g.edges.map((e) => {
              const impact = reducedImpact(impactOf.get(e.target));
              const at = impact && impactLabelAt(e.points);
              return at ? (
                <text
                  key={`${e.target}-impact`}
                  x={at.x}
                  y={at.y}
                  fontSize={LABEL_SIZE}
                  fill={theme.colors.text.secondary}
                  stroke={theme.colors.background.primary}
                  strokeWidth={3}
                  paintOrder="stroke"
                >
                  {impact}
                </text>
              ) : null;
            })}
          </g>
        </React.Fragment>
      ))}
    </>
  );
}
