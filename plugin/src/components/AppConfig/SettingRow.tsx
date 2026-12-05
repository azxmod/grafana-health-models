import React, { ReactNode, useContext, useId } from 'react';
import { css } from '@emotion/css';
import { GrafanaTheme2 } from '@grafana/data';
import { useStyles2 } from '@grafana/ui';

import { FieldLabel } from '../FieldLabel';
import { LockSlotContext, lockControls, ProvisionedMark } from '../ProvisionedMark';

interface Props {
  label: string;
  /** One line of help. */
  help?: ReactNode;
  /** One short line next to the label: what the backend sees of the setting (green when ok, else a warning). */
  status?: { ok: boolean; text: string };
  /** The settings file manages the setting: a Provisioned mark by the label (the control is the caller's to disable). */
  provisioned?: boolean;
  /** Where the settings file got it, for the lock tooltip ("from $NAME"). */
  provisionedAt?: string;
  /** The settings API locked it (not the file): the mark says so. */
  provisionedApi?: boolean;
  /** Why the setting can't be saved. */
  error?: string;
  /** Rows that hold a table use the whole width under the label. */
  wide?: boolean;
  children: ReactNode;
}

/**
 * One setting as a row of a table: Grafana's Label with its description (the Field label style) on the left, the control on the right, like Grafana's own
 * settings pages. Below 800 px the two stack. The control carries its own accessible name; the row's label names its
 * group of controls.
 */
export function SettingRow({
  label,
  help,
  error,
  status,
  wide,
  provisioned,
  provisionedAt,
  provisionedApi,
  children,
}: Props) {
  const s = useStyles2(getStyles);
  const id = useId();
  // A box with a locked row reserves the same slot at the right of every row, so no control moves and the locks line up
  const slot = useContext(LockSlotContext);
  return (
    <div className={wide ? s.wide : slot ? s.rowSlot : s.row} role="group" aria-labelledby={id}>
      <div className={s.label}>
        <div id={id}>
          <FieldLabel description={help}>
            {label}
            {status && (
              <span role="status" title={status.text} className={status.ok ? s.ok : s.bad}>
                {status.text}
              </span>
            )}
          </FieldLabel>
        </div>
      </div>
      <div className={provisioned ? `${s.control} ${s.locked}` : s.control}>
        {provisioned ? lockControls(children) : children}
        {error && <div className={s.error}>{error}</div>}
      </div>
      {slot && (
        <div className={s.lock}>{provisioned && <ProvisionedMark at={provisionedAt} api={provisionedApi} />}</div>
      )}
    </div>
  );
}

const getStyles = (theme: GrafanaTheme2) => {
  const base = css`
    display: grid;
    gap: ${theme.spacing(0.5, 3)};
    padding: ${theme.spacing(1, 0)};
    border-bottom: 1px solid ${theme.colors.border.weak};
    align-items: start;
  `;
  return {
    row: css`
      ${base};
      grid-template-columns: minmax(220px, 2fr) minmax(0, 3fr);
      @media (max-width: 800px) {
        grid-template-columns: 1fr;
      }
    `,
    rowSlot: css`
      ${base};
      grid-template-columns: minmax(220px, 2fr) minmax(0, 3fr) ${theme.spacing(2.5)};
      @media (max-width: 800px) {
        grid-template-columns: 1fr;
      }
    `,
    wide: css`
      ${base};
      grid-template-columns: 1fr;
    `,
    ok: css`
      display: inline-block;
      max-width: 60ch;
      overflow: hidden;
      text-overflow: ellipsis;
      white-space: nowrap;
      vertical-align: bottom;
      margin-left: ${theme.spacing(1.5)};
      font-weight: ${theme.typography.fontWeightRegular};
      color: ${theme.colors.success.text};
    `,
    bad: css`
      display: inline-block;
      max-width: 60ch;
      overflow: hidden;
      text-overflow: ellipsis;
      white-space: nowrap;
      vertical-align: bottom;
      margin-left: ${theme.spacing(1.5)};
      font-weight: ${theme.typography.fontWeightRegular};
      color: ${theme.colors.warning.text};
    `,
    // The lock of a locked row is the last thing in the row, in the slot every row of the box reserves
    lock: css`
      display: flex;
      justify-content: flex-end;
      padding-top: ${theme.spacing(0.75)};
      @media (max-width: 800px) {
        display: none;
      }
    `,
    // A long name (an unlisted model shown by its ID) breaks inside its own column
    label: css`
      min-width: 0;
      overflow-wrap: anywhere;
    `,
    // Grafana's radio group lets the selected option keep its accent when disabled: a locked row shows the selected option greyed like the rest
    locked: css`
      input:disabled:checked + label {
        color: ${theme.colors.text.disabled};
        background: ${theme.colors.action.disabledBackground};
        border-color: ${theme.colors.action.disabledBackground};
      }
    `,
    control: css`
      position: relative;
      min-width: 0;
    `,
    error: css`
      color: ${theme.colors.error.text};
      font-size: ${theme.typography.bodySmall.fontSize};
    `,
  };
};
