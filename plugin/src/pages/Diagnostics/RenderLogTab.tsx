import React, { useEffect, useState } from 'react';
import { css } from '@emotion/css';
import { GrafanaTheme2 } from '@grafana/data';
import { Alert, Badge, Stack, Switch, Text, useStyles2 } from '@grafana/ui';

import { errorMessage } from '../../backend';
import { AppFrame } from '../../components/AppFrame';
import {
  filterRenders,
  modelName,
  outcomeBadge,
  readRenderStats,
  renderSeconds,
  renderSize,
  renderTimes,
  RenderStats,
} from '../../components/AppConfig/rendering';
import { ModelStatus } from '../../components/AppConfig/status';
import { BoxHint, HomeBox, PlaceholderRows } from '../../components/HomeBox';
import { FilterRow } from '../../components/ListStates';
import { tableEmpty, tableGrid, tableHead, tableHeader, tableList, tableRow } from '../../components/listTable';
import { formatUserTime } from '../../userTime';
import { appDatasources, readAllModelStatus } from '../../datasourceRoute';

const COLUMNS = '150px minmax(120px, 1fr) minmax(120px, 1fr) 80px 100px 100px 80px minmax(160px, 2fr)';

/**
 * The Rendering tab of Diagnostics (`?tab=rendering`): the graph images of the cards the plugin drew since Grafana started.
 * The last hour in a sentence (how many, the median and the 95th percentile of the drawing time, how many failed or were
 * canceled), then one row for each of the last 100 images, newest first: the time, model, entity, theme, outcome, the
 * time to draw, the size and the error (resource GET rendering/stats). Failures only hides the ones that were made.
 * Editors and Admins read it; others see why they can't.
 */
export function RenderLogTab() {
  const s = useStyles2(getStyles);
  const [stats, setStats] = useState<RenderStats>();
  const [error, setError] = useState<string>();
  const [failuresOnly, setFailuresOnly] = useState(false);
  const [models, setModels] = useState<ModelStatus[]>();
  useEffect(() => {
    readRenderStats().then(setStats, (e) => setError(errorMessage(e)));
    // The records carry model IDs: the names come from the datasource, when it answers
    const uids = appDatasources().map((d) => d.uid);
    if (uids.length) {
      readAllModelStatus(uids).then(
        ({ models }) => setModels(models),
        () => undefined
      );
    }
  }, []);
  const rows = filterRenders(stats?.recent ?? [], failuresOnly);
  const heads = ['Time', 'Model', 'Entity', 'Theme', 'Outcome', 'Drawn in', 'Size', 'Error'];

  const header = (
    <>
      <BoxHint>The graph images drawn for the cards since Grafana started.</BoxHint>
      <FilterRow>
        <Stack gap={1} alignItems="center" wrap="nowrap">
          <Switch
            id="image-failures-only"
            aria-label="Failures only"
            value={failuresOnly}
            onChange={(e) => setFailuresOnly(e.currentTarget.checked)}
          />
          <label htmlFor="image-failures-only">
            <Text variant="bodySmall" color="secondary">
              Failures only
            </Text>
          </label>
        </Stack>
      </FilterRow>
    </>
  );
  return (
    <AppFrame page="diagnostics" diagnosticsTab="rendering">
      <HomeBox testId="images-box" header={header}>
        {error && (
          <Alert severity="error" title="Can't read the images">
            {error}
          </Alert>
        )}
        {!stats && !error && <PlaceholderRows />}
        {stats && (
          <>
            {(stats.recent?.length ?? 0) > 0 && (
              <div className={s.summary} data-testid="images-summary">
                <Text>{renderTimes(stats)}</Text> <Text color="secondary">in the last hour</Text>
              </div>
            )}
            {rows.length ? (
              <div data-testid="images-list">
                <div className={`${s.grid} ${s.header}`} style={{ gridTemplateColumns: COLUMNS }}>
                  {heads.map((h) => (
                    <span key={h} className={s.head}>
                      {h}
                    </span>
                  ))}
                </div>
                <ul className={s.list}>
                  {rows.map((r, i) => {
                    const b = outcomeBadge(r.outcome);
                    return (
                      <li
                        key={`${i}|${r.at}`}
                        className={`${s.grid} ${s.row}`}
                        style={{ gridTemplateColumns: COLUMNS }}
                        data-testid="image-row"
                      >
                        <Text color="secondary">{formatUserTime(r.at)}</Text>
                        <span className={s.clip} title={r.model}>
                          <Text>{modelName(r.model, models)}</Text>
                        </span>
                        <span className={s.clip} title={r.entity}>
                          <Text color="secondary">{r.entity || 'whole graph'}</Text>
                        </span>
                        <Text color="secondary">{r.theme}</Text>
                        <span>
                          <Badge text={b.text} color={b.color} />
                        </span>
                        <Text color="secondary">{renderSeconds(r.durationSeconds)}</Text>
                        <Text color="secondary">{renderSize(r.bytes)}</Text>
                        <span className={s.clip} title={r.error}>
                          <Text color="secondary">{r.error ?? ''}</Text>
                        </span>
                      </li>
                    );
                  })}
                </ul>
              </div>
            ) : (
              <div className={s.empty} data-testid="images-empty">
                <Text color="secondary">{failuresOnly ? 'No failed image.' : 'No image yet.'}</Text>
              </div>
            )}
          </>
        )}
      </HomeBox>
    </AppFrame>
  );
}

const getStyles = (theme: GrafanaTheme2) => ({
  summary: css({ padding: theme.spacing(0, 0, 1) }),
  empty: css(tableEmpty(theme)),
  list: css(tableList()),
  grid: css(tableGrid(theme)),
  row: css(tableRow(theme)),
  header: css(tableHeader(theme)),
  head: css(tableHead(theme)),
  clip: css({ overflow: 'hidden', textOverflow: 'ellipsis', whiteSpace: 'nowrap' }),
});
