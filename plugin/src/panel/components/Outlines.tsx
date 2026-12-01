import React, { useMemo } from 'react';
import { useTheme2 } from '@grafana/ui';

import { Outline } from '../graphLayout';
import { CORNER_RADIUS, outlinePath } from '../outlinePath';

// Opacity of cards and edges outside the focused entity's part of the graph, and of the context
export const DIMMED = 0.25;

interface Props {
  outlines: Outline[];
  /** The model each outline is round, by its key: the hover over the frame. */
  names?: Map<string, string>;
  /** The key of the outline of the picked entity's group: drawn lit (solid, stronger). The groups inside it stay as they are. */
  picked?: string;
}

/**
 * An outline round each group of cards: the model's own, solid, then each opened nested group's, dashed, the outer ones
 * first. Each is one closed path round the polygon the layout made of it (outlinePath: one corner radius),
 * stroked and then filled with the background, which leaves the stroke only along the outside. The picked entity's
 * group is solid and stronger, and no other.
 */
export const Outlines = React.memo(function Outlines({ outlines, names, picked }: Props) {
  const theme = useTheme2();
  const paths = useMemo(() => outlines.map((o) => outlinePath(o.polygon, CORNER_RADIUS)), [outlines]);
  return (
    <>
      {outlines.map((o, i) => {
        const own = o.key === '';
        const lit = picked === o.key;
        return (
          <g key={o.key || 'own'} data-testid={own ? 'model-frame' : 'nested-frame'} data-highlight={lit || undefined}>
            {names?.get(o.key) && <title>{names.get(o.key)}</title>}
            <path
              d={paths[i]}
              fill="none"
              stroke={own ? theme.colors.border.strong : theme.colors.border.medium}
              strokeWidth={2}
              strokeDasharray={own ? undefined : '5 4'}
            />
            <path d={paths[i]} fill={theme.colors.background.primary} />
          </g>
        );
      })}
      {/* The picked group's line is drawn last, over every other outline (the groups inside it, its neighbors), so no edge of it is hidden */}
      {outlines.map(
        (o, i) =>
          picked === o.key && (
            <path
              key={`lit-${o.key}`}
              d={paths[i]}
              fill="none"
              stroke={theme.colors.text.secondary}
              strokeWidth={3}
              data-testid="picked-frame"
              pointerEvents="none"
            />
          )
      )}
    </>
  );
});
