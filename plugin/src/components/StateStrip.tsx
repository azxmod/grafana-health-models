import React from 'react';
import { css } from '@emotion/css';
import { GrafanaTheme2 } from '@grafana/data';
import { Tooltip, useStyles2 } from '@grafana/ui';

import { STATE_COLORS } from '../panel/data';
import { bucketSegments, NO_HISTORY, Segment } from '../pages/HealthModels/tiles';
import type { Strip } from '../pages/HealthModels/useTileData';
import { formatUserTime } from '../userTime';

const colorOf = (state: string): string => (STATE_COLORS as Record<string, string>)[state] ?? STATE_COLORS.Unknown;

/** How many parts the strip is drawn in: about a pixel each, so several states inside one pixel draw the worst. */
const STRIP_BUCKETS = 150;

/** The 24 h strip: a skeleton while reading, a gray bar when there is no history, else its segments, with no gap. */
export function StateStrip({
  strip,
  readable,
  href,
  onClick,
}: {
  strip?: Strip;
  readable: boolean;
  href?: string;
  onClick?: (e: React.MouseEvent) => void;
}) {
  const s = useStyles2(getStyles);
  if (!readable || (strip && 'failed' in strip)) {
    return (
      <Tooltip content="No state history to show for this model">
        <a
          data-col="strip"
          className={s.strip}
          href={href}
          onClick={onClick}
          tabIndex={-1}
          aria-hidden
          data-testid="state-strip-none"
        >
          <div className={s.none} style={{ flex: 1 }} />
        </a>
      </Tooltip>
    );
  }
  if (!strip) {
    return <div data-col="strip" className={`${s.strip} ${s.skeleton}`} data-testid="state-strip-loading" />;
  }
  return (
    // A link above the cover so the segments show their tooltips; keyboard users have the cover link
    <a
      data-col="strip"
      className={s.strip}
      href={href}
      onClick={onClick}
      tabIndex={-1}
      aria-hidden
      data-testid="state-strip"
    >
      {bucketSegments(strip.segments, STRIP_BUCKETS).map((g) => (
        <Tooltip key={g.from} content={segmentText(g)}>
          <div
            className={g.state === NO_HISTORY ? s.none : undefined}
            style={{ flex: g.to - g.from, background: g.state === NO_HISTORY ? undefined : colorOf(g.state) }}
          />
        </Tooltip>
      ))}
    </a>
  );
}

const segmentText = (g: Segment) => `${g.state}: ${formatUserTime(g.from)} to ${formatUserTime(g.to)}`;

const getStyles = (theme: GrafanaTheme2) => ({
  strip: css({
    display: 'flex',
    height: 10,
    borderRadius: 3,
    overflow: 'hidden',
    background: theme.colors.background.secondary,
    position: 'relative',
    zIndex: 1,
  }),
  none: css({
    background: `repeating-linear-gradient(45deg, ${theme.colors.border.medium}, ${theme.colors.border.medium} 3px, ${theme.colors.background.secondary} 3px, ${theme.colors.background.secondary} 6px)`,
  }),
  skeleton: css({ opacity: 0.6, pointerEvents: 'none' }),
});
