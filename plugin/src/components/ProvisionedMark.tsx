import React, { Children, cloneElement, createContext, isValidElement, ReactNode } from 'react';
import { css } from '@emotion/css';
import { GrafanaTheme2 } from '@grafana/data';
import { Badge, Icon, Tooltip, useStyles2 } from '@grafana/ui';

/*
 * The one standard for a setting the settings file sets (docs/contributing/design/settings-file.md). Every page goes through it, none
 * styles a locked control of its own:
 *
 *  - The lock (ProvisionedMark) is the last thing in its row, at the right edge of the box, after any button the row
 *    has. A box that has a locked row reserves that slot on every row (LockSlotContext, set by Section), so no control
 *    moves and the locks line up; SettingRow does it, for Teams and Models rows too (RelationRow). The tooltip is
 *    always "Set by the settings file".
 *  - The control gets Grafana's own `disabled` and, where it has one, `isClearable` false (lockControls): Select,
 *    RadioButtonGroup, Switch, Input, TagsInput and the others show Grafana's standard disabled look, with no active
 *    accent and no clear button. A locked row has no Edit or Remove.
 *  - The box has one Provisioned badge in its title row (ProvisionedBox, through Section's `provisioned`), whose tooltip
 *    names the locked settings.
 */

const getStyles = (theme: GrafanaTheme2) => ({
  mark: css({
    display: 'inline-flex',
    alignItems: 'center',
    color: theme.colors.text.secondary,
  }),
});

/**
 * The lock of one setting the settings file sets. `at` is where the file declares it (file and line), when it is known.
 */
export function ProvisionedMark({ at, api }: { at?: string; api?: boolean }) {
  const s = useStyles2(getStyles);
  return (
    <Tooltip
      content={
        api ? 'Locked by the settings API' : at ? `Set by the settings file (${at})` : 'Set by the settings file'
      }
    >
      <span
        className={s.mark}
        data-testid="provisioned"
        aria-label={api ? 'Locked by the settings API' : 'Set by the settings file'}
        role="img"
      >
        <Icon name="lock" size="sm" />
      </span>
    </Tooltip>
  );
}

/**
 * The one indicator of a box that has settings the settings file sets, in its title row before any action: Grafana's
 * Provisioned badge with a lock, as it marks provisioned alert rules and contact points. The tooltip names the settings
 * the file sets here.
 */
export function ProvisionedBox({ fields, apiFields = [] }: { fields: string[]; apiFields?: string[] }) {
  const fileFields = fields.filter((f) => !apiFields.includes(f));
  const text = [
    fileFields.length > 0 ? `The settings file sets ${fileFields.join(', ')}` : '',
    apiFields.length > 0 ? `the settings API locked ${apiFields.join(', ')}` : '',
  ]
    .filter(Boolean)
    .join('; ');
  return (
    <span data-testid="provisioned-box">
      <Badge
        text="Provisioned"
        icon="lock"
        color="blue"
        tooltip={`${text} here: change ${fields.length > 1 ? 'them' : 'it'} where it is set, not here.`}
      />
    </span>
  );
}

/**
 * The controls of a locked row with Grafana's own `disabled` (every element that has an `onChange`, however deep: a
 * control in a Stack too) and no clear button. Buttons that do something else, such as a test card, stay as they are.
 */
export function lockControls(node: ReactNode): ReactNode {
  return Children.map(node, (child) => {
    if (!isValidElement<Record<string, unknown>>(child)) {
      return child;
    }
    const props: Record<string, unknown> = {};
    if ('onChange' in child.props) {
      props.disabled = true;
      if ('isClearable' in child.props) {
        props.isClearable = false;
      }
    }
    if (child.props.children !== undefined) {
      props.children = lockControls(child.props.children as ReactNode);
    }
    return Object.keys(props).length > 0 ? cloneElement(child, props) : child;
  });
}

/** Whether the box reserves a slot for a lock at the right of every row (Section provides it when the box has a locked row). */
export const LockSlotContext = createContext(false);
