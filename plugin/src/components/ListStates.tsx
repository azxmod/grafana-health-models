import React from 'react';
import { css } from '@emotion/css';
import { GrafanaTheme2 } from '@grafana/data';
import { Alert, useStyles2 } from '@grafana/ui';

/** What a page says when the Grafana has no AzX Health Models datasource. */
export function NoDatasource() {
  return (
    <Alert severity="info" title="No AzX Health Models datasource">
      Add one under Connections, then come back here.
    </Alert>
  );
}

/** The model lists' error when the models could not be listed; `padded` for one inside a list's panel. */
export function ListError({ error, padded }: { error: string; padded?: boolean }) {
  const s = useStyles2(getStyles);
  const alert = (
    <Alert severity="error" title="Couldn't list the health models">
      {error}
    </Alert>
  );
  return padded ? <div className={s.pad}>{alert}</div> : alert;
}

/** The right-hand part of a box's header row: the page's filters, pushed to the end of the row. */
export function FilterRow({ children }: { children: React.ReactNode }) {
  const s = useStyles2(getStyles);
  return <div className={s.filters}>{children}</div>;
}

const getStyles = (theme: GrafanaTheme2) => ({
  filters: css({ marginLeft: 'auto' }),
  pad: css({ padding: theme.spacing(2) }),
});
