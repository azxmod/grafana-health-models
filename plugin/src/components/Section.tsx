import React, { ReactNode } from 'react';
import { css } from '@emotion/css';
import { GrafanaTheme2 } from '@grafana/data';
import { Stack, Text, useStyles2 } from '@grafana/ui';

import { LockSlotContext, ProvisionedBox } from './ProvisionedMark';

interface Props {
  title: string;
  /** One or two sentences under the title. */
  description?: ReactNode;
  /** Buttons or a status on the right of the title. */
  actions?: ReactNode;
  /** The names of the box's settings the settings file sets: one indicator in the title row, before the actions. */
  provisioned?: string[];
  /** Those among them that the settings API locked (the rest the file sets). */
  provisionedApi?: string[];
  children?: ReactNode;
}

/**
 * One part of a page in a box: its title, a description and the content, so a page reads as a few separate parts
 * rather than one long form. Settings inside use SettingRow; each part saves on its own.
 */
export function Section({ title, description, actions, provisioned, provisionedApi, children }: Props) {
  const s = useStyles2(getStyles);
  return (
    <section className={s.box}>
      <div className={s.head}>
        <Stack direction="column" gap={0.5} flex={1}>
          <Text element="h2" variant="h4">
            {title}
          </Text>
          {description && (
            <Text color="secondary" variant="bodySmall">
              {description}
            </Text>
          )}
        </Stack>
        {(actions || !!provisioned?.length) && (
          <div className={s.actions}>
            {provisioned && provisioned.length > 0 && (
              <ProvisionedBox fields={provisioned} apiFields={provisionedApi} />
            )}
            {actions}
          </div>
        )}
      </div>
      <LockSlotContext.Provider value={!!provisioned?.length}>{children}</LockSlotContext.Provider>
    </section>
  );
}

const getStyles = (theme: GrafanaTheme2) => ({
  box: css`
    display: flex;
    flex-direction: column;
    gap: ${theme.spacing(2)};
    padding: ${theme.spacing(2, 3)};
    border: 1px solid ${theme.colors.border.weak};
    border-radius: ${theme.shape.radius.default};
    background: ${theme.colors.background.primary};
  `,
  head: css`
    display: flex;
    align-items: flex-start;
    justify-content: space-between;
    gap: ${theme.spacing(2)};
  `,
  actions: css`
    display: flex;
    gap: ${theme.spacing(1)};
    align-items: center;
    flex: none;
  `,
});
