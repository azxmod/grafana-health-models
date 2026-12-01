import React from 'react';
import { css } from '@emotion/css';
import { GrafanaTheme2 } from '@grafana/data';
import { Text, useStyles2 } from '@grafana/ui';
import { SkeletonRows } from './Skeleton';

/**
 * What every app page shows its content in: a header row (one height on every page: the box's tabs or a sentence at the left, its filters at the
 * right, or nothing: an empty row, kept for the pages that line up, while `header={null}` leaves the row out), the content in a panel of its own, and an optional footer. The page and its sections are there at
 * once; each fills in on its own. `padded` puts padding in the panel, for content that is not a list.
 */
export function HomeBox({
  header,
  footer,
  children,
  testId,
  padded,
}: {
  header?: React.ReactNode;
  footer?: React.ReactNode;
  children: React.ReactNode;
  testId?: string;
  padded?: boolean;
}) {
  const s = useStyles2(getStyles);
  return (
    <section className={s.box} data-testid={testId} data-app-box>
      {header !== null && (
        <div className={s.header} data-testid="box-header">
          {header}
        </div>
      )}
      <div className={`${s.panel} ${padded ? s.padded : ''}`}>{children}</div>
      {footer && <div className={s.footer}>{footer}</div>}
    </section>
  );
}

/** The left of a header row when it has neither tabs nor a title: one line in secondary text. */
export function BoxHint({ children }: { children: string }) {
  const s = useStyles2(getStyles);
  // It shrinks and is cut with an ellipsis before the filters beside it wrap to a second line: the header keeps one height
  return (
    <div className={s.hint} title={children}>
      <Text color="secondary">{children}</Text>
    </div>
  );
}

/** Rows standing in for the list while it is read: gray bars in the shape of a model row (Skeleton.tsx). */
export function PlaceholderRows({ count = 1 }: { count?: number }) {
  return <SkeletonRows count={count} testId="placeholder-rows" />;
}

export const getStyles = (theme: GrafanaTheme2) => ({
  // No box of its own: the header row, then the list's panel, 16 px apart
  box: css({
    display: 'flex',
    flexDirection: 'column',
    gap: theme.spacing(2),
  }),
  header: css({
    minHeight: theme.spacing(5),
    display: 'flex',
    alignItems: 'center',
    justifyContent: 'space-between',
    gap: theme.spacing(2),
    flexWrap: 'wrap',
  }),
  hint: css({
    flex: '1 1 0',
    minWidth: theme.spacing(12),
    overflow: 'hidden',
    textOverflow: 'ellipsis',
    whiteSpace: 'nowrap',
  }),
  padded: css({ padding: theme.spacing(2.5) }),
  // The list's own surface
  panel: css({
    background: theme.colors.background.primary,
    borderRadius: 8,
    overflow: 'hidden',
  }),
  footer: css({ padding: theme.spacing(0, 0.5) }),
});
