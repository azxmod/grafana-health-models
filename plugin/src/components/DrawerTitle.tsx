import React, { ReactNode } from 'react';
import { css } from '@emotion/css';
import { IconName } from '@grafana/data';
import { Icon, Stack, Text, useStyles2 } from '@grafana/ui';

interface Props {
  /** A Grafana icon by name, or an icon already drawn (an inline one, 18 px). */
  icon: IconName | ReactNode;
  title: string;
  /** What the drawer adds after the title (badges). */
  children?: ReactNode;
}

/**
 * The title of every drawer: an icon at the left (the same size and alignment everywhere, the maintenance drawer's
 * wrench), the title as an h3, then what the drawer adds after it.
 */
export function DrawerTitle({ icon, title, children }: Props) {
  const s = useStyles2(getStyles);
  return (
    <Stack gap={1} alignItems="center" wrap="wrap">
      {typeof icon === 'string' ? <Icon name={icon as IconName} size="lg" /> : <span className={s.icon}>{icon}</span>}
      <Text element="h3">{title}</Text>
      {children}
    </Stack>
  );
}

const getStyles = () => ({
  icon: css({ display: 'inline-flex', width: 18, height: 18, flex: 'none' }),
});
