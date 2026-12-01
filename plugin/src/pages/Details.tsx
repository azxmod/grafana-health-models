import React, { ReactNode } from 'react';
import { css } from '@emotion/css';
import { GrafanaTheme2 } from '@grafana/data';
import { useStyles2 } from '@grafana/ui';

/** Label and value rows, like the entity drawer's details; rows without a value are left out. */
export function Details({ rows }: { rows: Array<[string, ReactNode]> }) {
  const s = useStyles2(getStyles);
  return (
    <dl className={s.grid}>
      {rows
        .filter(([, v]) => v !== undefined && v !== null && v !== '')
        .map(([k, v]) => (
          <React.Fragment key={k}>
            <dt className={s.label}>{k}</dt>
            <dd className={s.value}>{v}</dd>
          </React.Fragment>
        ))}
    </dl>
  );
}

const getStyles = (theme: GrafanaTheme2) => ({
  grid: css`
    display: grid;
    grid-template-columns: max-content 1fr;
    gap: ${theme.spacing(0.5, 2)};
    margin: 0;
  `,
  label: css`
    color: ${theme.colors.text.secondary};
  `,
  value: css`
    margin: 0;
    word-break: break-word;
  `,
});
