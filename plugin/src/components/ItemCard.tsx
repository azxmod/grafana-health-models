import React, { ReactNode } from 'react';
import { css } from '@emotion/css';
import { GrafanaTheme2 } from '@grafana/data';
import { useStyles2 } from '@grafana/ui';

interface Props {
  /** The first line: name, badge, summary; the actions go after `<ItemGrow />`. */
  head: ReactNode;
  /** Under the first line: a detail line, or the inline editor. */
  children?: ReactNode;
  /** The editor is open: the card has the primary border. */
  open?: boolean;
  testId?: string;
  /** A single row: list-row padding. */
  compact?: boolean;
}

/**
 * An item inside a box, the maintenance box's Targets look: an inner card with a first line (the name in bold, a
 * badge, a summary in secondary text, the actions at the right) and a second line of detail or the inline editor below
 * it. The border is the primary color while the editor is open.
 */
export function ItemCard({ head, children, open, testId, compact }: Props) {
  const s = useStyles2(getStyles);
  return (
    <div className={`${open ? s.boxOpen : s.box}${compact ? ` ${s.compact}` : ''}`} data-testid={testId}>
      <div className={s.head}>{head}</div>
      {children}
    </div>
  );
}

/** Pushes what follows it in the first line to the right. */
export const ItemGrow = () => {
  const s = useStyles2(getStyles);
  return <span className={s.grow} />;
};

const getStyles = (theme: GrafanaTheme2) => {
  const box = css`
    display: flex;
    flex-direction: column;
    gap: ${theme.spacing(1.5)};
    padding: ${theme.spacing(2)};
    border-radius: ${theme.shape.radius.default};
    background: ${theme.colors.background.secondary};
  `;
  return {
    box: css`
      ${box};
      border: 1px solid ${theme.colors.border.weak};
    `,
    boxOpen: css`
      ${box};
      border: 1px solid ${theme.colors.primary.border};
    `,
    compact: css`
      padding: ${theme.spacing(1, 1.5)};
      gap: ${theme.spacing(0.5)};
    `,
    head: css`
      display: flex;
      flex-wrap: wrap;
      align-items: center;
      gap: ${theme.spacing(2)};
    `,
    grow: css`
      flex: 1;
    `,
  };
};
