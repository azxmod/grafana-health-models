import React, { ReactNode } from 'react';
import { css } from '@emotion/css';
import { GrafanaTheme2 } from '@grafana/data';
import { Label, useStyles2 } from '@grafana/ui';

// One label style for the drawers and the setting rows: Grafana's Label (weight 500) at the size of the controls' text
// (14 px), not its small 12 px, with Grafana's own small secondary description under it. Where a Field takes the label
// (`label={<LabelText>…</LabelText>}`), LabelText sets the size inside Grafana's Label.

const getStyles = (theme: GrafanaTheme2) => ({
  label: css({ fontSize: theme.typography.body.fontSize }),
  // One line height, so labels on a row sit on one baseline whatever the control under them
  text: css({ fontSize: theme.typography.body.fontSize, display: 'inline-block', lineHeight: '22px' }),
});

/** Grafana's Label with its description, the label at the controls' text size. */
export function FieldLabel({
  children,
  description,
  htmlFor,
}: {
  children: ReactNode;
  description?: ReactNode;
  htmlFor?: string;
}) {
  const s = useStyles2(getStyles);
  return (
    <Label className={s.label} description={description} htmlFor={htmlFor}>
      {children}
    </Label>
  );
}

/** The text of a Field's label (its `label` prop) at the controls' text size. */
export function LabelText({ children }: { children: ReactNode }) {
  const s = useStyles2(getStyles);
  return <span className={s.text}>{children}</span>;
}
