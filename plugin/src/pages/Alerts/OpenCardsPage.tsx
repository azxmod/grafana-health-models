import React, { useEffect, useMemo, useState } from 'react';
import { css } from '@emotion/css';
import { GrafanaTheme2 } from '@grafana/data';
import { Alert, Badge, Combobox, ComboboxOption, Field, Stack, Text, useStyles2 } from '@grafana/ui';

import { errorMessage } from '../../backend';
import { AppFrame } from '../../components/AppFrame';
import { HomeBox, PlaceholderRows } from '../../components/HomeBox';
import { FilterRow } from '../../components/ListStates';
import { useUrlParams } from '../../components/useUrlParams';
import {
  sortRows,
  tableEmpty,
  tableGrid,
  tableHead,
  tableHeader,
  tableList,
  tableRow,
  tableStateBar,
} from '../../components/listTable';
import { Mode, ModeLabel } from '../../components/ModeLabel';
import { openInPlace } from '../../components/openInPlace';
import { filterOpenCards, OpenCard, readOpenCards } from '../../diagnostics';
import { STATE_COLORS, toState } from '../../panel/data';
import { openModelPage } from '../../routes';
import { formatUserTime } from '../../userTime';
import { SortHead } from '../../components/SortHead';
import { useSort } from '../../components/useSort';
import { AlertViews } from './AlertViews';
import { HandleDrawer } from './HandleDrawer';
import { ALL, filterRows, MINE, NONE, searchText } from '../HealthModels/filter';
import { ModelFilters, SearchBox } from '../HealthModels/ModelFilters';
import { sortTiles } from '../HealthModels/tiles';
import { useListPage } from '../useListPage';

/** The words the backend says a team's part in a card in (card.Mode*) and their labels. */
const MODE_OF: Record<string, Mode> = { Owner: 'owner', 'Acts on': 'assigned', Follows: 'following' };

const OPEN_CARD_KEYS = ['entity', 'model', 'team', 'mode', 'since', 'updated'] as const;
const OPEN_CARD_SORT: Record<string, (c: OpenCard) => string | number | undefined> = {
  entity: (c) => c.entity,
  model: (c) => c.model,
  team: (c) => `${c.teamName} ${c.channel}`,
  mode: (c) => c.mode,
  since: (c) => (c.since ? Date.parse(c.since) : undefined),
  updated: (c) => (c.updated ? Date.parse(c.updated) : undefined),
};

const COLUMNS = 'minmax(140px, 1.4fr) minmax(120px, 1fr) minmax(120px, 1fr) 150px 150px 150px';

/**
 * The Open cards view of the Alerts page (`?tab=open-cards`): every card still open in a channel, one row per card (resource
 * GET cards): the entity, its model, the team and channel, the mode the card shows, since when the alert fired and the
 * last update. The filter row is the other views': Search (entity, model and team name), Tenant, Team (the models the
 * team owns or acts on) and Filters with Model (`?model=`) inside, then Clear. A click on a row opens the
 * alert's drawer in place (`?card=<card key>`, HandleDrawer): Mute or Resolve, with the rights the card's Resolve link
 * has.
 */
export function OpenCardsPage() {
  const s = useStyles2(getStyles);
  const { refresh, rows, teamRows, tenants, dashboard, myIds, f, settled } = useListPage();
  const { params, set: setUrlParam } = useUrlParams();
  const [cards, setCards] = useState<OpenCard[]>();
  const [error, setError] = useState<string>();
  const [reload, setReload] = useState(0);
  const model = params.get('model') ?? '';
  const open = params.get('card') ?? '';
  useEffect(() => {
    readOpenCards().then(
      (r) => {
        setCards(r);
        setError(undefined);
      },
      (e) => setError(errorMessage(e))
    );
  }, [reload, refresh.reload]);
  // The models the Team and Tenant filters keep (the search narrows the cards by name)
  const kept = useMemo(
    () => sortTiles(filterRows(rows, { ...f.filters, q: undefined }, myIds)),
    [rows, f.filters, myIds]
  );
  const keptIds = useMemo(() => new Set(kept.map((r) => r.status.id)), [kept]);
  const modelOptions = useMemo(
    () => [
      { value: '', label: 'All' },
      ...kept.filter((r) => r.status.id).map((r) => ({ value: r.status.id, label: r.status.name })),
    ],
    [kept]
  );
  // A "can't read" card is of no model: the Team filter keeps the card's own team (No owner has none)
  const teamKept = (team: string) =>
    f.filters.team === ALL ||
    (f.filters.team === MINE ? myIds.includes(team) : f.filters.team !== NONE && f.filters.team === team);
  // The drawer of a "can't read" row: its title and cause (one object as long as they are the same: the drawer reads
  // the card's handle only for another card). It opens once the cards have loaded, so a link or a reload with `?card=`
  // knows which kind of card it is.
  const openCard = cards?.find((c) => c.card === open);
  const [openReadError, openTitle, openCause] = [openCard?.readError, openCard?.entity ?? '', openCard?.cause];
  const readError = useMemo(
    () => (openReadError ? { title: openTitle, cause: openCause } : undefined),
    [openReadError, openTitle, openCause]
  );
  const sorting = useSort(OPEN_CARD_KEYS);
  const shown = sortRows(
    filterOpenCards(settled ? (cards ?? []) : [], keptIds, model, searchText(f.filters.q), teamKept),
    sorting.sort,
    OPEN_CARD_SORT
  );
  const hrefOf = (c: OpenCard) => {
    const next = new URLSearchParams(params);
    next.set('card', c.card);
    return `?${next.toString()}`;
  };
  const header = (
    <>
      <AlertViews view="open-cards" />
      <SearchBox f={f} placeholder="Search open cards" />
      <FilterRow>
        <Stack gap={1.5} wrap="wrap" alignItems="center">
          <ModelFilters
            rows={rows}
            myIds={myIds}
            teams={teamRows}
            tenants={tenants.options}
            withState={false}
            teamOnly
            f={f}
            extraDirty={!!model}
            extraCount={model ? 1 : 0}
            clearKeys={['model']}
          >
            <Field label="Model" noMargin>
              <Combobox
                width={28}
                options={modelOptions}
                value={model}
                aria-label="Model"
                isClearable={!!model}
                onChange={(o: ComboboxOption<string> | null) => setUrlParam('model', o?.value || undefined)}
              />
            </Field>
          </ModelFilters>
        </Stack>
      </FilterRow>
    </>
  );
  const heads: Array<[string, string]> = [
    ['entity', 'Entity'],
    ['model', 'Model'],
    ['team', 'Team and channel'],
    ['mode', 'Mode'],
    ['since', 'Since'],
    ['updated', 'Last update'],
  ];
  return (
    <AppFrame page="alerts" dashboard={dashboard} refresh={{ state: refresh, loading: (!cards || !settled) && !error }}>
      <HomeBox testId="open-cards-box" header={header}>
        {error && (
          <Alert severity="error" title="Can't read the open cards">
            {error}
          </Alert>
        )}
        {(!cards || !settled) && !error && <PlaceholderRows />}
        {cards &&
          settled &&
          (shown.length ? (
            <div data-testid="open-cards-list">
              <div className={`${s.grid} ${s.header}`} style={{ gridTemplateColumns: COLUMNS }}>
                {heads.map(([key, label]) => (
                  <SortHead key={key} col={key} label={label} sorting={sorting} className={s.head} />
                ))}
              </div>
              <ul className={s.list}>
                {shown.map((c) => (
                  <li
                    key={`${c.card}|${c.channel}`}
                    className={`${s.grid} ${s.row}`}
                    style={{ gridTemplateColumns: COLUMNS }}
                    data-testid="open-card-row"
                  >
                    <a
                      className={s.cover}
                      href={hrefOf(c)}
                      onClick={openInPlace(() => setUrlParam('card', c.card, { push: true }))}
                      aria-label={`Open ${c.entity}`}
                    />
                    <span className={s.bar} style={{ background: STATE_COLORS[toState(c.state)] }} />
                    {c.readError ? (
                      <span
                        className={`${s.clip} ${s.twoColumns}`}
                        title={[c.entity, c.cause].filter(Boolean).join(': ')}
                      >
                        <Text>{c.entity}</Text>
                        {c.test && <Badge text="Test" color="blue" />}
                        {c.cause && (
                          <div>
                            <Text variant="bodySmall" color="secondary">
                              {c.cause}
                            </Text>
                          </div>
                        )}
                      </span>
                    ) : (
                      <>
                        <span className={s.clip} title={c.entity}>
                          <Text>{c.entity}</Text>
                          {c.test && <Badge text="Test" color="blue" />}
                        </span>
                        <span className={s.clip} title={c.model}>
                          <Text color="secondary">{c.model}</Text>
                        </span>
                      </>
                    )}
                    <span className={s.clip} title={`${c.teamName}, ${c.channel}`}>
                      <Text>{c.teamName}</Text> <Text color="secondary">{c.channel}</Text>
                    </span>
                    {c.mode ? <ModeLabel mode={MODE_OF[c.mode] ?? 'owner'} /> : <span />}
                    <Text color="secondary">{c.since ? formatUserTime(c.since) : ''}</Text>
                    <Text color="secondary">{c.updated ? formatUserTime(c.updated) : ''}</Text>
                  </li>
                ))}
              </ul>
            </div>
          ) : (
            <div className={s.empty} data-testid="open-cards-empty">
              <Text color="secondary">No open cards</Text>
            </div>
          ))}
      </HomeBox>
      {open && cards && (
        <HandleDrawer
          key={open}
          card={open}
          readError={readError}
          typeOf={(id) => rows.find((r) => r.status.id === id)?.status.type}
          option="mute"
          onOpenModel={(id, entity) => openModelPage(id, undefined, entity)}
          onClose={() => setUrlParam('card', undefined, { push: true })}
          onChanged={() => setReload((n) => n + 1)}
        />
      )}
    </AppFrame>
  );
}

const getStyles = (theme: GrafanaTheme2) => ({
  empty: css(tableEmpty(theme)),
  list: css(tableList()),
  grid: css(tableGrid(theme)),
  row: css(tableRow(theme)),
  header: css(tableHeader(theme)),
  head: css(tableHead(theme)),
  bar: css(tableStateBar(theme)),
  cover: css({ position: 'absolute', inset: 0, zIndex: 1 }),
  twoColumns: css({ gridColumn: 'span 2' }),
  clip: css({ overflow: 'hidden', textOverflow: 'ellipsis', whiteSpace: 'nowrap' }),
});
