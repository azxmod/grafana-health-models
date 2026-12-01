import React, { useState } from 'react';
import { css } from '@emotion/css';
import { colorManipulator, GrafanaTheme2 } from '@grafana/data';
import { useStyles2, useTheme2 } from '@grafana/ui';

import { STATE_BADGE, STATE_COLORS, STATE_GLYPHS } from '../data';
import { cardIcon } from '../icons';
import { leftOutText, maintenanceUntilText } from '../maintenance';
import { PositionedNode } from '../graphLayout';
import { HealthState, GraphNode } from '../types';
import { IconSvg, InlineIcon } from './InlineIcon';

export const CARD_W = 180;
export const CARD_H = 64;
// The card like the portal's: the icon and name above a divider, the state badge and what the entity is below
const HEADER_H = 38;
const ICON = 20;
export const BADGE_H = 18;

interface Props {
  node: PositionedNode;
  /** The entity whose drawer is open: a ring around its card. */
  /** The selection ring's opacity, 0 to 1 (it fades between two picks). */
  ring: number;
  /** Dimmed outside the focused entity's part of the graph. */
  opacity: number;
  clickable: boolean;
  onClick: (id: string) => void;
  /** The hover text in place of the entity's own (a card of a nested model: "Opens <model>"). */
  hint?: string;
  /** The mark of a folded card opens the model it stands for (a card without this has a mark that only says so). */
  onOpenFolded?: (id: string) => void;
}

/**
 * One entity's card in the graph, like the portal's: the icon and name above a divider, the state as a filled badge
 * and the impact as a circled arrow below it, then what the entity is (resource type) or its health
 * objective; the alert badge on the top-right corner, the failing signals' badge on the top-left. SVG, its icons
 * inline (InlineIcon).
 */
export const NodeCard = React.memo(function NodeCard({
  node: n,
  ring,
  opacity,
  clickable,
  onClick,
  hint,
  onOpenFolded,
}: Props) {
  const theme = useTheme2();
  const styles = useStyles2(getStyles);
  // A click hides the hover tooltip until the pointer leaves: it would stay open over what the click shows
  const [clicked, setClicked] = useState(false);
  const color = STATE_COLORS[n.state];
  // Opaque tint over the panel background, so edges never show through a card
  const fill = (color: string) =>
    colorManipulator
      .onBackground(colorManipulator.alpha(color, theme.isDark ? 0.18 : 0.12), theme.colors.background.primary)
      .toHexString();
  return (
    <g
      data-testid="health-graph-card"
      className={clickable ? styles.clickable : undefined}
      transform={`translate(${n.x - CARD_W / 2}, ${n.y - CARD_H / 2})`}
      opacity={opacity}
      onClick={() => {
        setClicked(true);
        onClick(n.id);
      }}
      onPointerLeave={() => setClicked(false)}
    >
      {!clicked && <title>{hint ?? tooltip(n)}</title>}
      {ring > 0 && (
        <rect
          x={-5}
          y={-5}
          width={CARD_W + 10}
          height={CARD_H + 10}
          rx={9}
          fill="none"
          stroke={theme.colors.primary.border}
          strokeWidth={3}
          opacity={ring}
        />
      )}
      <rect width={CARD_W} height={CARD_H} rx={6} fill={fill(color)} stroke={color} strokeWidth={2} />
      <InlineIcon
        name={cardIcon(n.typeIcon, n.icon, n.depth === 0)}
        size="lg"
        x={10}
        y={(HEADER_H - ICON) / 2}
        style={{ color }}
      />
      {/* The root is named after the model: a long name gets a smaller font rather than cut off */}
      <text x={38} y={n.shows ? 16 : HEADER_H / 2 + 5} className={styles.title} style={rootTitleStyle(n)}>
        {truncate(n.shows || n.title, n.depth === 0 ? 25 : 18)}
      </text>
      {/* A folded card is named for the entity it nests; the nesting entity's own name is small, under it */}
      {n.shows ? (
        <text x={38} y={30} className={styles.shows}>
          {truncate(n.title, 22)}
        </text>
      ) : null}
      <line x1={6} x2={CARD_W - 6} y1={HEADER_H} y2={HEADER_H} className={styles.divider} />
      {/* The state as a filled badge, as in the portal's cards; then what the entity is and its objective */}
      <StateBadge state={n.state} x={16} y={(HEADER_H + CARD_H) / 2} />
      {isReduced(n.subtitle) && (
        <ImpactBadge impact={n.subtitle} x={33} y={(HEADER_H + CARD_H) / 2} className={styles.impact} />
      )}
      <text x={isReduced(n.subtitle) ? 46 : 30} y={(HEADER_H + CARD_H) / 2 + 4} className={styles.state}>
        {kindLabel(n) && <tspan className={styles.objective}>{kindLabel(n)}</tspan>}
        {n.objective != null && (
          <tspan
            dx={kindLabel(n) ? 6 : 0}
            className={n.achieved != null && n.achieved < n.objective ? styles.objectiveMissed : styles.objective}
          >
            {objectiveLabel(n.objective, n.achieved)}
          </tspan>
        )}
      </text>
      {n.leftOut ? (
        <g data-testid="left-out-mark">
          <title>{leftOutText(n.leftOut)}</title>
          <IconSvg name="wrench" px={14} x={CARD_W - 24} y={HEADER_H + 2} />
        </g>
      ) : null}
      {n.signalError ? (
        <g data-testid="signal-error-mark">
          <title>{errorText(n.signalError)}</title>
          <IconSvg name="exclamation-circle" px={14} x={CARD_W - (n.leftOut ? 42 : 24)} y={HEADER_H + 2} />
        </g>
      ) : null}
      {n.folds ? (
        <g
          data-testid="nested-entity-mark"
          className={onOpenFolded ? styles.clickable : undefined}
          onClick={(e) => {
            if (onOpenFolded && n.nestedModel) {
              e.stopPropagation();
              onOpenFolded(n.id);
            }
          }}
        >
          <title>{nestedEntityText(n.nestedModelName, !!onOpenFolded)}</title>
          {/* a target big enough to hit */}
          <rect
            x={CARD_W - 30 - 18 * (Number(!!n.leftOut) + Number(!!n.signalError))}
            y={HEADER_H}
            width={24}
            height={24}
            fill="transparent"
          />
          <IconSvg
            name="external-link-alt"
            px={14}
            x={CARD_W - 24 - 18 * (Number(!!n.leftOut) + Number(!!n.signalError))}
            y={HEADER_H + 2}
          />
        </g>
      ) : null}
      {n.alerts ? <AlertBadge alerts={n.alerts} active={n.activeAlerts ?? 0} styles={styles} /> : null}
      {n.issues?.length ? (
        <IssueBadge count={n.issues.length} state={n.issueState ?? 'Degraded'} styles={styles} />
      ) : null}
      {n.maintenance ? <MaintenanceBadge until={n.maintenance} styles={styles} /> : null}
      {n.sharedBy?.length || n.sharedWith ? (
        <SharedBadge styles={styles} compact={!!n.maintenance} label={n.sharedBy?.length ? 'Shared' : 'Nested'} />
      ) : null}
    </g>
  );
});

/** "99.4/99 %": achieved in the time range (as precise as the objective, at least one decimal) against the objective; "–/99 %" when nothing is known yet.
 * Compact, as it shares a line with the state; the tooltip spells it out. */
const objectiveLabel = (objective: number, achieved?: number) =>
  `${achieved != null ? formatAchieved(achieved, objective) : '–'}/${formatObjective(objective)} %`;
// A health objective as it was set (99.999 stays 99.999), to four decimals at most
const formatObjective = (v: number) => String(Math.round(v * 1e4) / 1e4);
// As many decimals as the objective shows, at least one, never rounded up: an objective missed by a hair never reads
// as met (97.6 against 99.5, 99.998 against 99.999)
const formatAchieved = (v: number, objective: number) => {
  const f = 10 ** Math.max(1, formatObjective(objective).split('.')[1]?.length ?? 0);
  return String(Math.floor(v * f) / f);
};
// Two decimals at most, and never rounded up to 100 when the entity wasn't healthy all the time
const formatPct = (v: number) => String(Math.floor(v * 100) / 100);

/** The state as the portal's cards show it: a circle in the state's color with a white glyph (STATE_BADGE). */
const StateBadge = ({ state, x, y }: { state: HealthState; x: number; y: number }) => {
  const glyph = STATE_GLYPHS[state];
  const b = STATE_BADGE;
  return (
    <g>
      <title>{state}</title>
      <circle cx={x} cy={y} r={b.radius} fill={STATE_COLORS[state]} />
      {glyph ? (
        <foreignObject x={x - 6} y={y - 6} width={12} height={12}>
          <InlineIcon name={glyph} size="xs" style={{ color: b.color, display: 'block' }} />
        </foreignObject>
      ) : (
        <text x={x} y={y + 4} textAnchor="middle" fontSize={b.unknownSize} fontWeight={b.unknownWeight} fill={b.color}>
          {b.unknown}
        </text>
      )}
    </g>
  );
};

/** Limited and Suppressed impact (the node's subtitle): the entity counts less, or not at all, in its parents' state. */
const isReduced = (impact?: string): impact is 'Limited' | 'Suppressed' =>
  impact === 'Limited' || impact === 'Suppressed';

/** The impact as the portal's cards show it: a circled arrow down, Limited one, Suppressed two. */
const ImpactBadge = ({
  impact,
  x,
  y,
  className,
}: {
  impact: 'Limited' | 'Suppressed';
  x: number;
  y: number;
  className: string;
}) => {
  const arrow = (ax: number, head: number) => (
    <path
      key={ax}
      d={`M${ax} ${y - 3.5}V${y + 3.5}M${ax - head} ${y + 3.5 - head}L${ax} ${y + 3.5}L${ax + head} ${y + 3.5 - head}`}
    />
  );
  return (
    <g className={className}>
      <title>{`Impact: ${impact}`}</title>
      <circle cx={x} cy={y} r={6.5} />
      {impact === 'Limited' ? arrow(x, 2.5) : [arrow(x - 1.8, 1.5), arrow(x + 1.8, 1.5)]}
    </g>
  );
};

// The characters the card's footer holds after the state badge (and three fewer after an impact badge)
const LINE_CHARS = 25;

/** The resource's type when there's room (no objective shown). */
const kindLabel = (n: GraphNode): string => {
  if (!n.resourceType || n.objective != null) {
    return '';
  }
  return truncate(n.resourceType, LINE_CHARS - (isReduced(n.subtitle) ? 3 : 0));
};

/** What the mark of a folded card says: the card is an entity of another model. */
const nestedEntityText = (model?: string, opens = false) =>
  `An entity of ${model ? `the model ${model}` : 'another model'}, nested here${opens ? '. Click the mark to open it' : ''}`;

const tooltip = (n: {
  title: string;
  state: string;
  subtitle?: string;
  alerts?: number;
  activeAlerts?: number;
  objective?: number;
  achieved?: number;
  issues?: string[];
  signalError?: string;
  resourceType?: string;
  maintenance?: number;
  leftOut?: number;
  model?: string;
  sharedWith?: string;
  sharedWithTitle?: string;
  sharedBy?: string[];
  folds?: string;
  shows?: string;
  nestedModelName?: string;
}) =>
  [
    n.shows || n.title,
    `State: ${n.state}`,
    n.resourceType && `Resource type: ${n.resourceType}`,
    n.subtitle && `Impact: ${n.subtitle}`,
    n.objective != null &&
      `Health objective: ${formatObjective(n.objective)} %, achieved in time range: ${
        n.achieved != null ? `${formatPct(n.achieved)} %` : 'unknown'
      }`,
    n.issues?.length && ['Failing signals:', ...n.issues.map((i) => `  ${i}`)].join('\n'),
    n.signalError && errorText(n.signalError),
    n.maintenance && maintenanceUntilText(n.maintenance),
    n.leftOut && leftOutText(n.leftOut),
    n.alerts &&
      `Incidents in time range: ${n.alerts}${n.activeAlerts ? ` (${n.activeAlerts} active)` : ', all resolved'}, as the Alerts page lists them in its History`,
    // A card of a nested model: that model's name, on a line of its own
    n.model,
    n.folds && nestedEntityText(n.nestedModelName),
    n.shows && `Nesting entity: ${n.title}`,
    n.sharedBy?.length && `Shared: also nested by ${n.sharedBy.join(', ')}`,
    n.sharedWith && `Nested: drawn in full under ${n.sharedWithTitle ?? 'another entity'}; a click goes there`,
  ]
    .filter(Boolean)
    .join('\n');

/** A bell and the alert count on the card's top-right corner: red while any alert is active, muted when all are resolved. */
const AlertBadge = ({
  alerts,
  active,
  styles,
}: {
  alerts: number;
  active: number;
  styles: ReturnType<typeof getStyles>;
}) => {
  const label = String(active || alerts);
  const width = 30 + label.length * 7;
  return (
    <foreignObject x={CARD_W - width + 8} y={-BADGE_H / 2} width={width} height={BADGE_H}>
      <div className={active ? styles.badgeActive : styles.badgeResolved}>
        <InlineIcon name="bell" size="xs" />
        {label}
      </div>
    </foreignObject>
  );
};

/** A wrench and "Maintenance" on the card's bottom edge: the entity is in a maintenance window (its state is still the real one). */
export const MaintenanceBadge = ({ until, styles }: { until: number; styles: ReturnType<typeof getStyles> }) => {
  const width = 92;
  return (
    <foreignObject x={CARD_W - width - 6} y={CARD_H - BADGE_H / 2} width={width} height={BADGE_H}>
      <div className={styles.badgeMaintenance} title={maintenanceUntilText(until)} data-testid="maintenance-badge">
        <InlineIcon name="wrench" size="xs" />
        Maintenance
      </div>
    </foreignObject>
  );
};

/**
 * A link and "Shared" (the card that holds the full copy of a model several entities nest) or "Nested" (a closed card that
 * nests it, a click goes to the full copy) on the card's bottom edge, right of the state badge.
 */
const SharedBadge = ({
  styles,
  compact,
  label,
}: {
  styles: ReturnType<typeof getStyles>;
  compact: boolean;
  label: 'Shared' | 'Nested';
}) => {
  // the row also holds the Maintenance badge: the link alone then
  const width = compact ? 24 : 66;
  return (
    <foreignObject x={30} y={CARD_H - BADGE_H / 2} width={width} height={BADGE_H}>
      <div className={styles.badgeShared} data-testid={`${label.toLowerCase()}-badge`}>
        <InlineIcon name="link" size="xs" />
        {compact ? null : label}
      </div>
    </foreignObject>
  );
};

/** A warning sign and the number of failing signals on the card's top-left corner, in the worst one's color. */
const IssueBadge = ({
  count,
  state,
  styles,
}: {
  count: number;
  state: HealthState;
  styles: ReturnType<typeof getStyles>;
}) => {
  const width = 30 + String(count).length * 7;
  return (
    <foreignObject x={-8} y={-BADGE_H / 2} width={width} height={BADGE_H}>
      <div className={styles.badgeIssue} style={{ background: STATE_COLORS[state] }}>
        <InlineIcon name="exclamation-triangle" size="xs" />
        {count}
      </div>
    </foreignObject>
  );
};

// Up to 18 characters fit at 13 px; a root's longer model name (up to 25) shrinks to fit the card
const rootTitleStyle = (n: { depth: number; title: string }) =>
  n.depth === 0 && n.title.length > 18 ? { fontSize: n.title.length > 22 ? 10 : 11 } : undefined;
/** The card marker's tooltip: the first signal error, cut at 160 characters (the entity's details have all of it). */
const errorText = (error: string) => `Signal error: ${truncate(error, 160)}`;
const truncate = (s: string, max: number) => (s.length > max ? `${s.slice(0, max - 1)}…` : s);

const getStyles = (theme: GrafanaTheme2) => ({
  clickable: css({ cursor: 'pointer', '&:hover rect:first-of-type': { strokeWidth: 3 } }),
  divider: css({ stroke: theme.colors.border.medium, strokeWidth: 1 }),
  title: css({ fill: theme.colors.text.primary, fontSize: 13, fontWeight: theme.typography.fontWeightMedium }),
  state: css({ fontSize: 12 }),
  impact: css({
    fill: 'none',
    stroke: theme.colors.text.primary,
    strokeWidth: 1.2,
    strokeLinecap: 'round',
    strokeLinejoin: 'round',
  }),
  shows: css({ fontSize: 9, fill: theme.colors.text.primary }),
  objective: css({ fontSize: 10, fill: theme.colors.text.primary }),
  objectiveMissed: css({ fontSize: 10, fill: STATE_COLORS.Unhealthy, fontWeight: theme.typography.fontWeightMedium }),
  badgeActive: css(badge(), {
    background: STATE_COLORS.Unhealthy,
    color: theme.colors.getContrastText(STATE_COLORS.Unhealthy),
  }),
  badgeIssue: css(badge(), { color: '#000' }),
  badgeMaintenance: css(badge(), {
    background: theme.colors.primary.main,
    color: theme.colors.primary.contrastText,
  }),
  badgeShared: css(badge(), {
    background: theme.colors.background.secondary,
    color: theme.colors.text.primary,
    border: `1px solid ${theme.colors.border.strong}`,
  }),
  badgeResolved: css(badge(), {
    background: theme.colors.background.secondary,
    color: theme.colors.text.secondary,
    border: `1px solid ${theme.colors.border.medium}`,
  }),
});

const badge = () => ({
  display: 'flex',
  alignItems: 'center',
  justifyContent: 'center',
  gap: 3,
  height: BADGE_H,
  borderRadius: BADGE_H / 2,
  fontSize: 11,
  fontWeight: 500,
  lineHeight: 1,
});
