import React, { useEffect, useState } from 'react';
import { css } from '@emotion/css';
import { DataFrame, GrafanaTheme2 } from '@grafana/data';
import { Icon, Stack, Text, Tooltip, useStyles2 } from '@grafana/ui';

import { queryDatasource } from '../../backend';
import { PlaceholderRows } from '../../components/HomeBox';
import { Section } from '../../components/Section';
import {
  sortRows,
  tableEmpty,
  tableGrid,
  tableHead,
  tableHeader,
  tableRow,
  tableStateBar,
} from '../../components/listTable';
import { SortHead } from '../../components/SortHead';
import { useLocalSort } from '../../components/useSort';
import { FlushTable } from '../../components/FlushTable';
import { STATE_COLORS } from '../../panel/data';
import { leftOutText } from '../../panel/maintenance';
import { StateStrip } from '../../components/StateStrip';
import { stateRank, stripSegments } from '../HealthModels/tiles';
import type { Strip } from '../HealthModels/useTileData';
import { columns } from '../../frames';

/** One commitment of the model, as the commitments query lists it. */
export interface CommitmentRow {
  name: string;
  title: string;
  state: string;
  /** The health objective and the share of the range healthy, in percent; undefined when unknown. */
  objective?: number;
  achieved?: number;
  /** Seconds of the range that maintenance windows left out of the objective (custom models). */
  leftOut?: number;
}

/** The commitments query's frame as rows (Commitment, name, State, Health objective, Achieved, Left out). */
export function commitmentRows(frames: DataFrame[]): CommitmentRow[] {
  const out: CommitmentRow[] = [];
  for (const f of frames) {
    const [title, name, state, objective, achieved, leftOut] = columns(
      f,
      'Commitment',
      'name',
      'State',
      'Health objective',
      'Achieved',
      'Left out'
    );
    const num = (v: unknown) => (v === null || v === undefined || Number.isNaN(Number(v)) ? undefined : Number(v));
    for (let i = 0; i < f.length; i++) {
      out.push({
        title: String(title[i] ?? ''),
        name: String(name[i] ?? ''),
        state: String(state[i] ?? '') || 'Unknown',
        objective: num(objective[i]),
        achieved: num(achieved[i]),
        leftOut: num(leftOut[i]) || undefined,
      });
    }
  }
  return out;
}

/** What the drawer's Commitments columns sort by. */
const COMMITMENT_SORT: Record<string, (c: CommitmentRow) => string | number | undefined> = {
  commitment: (c) => c.title,
  state: (c) => stateRank(c.state),
  healthy: (c) => c.achieved,
};

const percent = (v: number) => String(Number(v.toFixed(2)));

/** "99.2 / 99.5": the share healthy over the share promised; one of them alone when the other is unknown. */
export function achievedText(c: Pick<CommitmentRow, 'achieved' | 'objective'>): string {
  if (c.achieved === undefined && c.objective === undefined) {
    return '—';
  }
  return [
    c.achieved === undefined ? '—' : percent(c.achieved),
    c.objective === undefined ? '—' : percent(c.objective),
  ].join(' / ');
}

/** Whether the commitment is missed: the share healthy is under the objective. */
export const missed = (c: Pick<CommitmentRow, 'achieved' | 'objective'>): boolean =>
  c.achieved !== undefined && c.objective !== undefined && c.achieved < c.objective;

interface Props {
  id: string;
  dsUid?: string;
  /** Counts the page's refreshes (the toolbar's Refresh and the interval): each reads the commitments again. */
  reload?: number;
}

/**
 * The Commitments tab of a model's page: the commitments query (the state in its color, the entity's strip, the share
 * healthy over the objective, red when under it). A box with nothing to show has one line and no table header.
 */
export function ModelCommitments({ id, dsUid, reload }: Props) {
  const s = useStyles2(getStyles);
  const [rows, setRows] = useState<CommitmentRow[]>();
  const [strips, setStrips] = useState<Record<string, Strip>>({});
  const [error, setError] = useState<string>();
  useEffect(() => {
    if (!dsUid) {
      return;
    }
    let live = true;
    queryDatasource(dsUid, { queryType: 'commitments', modelId: id }, { from: 'now-24h', to: 'now' }, false).then(
      (frames) => {
        if (!live) {
          return;
        }
        const list = commitmentRows(frames);
        setRows(list);
        list.forEach((c) =>
          queryDatasource(
            dsUid,
            { queryType: 'entityHistory', modelId: id, entity: c.name },
            { from: 'now-24h', to: 'now' },
            false
          ).then(
            (f) => {
              const segments = stripSegments(f);
              live && setStrips((prev) => ({ ...prev, [c.name]: segments.length ? { segments } : { failed: true } }));
            },
            () => live && setStrips((prev) => ({ ...prev, [c.name]: { failed: true } }))
          )
        );
      },
      (e) => live && setError(e instanceof Error ? e.message : String(e))
    );
    return () => {
      live = false;
    };
  }, [dsUid, id, reload]);

  const commitmentSort = useLocalSort();
  return (
    <Stack direction="column" gap={3}>
      <section aria-label="Commitments" data-testid="model-commitments">
        <Section
          title="Commitments"
          description="The entities with a health objective, over the last 24 hours: the share of the time healthy against the objective."
        >
          <FlushTable>
            {rows?.length !== 0 && (
              <div className={`${s.row} ${s.head}`}>
                <SortHead label="Commitment" sortKey="commitment" sorting={commitmentSort} />
                <SortHead label="State" sortKey="state" sorting={commitmentSort} />
                <span>Last 24 h</span>
                <SortHead label="Healthy / objective" sortKey="healthy" sorting={commitmentSort} />
              </div>
            )}
            {error ? (
              <div className={s.empty}>
                <Text color="error">{error}</Text>
              </div>
            ) : !rows ? (
              <PlaceholderRows />
            ) : rows.length === 0 ? (
              <Text color="secondary">No commitments.</Text>
            ) : (
              sortRows(rows, commitmentSort.sort, COMMITMENT_SORT).map((c) => (
                <div key={c.name} className={s.row} data-testid="commitment-row">
                  <span
                    className={s.bar}
                    style={{ background: STATE_COLORS[c.state as keyof typeof STATE_COLORS] ?? STATE_COLORS.Unknown }}
                    aria-hidden
                  />
                  <span className={`${s.clip} ${s.first}`} title={c.title}>
                    {c.title}
                  </span>
                  <span style={{ color: STATE_COLORS[c.state as keyof typeof STATE_COLORS] ?? STATE_COLORS.Unknown }}>
                    {c.state}
                  </span>
                  <StateStrip strip={strips[c.name]} readable />
                  <span
                    data-testid="commitment-value"
                    style={missed(c) ? { color: STATE_COLORS.Unhealthy } : undefined}
                    className={s.value}
                  >
                    {achievedText(c)}
                    {c.leftOut ? (
                      <>
                        {' '}
                        <Tooltip content={leftOutText(c.leftOut)}>
                          <span data-testid="commitment-left-out" tabIndex={0} aria-label={leftOutText(c.leftOut)}>
                            <Icon name="wrench" size="sm" />
                          </span>
                        </Tooltip>
                      </>
                    ) : null}
                  </span>
                </div>
              ))
            )}
          </FlushTable>
        </Section>
      </section>
    </Stack>
  );
}

// The names keep 120 px; a narrow drawer shrinks the strip first (it grows back to 140 px before the names get more)
const COLUMNS = 'minmax(120px, 1fr) 72px minmax(40px, 140px) 112px';

const getStyles = (theme: GrafanaTheme2) => ({
  row: css({ ...tableGrid(theme), ...tableRow(theme), gridTemplateColumns: COLUMNS }),
  head: css({ ...tableHeader(theme), ...tableHead(theme), gridTemplateColumns: COLUMNS }),
  // The state as a bar down the row's left edge, as in the lists
  bar: css(tableStateBar(theme)),
  empty: css(tableEmpty(theme)),
  // The first cell's text after the state bar when the table is flush (FlushTable)
  first: css({ paddingLeft: 'var(--table-bar-pad, 0px)' }),
  clip: css({ overflow: 'hidden', textOverflow: 'ellipsis', whiteSpace: 'nowrap' }),
  value: css({ fontVariantNumeric: 'tabular-nums' }),
});
