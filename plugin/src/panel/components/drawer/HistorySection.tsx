import React from 'react';
import { css } from '@emotion/css';
import { DataFrame, GrafanaTheme2, TimeRange } from '@grafana/data';
import { Alert, Text, useStyles2 } from '@grafana/ui';

import { StateStrip } from '../../../components/StateStrip';
import { Section } from '../../../components/Section';
import { stripSegments } from '../../../pages/HealthModels/tiles';
import { formatShortTime } from '../../../userTime';

interface Props {
  /** The entityHistory answer; none while loading. */
  data?: DataFrame[];
  error?: string;
  range: TimeRange;
}

/**
 * The entity's own state over the time range as one row: the strip the model lists draw, with the times at its ends.
 * The full timeline, incidents and data annotations are in the dashboard.
 */
export function HistorySection({ data, error, range }: Props) {
  const s = useStyles2(getStyles);
  const segments = data ? stripSegments(data) : undefined;
  return (
    <Section title="History">
      {error ? (
        <Alert severity="error" title="Can't read the history">
          {error}
        </Alert>
      ) : (
        <>
          <StateStrip strip={segments && (segments.length ? { segments } : { failed: true })} readable />
          <div className={s.ends}>
            <Text variant="bodySmall" color="secondary">
              {formatShortTime(range.from.valueOf())}
            </Text>
            <Text variant="bodySmall" color="secondary">
              {range.raw.to === 'now' ? 'now' : formatShortTime(range.to.valueOf())}
            </Text>
          </div>
        </>
      )}
    </Section>
  );
}

const getStyles = (theme: GrafanaTheme2) => ({
  ends: css({ display: 'flex', justifyContent: 'space-between', marginTop: theme.spacing(0.5) }),
});
