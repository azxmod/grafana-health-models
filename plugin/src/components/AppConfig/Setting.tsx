import React, { ComponentProps, ReactElement, ReactNode, useId } from 'react';
import { css } from '@emotion/css';
import { GrafanaTheme2 } from '@grafana/data';
import { Field, Icon, useStyles2 } from '@grafana/ui';

import { FieldLabel } from '../FieldLabel';

/** Input widths by kind of value, in Grafana's spacing units (8 px): IDs and URLs about 48 characters, numbers about 12, a port about 10. */
export const WIDTH = { id: 48, short: 24, number: 12, port: 10 } as const;

interface Props {
  label: string;
  /** One sentence, with "Default: …" where the setting has one. */
  description?: ReactNode;
  /** The environment variable that provisions it, shown in a provisioned page. */
  env?: string;
  /** Provisioning owns the settings: a row of label, value and variable instead of a control. */
  managed?: boolean;
  /** What a provisioned page shows: the value; empty shows `fallback`. */
  value?: string;
  /** What an empty setting means, such as "400d" (shown as "Default (400d)"); none: "Not set". */
  fallback?: string;
  /** Why the setting can't be saved. */
  error?: string;
  /** The control, in an editable page. */
  children: ReactElement;
}

/**
 * One setting of the Configuration page: Grafana's Field (label, one-sentence description, control) in an editable page,
 * and in a provisioned page a read-only row of the label, the value (or Default, or Not set) and the environment variable
 * that sets it. The control carries its own accessible name.
 */
export function Setting({ label, description, env, managed, value, fallback, error, children }: Props) {
  const s = useStyles2(getStyles);
  const id = useId();
  if (managed) {
    const text = value?.trim();
    return (
      <div className={s.row} role="group" aria-labelledby={id}>
        <div id={id}>
          <FieldLabel description={description}>{label}</FieldLabel>
        </div>
        <div className={text ? s.value : s.unset}>{text || (fallback ? `Default (${fallback})` : 'Not set')}</div>
        {env && <code className={s.env}>{env}</code>}
      </div>
    );
  }
  return (
    <Field label={<FieldLabel description={description}>{label}</FieldLabel>} invalid={!!error} error={error}>
      {children as ComponentProps<typeof Field>['children']}
    </Field>
  );
}

/** A live check in a box's title row: what the backend sees of the connection. */
export function Check({ state }: { state?: { ok: boolean; text: string } }) {
  const s = useStyles2(getStyles);
  if (!state) {
    return null;
  }
  return (
    <span role="status" title={state.text} className={state.ok ? s.ok : s.bad}>
      <Icon name={state.ok ? 'check-circle' : 'exclamation-triangle'} size="sm" />
      <span className={s.checkText}>{state.text}</span>
    </span>
  );
}

const getStyles = (theme: GrafanaTheme2) => ({
  row: css`
    display: grid;
    grid-template-columns: minmax(220px, 3fr) minmax(0, 2fr) minmax(0, 3fr);
    gap: ${theme.spacing(0.5, 3)};
    align-items: start;
    padding: ${theme.spacing(1, 0)};
    border-bottom: 1px solid ${theme.colors.border.weak};
    &:last-child {
      border-bottom: 0;
    }
    @media (max-width: 800px) {
      grid-template-columns: 1fr;
    }
  `,
  value: css`
    overflow-wrap: anywhere;
    padding-top: ${theme.spacing(0.25)};
  `,
  unset: css`
    color: ${theme.colors.text.secondary};
    padding-top: ${theme.spacing(0.25)};
  `,
  env: css`
    justify-self: start;
    max-width: 100%;
    white-space: normal;
    color: ${theme.colors.text.secondary};
    overflow-wrap: anywhere;
  `,
  ok: css`
    display: inline-flex;
    align-items: center;
    gap: ${theme.spacing(0.5)};
    max-width: 60ch;
    color: ${theme.colors.success.text};
  `,
  bad: css`
    display: inline-flex;
    align-items: center;
    gap: ${theme.spacing(0.5)};
    max-width: 60ch;
    color: ${theme.colors.warning.text};
  `,
  checkText: css`
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  `,
});
