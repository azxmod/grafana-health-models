import React from 'react';
import { css, keyframes } from '@emotion/css';
import { GrafanaTheme2 } from '@grafana/data';
import { useStyles2 } from '@grafana/ui';

/**
 * The placeholders every page, drawer and panel shows while its data is read, instead of a "Loading…" line: gray
 * shapes in the form of what comes, with a soft shimmer (still when the viewer prefers reduced motion). The section's
 * own header and tabs stay; only its body is a skeleton, sized like the last read (`count`), else a few rows.
 *
 * - `SkeletonRows`: list rows, a dot, a name line over a small line, a bar at the right (the model, alert and
 *   diagnostics lists).
 * - `SkeletonTimeline`: rows of an icon, a name and a long state bar (the entity drawer's History).
 * - `SkeletonDetails`: label and value rows (a details box).
 * - `SkeletonText`: lines of text, the last one short (a box of fields, a card, a drawer section).
 * - `SkeletonGraph`: cards joined by lines, as the graph's (the Graph tab and the graph panel).
 * - `skeletonBar`: the one bar style, for the rows that draw their own columns (model, team, window rows).
 *
 * Each shape is one region: `aria-busy` and a visually hidden "Loading". `testId` marks it for the tests.
 */
const shimmer = keyframes({ from: { backgroundPosition: '200% 0' }, to: { backgroundPosition: '-200% 0' } });

/** The style of one gray bar; spread it into a `css({...})`. */
export const skeletonBar = (theme: GrafanaTheme2) => ({
  display: 'block',
  borderRadius: theme.shape.radius.default,
  background: `linear-gradient(90deg, ${theme.colors.background.secondary} 25%, ${theme.colors.emphasize(theme.colors.background.secondary, 0.06)} 50%, ${theme.colors.background.secondary} 75%)`,
  backgroundSize: '200% 100%',
  '@media (prefers-reduced-motion: no-preference)': { animation: `${shimmer} 2.4s linear infinite` },
});

type Width = number | string;

/** One bar. */
export function SkeletonBar({ width = '100%', height = 12 }: { width?: Width; height?: number }) {
  const s = useStyles2(getStyles);
  return <span className={s.bar} style={{ width, height }} aria-hidden />;
}

/** The region around a skeleton: busy, with the word for screen readers. */
function Region({
  className,
  testId,
  label = 'Loading',
  children,
}: {
  className?: string;
  testId?: string;
  label?: string;
  children: React.ReactNode;
}) {
  const s = useStyles2(getStyles);
  return (
    <div className={className} aria-busy="true" role="status" data-testid={testId ?? 'skeleton'}>
      <span className={s.hidden}>{label}</span>
      {children}
    </div>
  );
}

/** List rows in the shape of a model row, between weak lines. */
export function SkeletonRows({ count = 1, testId }: { count?: number; testId?: string }) {
  const s = useStyles2(getStyles);
  return (
    <Region testId={testId}>
      {Array.from({ length: count }, (_, i) => (
        <div key={i} className={s.row}>
          <span className={`${s.bar} ${s.dot}`} aria-hidden />
          <div className={s.lines}>
            <SkeletonBar width={`${40 + ((i * 17) % 25)}%`} height={14} />
            <SkeletonBar width={`${25 + ((i * 11) % 20)}%`} height={10} />
          </div>
          <SkeletonBar width={150} height={10} />
        </div>
      ))}
    </Region>
  );
}

/** Rows of an icon, a name and a long bar: the timeline's entities. */
export function SkeletonTimeline({ count = 1, testId }: { count?: number; testId?: string }) {
  const s = useStyles2(getStyles);
  return (
    <Region testId={testId}>
      {Array.from({ length: count }, (_, i) => (
        <div key={i} className={s.timeline}>
          <span className={`${s.bar} ${s.icon}`} aria-hidden />
          <SkeletonBar width={`${70 + ((i * 23) % 50)}px`} height={12} />
          <span className={s.grow}>
            <SkeletonBar height={20} />
          </span>
        </div>
      ))}
    </Region>
  );
}

/** Lines of text, the last one shorter. */
export function SkeletonText({ lines = 3, testId }: { lines?: number; testId?: string }) {
  const s = useStyles2(getStyles);
  return (
    <Region testId={testId} className={s.text}>
      {Array.from({ length: lines }, (_, i) => (
        <SkeletonBar key={i} width={i === lines - 1 && lines > 1 ? '55%' : '100%'} height={12} />
      ))}
    </Region>
  );
}

/** Label and value rows: a short bar at the left, a longer one at the right (a details table). */
export function SkeletonDetails({ rows = 1, testId }: { rows?: number; testId?: string }) {
  const s = useStyles2(getStyles);
  return (
    <Region testId={testId} className={s.details}>
      {Array.from({ length: rows }, (_, i) => (
        <div key={i} className={s.detailRow}>
          <SkeletonBar width={`${55 + ((i * 13) % 30)}%`} height={12} />
          <SkeletonBar width={`${30 + ((i * 19) % 45)}%`} height={12} />
        </div>
      ))}
    </Region>
  );
}

// The graph's card at natural size (NodeCard) and its vertical gap (HealthGraphPanel)
const CARD = { w: 180, h: 64, gap: 24, rise: 72 };

/** A root card over two tiers of children, joined by lines, at the graph's own card size (never scaled). */
export function SkeletonGraph({ testId }: { testId?: string }) {
  const s = useStyles2(getStyles);
  const levels = [1, 2, 3];
  const width = 3 * CARD.w + 2 * CARD.gap;
  const total = levels.length * CARD.h + (levels.length - 1) * CARD.rise;
  return (
    <Region testId={testId} className={s.graph}>
      <svg width={width} height={total} aria-hidden>
        {levels.map((n, level) => {
          const y = level * (CARD.h + CARD.rise);
          const x = (i: number, of: number) =>
            (width - (of * CARD.w + (of - 1) * CARD.gap)) / 2 + i * (CARD.w + CARD.gap);
          return Array.from({ length: n }, (_, i) => (
            <g key={`${level}-${i}`}>
              {level > 0 && (
                <path
                  className={s.line}
                  d={`M${width / 2} ${y - CARD.rise / 2} H${x(i, n) + CARD.w / 2} V${y}`}
                  fill="none"
                />
              )}
              <rect className={s.card} x={x(i, n)} y={y} width={CARD.w} height={CARD.h} rx={6} />
            </g>
          ));
        })}
      </svg>
    </Region>
  );
}

const getStyles = (theme: GrafanaTheme2) => ({
  bar: css({ ...skeletonBar(theme) }),
  dot: css({ width: 10, height: 10, borderRadius: '50%', flex: 'none' }),
  icon: css({ width: 16, height: 16, flex: 'none' }),
  grow: css({ flex: 1, minWidth: 0, display: 'block' }),
  hidden: css({
    position: 'absolute',
    width: 1,
    height: 1,
    overflow: 'hidden',
    clip: 'rect(0 0 0 0)',
    whiteSpace: 'nowrap',
  }),
  row: css({
    display: 'flex',
    alignItems: 'center',
    gap: theme.spacing(2),
    padding: theme.spacing(1.5, 2),
    borderTop: `1px solid ${theme.colors.border.weak}`,
    '&:first-of-type': { borderTop: 'none' },
  }),
  lines: css({ flex: 1, display: 'flex', flexDirection: 'column', gap: theme.spacing(0.75) }),
  timeline: css({
    display: 'flex',
    alignItems: 'center',
    gap: theme.spacing(1.5),
    padding: theme.spacing(0.75, 0),
  }),
  details: css({ display: 'flex', flexDirection: 'column', gap: theme.spacing(1.75), padding: theme.spacing(1, 1) }),
  detailRow: css({ display: 'grid', gridTemplateColumns: '1fr 1fr', gap: theme.spacing(2), alignItems: 'center' }),
  text: css({ display: 'flex', flexDirection: 'column', gap: theme.spacing(1.25) }),
  graph: css({ display: 'flex', justifyContent: 'center', overflow: 'hidden', padding: theme.spacing(2, 0) }),
  card: css({ fill: theme.colors.background.secondary, stroke: theme.colors.border.weak }),
  line: css({ stroke: theme.colors.border.medium, strokeWidth: 1 }),
});
