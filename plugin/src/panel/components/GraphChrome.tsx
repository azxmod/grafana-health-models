import React from 'react';
import { GrafanaTheme2 } from '@grafana/data';
import { IconButton, useStyles2 } from '@grafana/ui';
import { css, cx } from '@emotion/css';
import { HealthState } from '../types';
import { STATE_COLORS } from '../data';
import { BUTTON_ZOOM } from '../useCamera';

/*
 * What the graph panel draws over its SVG, each a small component of HealthGraphPanel: the toolbar (Context, zoom,
 * Fit, actual size, Find), the layout error note, the state legend and the note that says how old the states are.
 */

export function GraphToolbar({
  untitled,
  context,
  zoomLabel,
  userSet,
  finding,
  onFinding,
  onZoom,
  onFit,
  onActualSize,
}: {
  /** An untitled panel has no header row, and Grafana's hover menu sits in the top-right corner: the toolbar goes below it. */
  untitled: boolean;
  context?: { on: boolean; onChange: (on: boolean) => void };
  zoomLabel: string;
  userSet: boolean;
  finding: boolean;
  onFinding: (finding: boolean) => void;
  onZoom: (factor: number) => void;
  onFit: () => void;
  onActualSize: () => void;
}) {
  const styles = useStyles2(getStyles);
  return (
    <div className={cx(styles.toolbar, untitled && styles.toolbarUntitled)}>
      {context && (
        <IconButton
          name="layer-group"
          variant={context.on ? 'primary' : 'secondary'}
          aria-pressed={context.on}
          tooltip="Context: the parent models above, the nested entities below, dimmed"
          data-testid="graph-context"
          onClick={() => context.onChange(!context.on)}
        />
      )}
      <IconButton name="search-plus" tooltip="Zoom in (or Ctrl/⌘ + scroll)" onClick={() => onZoom(BUTTON_ZOOM)} />
      <IconButton name="search-minus" tooltip="Zoom out" onClick={() => onZoom(1 / BUTTON_ZOOM)} />
      <IconButton
        name="expand-arrows"
        tooltip={zoomLabel}
        variant={userSet ? 'primary' : 'secondary'}
        onClick={onFit}
      />
      <IconButton name="compress-arrows" tooltip="Actual size (1:1)" onClick={onActualSize} />
      <IconButton
        name="search"
        variant={finding ? 'primary' : 'secondary'}
        aria-pressed={finding}
        tooltip="Find an entity"
        data-testid="graph-find"
        onClick={() => onFinding(!finding)}
      />
    </div>
  );
}

/** The layout of the cards on screen is the last good one: the new one could not be made. */
export function LayoutErrorNote({ error }: { error: string }) {
  const styles = useStyles2(getStyles);
  return (
    <div className={cx(styles.readNote, styles.readNoteStale, styles.layoutNote)} data-testid="layout-error">
      {"Can't refresh the layout, trying again: "}
      {error}
    </div>
  );
}

export function StateLegend() {
  const styles = useStyles2(getStyles);
  return (
    <div className={styles.legend} data-testid="graph-legend">
      {(Object.keys(STATE_COLORS) as HealthState[]).map((state) => (
        <span key={state} className={styles.legendItem}>
          <span className={styles.swatch} style={{ background: STATE_COLORS[state] }} />
          {state}
        </span>
      ))}
    </div>
  );
}

/** How old the states are (and the alerts' note), warning-colored when stale. */
export function ReadNote({ text, stale }: { text: string; stale: boolean }) {
  const styles = useStyles2(getStyles);
  return (
    <div className={cx(styles.readNote, stale && styles.readNoteStale)} data-testid="read-at">
      {text}
    </div>
  );
}

const getStyles = (theme: GrafanaTheme2) => ({
  toolbar: css({
    position: 'absolute',
    top: theme.spacing(0.5),
    right: theme.spacing(0.5),
    display: 'flex',
    gap: theme.spacing(0.5),
    padding: theme.spacing(0.5),
    borderRadius: theme.shape.radius.default,
    background: theme.colors.background.secondary,
    border: `1px solid ${theme.colors.border.weak}`,
  }),
  toolbarUntitled: css({ top: theme.spacing(4) }),
  readNote: css({
    position: 'absolute',
    left: theme.spacing(1),
    bottom: theme.spacing(0.5),
    fontSize: theme.typography.bodySmall.fontSize,
    color: theme.colors.text.secondary,
    pointerEvents: 'none',
  }),
  legend: css({
    position: 'absolute',
    right: theme.spacing(1.5),
    bottom: theme.spacing(0.5),
    display: 'flex',
    gap: theme.spacing(2),
    fontSize: theme.typography.bodySmall.fontSize,
    color: theme.colors.text.secondary,
    pointerEvents: 'none',
  }),
  legendItem: css({ display: 'flex', alignItems: 'center', gap: theme.spacing(0.5) }),
  swatch: css({ width: 10, height: 10, borderRadius: 2 }),
  layoutNote: css({ bottom: theme.spacing(2.5) }),
  readNoteStale: css({ color: theme.colors.warning.text }),
});
