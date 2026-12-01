import React from 'react';
import { skeletonBar } from '../../components/Skeleton';
import { css } from '@emotion/css';
import { GrafanaTheme2 } from '@grafana/data';
import { Badge, IconButton, Stack, Text, useStyles2 } from '@grafana/ui';
import { tableGrid, tableHead, tableHeader, tableList, tableRow } from '../../components/listTable';
import { SortControl, SortHead } from '../../components/SortHead';

import { openInPlace } from '../../components/openInPlace';
import { lastChangeText, ModelSettings } from '../../models';
import { canReceive, channelText, TeamRow, workflowProblem } from '../../teams';
import { teamSettingsUrl } from '../../routes';

/** What a team owns and is subscribed to, counted from the models' ownership; a model no source lists any more is left out. */
export function countFor(team: string, all: Record<string, ModelSettings>) {
  const models = Object.fromEntries(Object.entries(all).filter(([, m]) => !m.missingSince));
  const owned = Object.keys(models).filter((k) => models[k].owner === team);
  const subscribed = Object.keys(models).filter((k) => models[k].subscriptions?.[team]?.entities?.length);
  const act = subscribed.filter((k) => models[k].subscriptions?.[team]?.kind === 'assigned');
  return { owned, subscribed, act, follow: subscribed.length - act.length };
}

/** The columns, left to right: team, channel, members, owns, subscriptions, last change, the cog. */
const COLUMNS = 'minmax(140px, 1fr) minmax(150px, 190px) 80px minmax(120px, 1.2fr) 190px minmax(120px, 1fr) 28px';

interface Props {
  teams: TeamRow[];
  /** The models' ownership, by model key. */
  models: Record<string, ModelSettings>;
  /** A model's name by its ID. */
  modelName: (id: string) => string;
  /** Opens the team's settings drawer in place. */
  onSettings: (id: string) => void;
  /** The header's sort (the teams are in its order already). */
  sorting?: SortControl;
}

/** The team list's sortable columns (`?sort=`) and what each sorts by. */
export const TEAM_SORT_KEYS = ['team', 'channel', 'members', 'owns', 'subscriptions', 'change'] as const;
export const teamSortBy = (
  models: Record<string, ModelSettings>
): Record<string, (t: TeamRow) => string | number | undefined> => ({
  team: (t) => t.name,
  channel: (t) => channelText(t.settings),
  members: (t) => t.memberCount,
  owns: (t) => countFor(t.id, models).owned.length,
  subscriptions: (t) => countFor(t.id, models).subscribed.length,
  change: (t) => (t.settings?.lastChange?.at ? Date.parse(t.settings.lastChange.at) : undefined),
});

/** The Teams tab's list: a header and a row per Grafana team, in the look of the model rows. */
export function TeamList({ teams, models, modelName, onSettings, sorting }: Props) {
  const s = useStyles2(getStyles);
  return (
    <div data-testid="team-list">
      <div className={`${s.grid} ${s.header}`} data-testid="team-list-header">
        {(
          [
            ['team', 'Team'],
            ['channel', 'Channel'],
            ['members', 'Members'],
            ['owns', 'Owns'],
            ['subscriptions', 'Acts on / follows'],
            ['change', 'Last change'],
          ] as const
        ).map(([key, label]) => (
          <SortHead key={key} col={key} label={label} sorting={sorting} className={s.head} />
        ))}
        <span />
      </div>
      <ul className={s.list}>
        {teams.map((t) => (
          <TeamItem key={t.id} team={t} models={models} modelName={modelName} onSettings={onSettings} />
        ))}
      </ul>
    </div>
  );
}

/** Stand-ins for the rows while the teams are read. */
export function TeamPlaceholders() {
  const s = useStyles2(getStyles);
  return (
    <div data-testid="team-list">
      <div className={`${s.grid} ${s.header}`} />
      <ul className={s.list} aria-busy="true" aria-label="Loading" data-testid="placeholder-rows">
        {[0].map((i) => (
          <li key={i} className={`${s.grid} ${s.row}`}>
            <span className={s.bar} style={{ width: `${45 + ((i * 17) % 30)}%`, height: 14 }} />
            <span className={s.bar} style={{ width: '60%', height: 12 }} />
            <span className={s.bar} style={{ width: '60%', height: 12 }} />
            <span className={s.bar} style={{ width: '60%', height: 12 }} />
            <span className={s.bar} style={{ width: '60%', height: 12 }} />
            <span className={s.bar} style={{ width: '60%', height: 12 }} />
            <span />
          </li>
        ))}
      </ul>
    </div>
  );
}

function TeamItem({ team: t, models, modelName, onSettings }: Omit<Props, 'teams'> & { team: TeamRow }) {
  const s = useStyles2(getStyles);
  const { owned, act, follow } = countFor(t.id, models);
  const subscriptions = [act.length && `${act.length} act on`, follow && `${follow} follow`]
    .filter(Boolean)
    .join(' · ');
  return (
    <li className={`${s.grid} ${s.row}`} data-testid="team-row">
      <a
        className={s.cover}
        href={teamSettingsUrl(t.id)}
        onClick={openInPlace(() => onSettings(t.id))}
        aria-label={`Team settings of ${t.name}`}
      />
      <span className={s.name} title={t.name}>
        {t.name}
      </span>
      <div className={s.cell} data-testid="team-channel">
        <Channel team={t} />
      </div>
      <div className={s.cell} data-testid="team-members-count">
        {t.memberCount > 0 ? <Text>{t.memberCount}</Text> : <Text color="warning">0</Text>}
      </div>
      <div className={s.cell}>
        {owned.length ? (
          <span className={s.clip} title={owned.map(modelName).join(', ')}>
            {owned.map(modelName).join(', ')}
          </span>
        ) : (
          <Text color="secondary">Nothing</Text>
        )}
      </div>
      <div className={s.cell}>{subscriptions ? <Text>{subscriptions}</Text> : <Text color="secondary">None</Text>}</div>
      <div className={s.cell}>
        {t.settings?.lastChange ? (
          <Text variant="bodySmall" color="secondary">
            {lastChangeText(t.settings.lastChange) ?? ''}
          </Text>
        ) : (
          <Text color="secondary">None</Text>
        )}
      </div>
      <span className={s.cog}>
        <IconButton
          name="cog"
          tooltip="Team settings"
          aria-label={`Settings of ${t.name}`}
          onClick={() => onSettings(t.id)}
        />
      </span>
    </li>
  );
}

/** Where the team's cards go; a warning when nowhere, a badge when the destination is doubtful or refused a card. */
function Channel({ team: t }: { team: TeamRow }) {
  const problem = workflowProblem(t.settings);
  if (!canReceive(t.settings)) {
    return <Text color="warning">{problem ?? 'No channel'}</Text>;
  }
  // Only a destination whose last card failed is listed; a good one (or none yet) says nothing here
  const failed = (['teams', 'workflow'] as const).map((k) => t.deliveries?.[k]).find((d) => d && !d.ok);
  return (
    <Stack gap={1} alignItems="center" wrap="wrap">
      <Text>{channelText(t.settings)}</Text>
      {failed ? (
        <Badge text="Not accepted" color="red" icon="exclamation-triangle" tooltip={failed.error ?? ''} />
      ) : (
        problem && <Badge text="Check" color="orange" icon="exclamation-triangle" tooltip={problem} />
      )}
    </Stack>
  );
}

const getStyles = (theme: GrafanaTheme2) => ({
  list: css(tableList()),
  grid: css({ ...tableGrid(theme), gridTemplateColumns: COLUMNS }),
  // Covers the row so a click opens the team's drawer; the team's name sits above it
  cover: css({ position: 'absolute', inset: 0, zIndex: 0 }),
  row: css(tableRow(theme)),
  header: css({ ...tableHeader(theme), gridTemplateColumns: COLUMNS }),
  head: css(tableHead(theme)),
  name: css({
    flex: '0 1 auto',
    overflow: 'hidden',
    textOverflow: 'ellipsis',
    whiteSpace: 'nowrap',
    color: theme.colors.text.primary,
  }),
  cell: css({ display: 'flex', alignItems: 'center', minWidth: 0 }),
  // The cog sits above the row's cover, so its own click wins
  cog: css({ position: 'relative', zIndex: 1, display: 'flex', justifyContent: 'center' }),
  clip: css({ overflow: 'hidden', textOverflow: 'ellipsis', whiteSpace: 'nowrap', minWidth: 0 }),
  bar: css(skeletonBar(theme)),
});
