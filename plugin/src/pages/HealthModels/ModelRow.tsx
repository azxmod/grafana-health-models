import { usedByHint, usedByText } from '../Models/scope';
import React from 'react';
import { skeletonBar } from '../../components/Skeleton';
import { css } from '@emotion/css';
import { GrafanaTheme2, IconName } from '@grafana/data';
import { Button, Icon, IconButton, LinkButton, Stack, Text, Tooltip, useStyles2 } from '@grafana/ui';
import { tableGrid, tableHead, tableHeader, tableRow, tableStateBar } from '../../components/listTable';
import { SortControl, SortHead } from '../../components/SortHead';

import { openInPlace } from '../../components/openInPlace';
import { modelUrl } from '../../routes';
import { STATE_COLORS } from '../../panel/data';
import { overviewUrl } from '../Models/models';
import { Row } from '../Models/row';
import { ACTIONS_WIDTH, getGridStyles } from '../../components/rowGrid';
import type { Strip } from './useTileData';
import { StateStrip } from '../../components/StateStrip';

const colorOf = (state: string): string => (STATE_COLORS as Record<string, string>)[state] ?? STATE_COLORS.Unknown;

interface Props {
  row: Row;
  /** Undefined while it is being read. */
  strip?: Strip;
  showTenant: boolean;
  /** Offer the Default toggle (the Models page with Show on Favorites). */
  withDefault?: boolean;
  /** Offer the star that adds the model to the viewer's Favorites (the Models page). */
  withStar?: boolean;
  /** Opens the model's page (a click on the row); without it the row follows the link. */
  onOpen?: (id: string) => void;
  /** The model page's tab the row opens (default: the Graph, the page's first). */
  tab?: Parameters<typeof modelUrl>[1];
  /** Reports the row's element, for reading its strip once it is on screen (a model's ID, else its name). */
  observe: (key: string, el: Element | null) => void;
}

/** The list's header row: the column names, in the grid the rows use. */
export function ModelListHeader({ sorting }: { sorting?: SortControl }) {
  const s = useStyles2(getStyles);
  const cell = (col: string, text: string, sortable = true) => (
    <SortHead col={col} label={text} sorting={sorting} sortable={sortable} className={s.head} />
  );
  return (
    <div className={`${s.grid} ${s.header}`} data-grid data-testid="model-list-header">
      {cell('model', 'Model')}
      {cell('state', 'State')}
      {cell('strip', 'Last 24 h', false)}
      <span />
    </div>
  );
}

/**
 * The list of rows with the grid its columns share (a size container). While `loading`, placeholder rows in the same columns stand in for the rows.
 */
export function ModelList({
  loading,
  sorting,
  children,
}: {
  loading?: boolean;
  /** The header's sort: the Model and State columns. */
  sorting?: SortControl;
  children?: React.ReactNode;
}) {
  const g = useStyles2(getGridStyles, ACTIONS_WIDTH);
  const s = useStyles2(getStyles);
  return (
    <div className={g.list} data-testid="model-list">
      <ModelListHeader sorting={sorting} />
      <ul
        style={{ margin: 0, padding: 0 }}
        {...(loading ? { 'aria-busy': true, 'aria-label': 'Loading', 'data-testid': 'placeholder-rows' } : {})}
      >
        {loading
          ? [0].map((i) => (
              <li key={i} className={`${s.grid} ${s.row} ${s.placeholder}`} data-grid>
                <span className={`${s.stateBar} ${s.neutral}`} aria-hidden />
                <div data-col="model" className={s.model}>
                  <span className={s.bar} style={{ width: `${45 + ((i * 17) % 30)}%`, height: 14 }} />
                  <span className={s.bar} style={{ width: '30%', height: 10, marginTop: 6 }} />
                </div>
                <span data-col="state" className={s.bar} style={{ width: '60%', height: 12 }} />
                <span data-col="strip" className={s.bar} style={{ height: 10 }} />
                <span />
              </li>
            ))
          : children}
      </ul>
    </div>
  );
}

/**
 * One model in the Models box, as a row of the list's columns. The name (a link to the model's dashboard) is the
 * strongest element, with a bar in the color of its state down the row's left edge; under it, small and grey, the type's icon
 * and the owner team. Then the state in its color, the 24 h state strip, and the buttons
 * (Default with Favorites shown, the star). A click on the row opens the model's page.
 */
export function ModelRow({ row: r, strip, showTenant, withDefault, withStar, onOpen, tab, observe }: Props) {
  const s = useStyles2(getStyles);
  const state = r.status.state;
  const alerts = r.status.activeAlerts;
  const href = r.status.id ? modelUrl(r.status.id, tab) : undefined;
  const open = onOpen && r.status.id ? openInPlace(() => onOpen(r.status.id)) : undefined;
  const typeName = typeLabel(r.status.type);
  return (
    <li
      className={`${s.grid} ${s.row}`}
      data-grid
      data-testid="model-row"
      ref={(el) => observe(r.status.id || r.status.name, el)}
    >
      <Tooltip content={state || 'Unknown'}>
        <span className={s.stateBar} data-testid="row-state" style={{ background: colorOf(state) }} tabIndex={0}>
          <span className={s.hidden}>{state}</span>
        </span>
      </Tooltip>
      {href && <a data-cover className={s.cover} href={href} onClick={open} aria-label={`Open ${r.status.name}`} />}
      <div data-col="model" className={s.model}>
        <span className={s.line}>
          <span className={s.name} title={r.status.name} data-testid="row-name">
            {r.status.name}
          </span>
          {alerts ? (
            <Tooltip content={`${alerts} ${alerts === 1 ? 'alert' : 'alerts'} firing`}>
              <span
                className={`${s.raised} ${s.bell}`}
                data-testid="row-alerts"
                tabIndex={0}
                role="img"
                aria-label={`Alerts firing: ${alerts}`}
              >
                <Icon name="bell" size="sm" />
              </span>
            </Tooltip>
          ) : null}
          {!state && (
            <Tooltip content={r.status.error || 'The model could not be read'}>
              <span className={`${s.raised} ${s.cantRead}`} tabIndex={0}>
                {r.status.id ? "Can't read" : 'Invalid'}
              </span>
            </Tooltip>
          )}
        </span>
        <span className={`${s.line} ${s.sub}`}>
          <Tooltip content={typeName}>
            <span className={`${s.raised} ${s.typeIcon}`} tabIndex={0} role="img" aria-label={typeName}>
              <Icon name={typeIcon(r.status.type)} size="xs" />
            </span>
          </Tooltip>
          <Owner row={r} />
          {showTenant && r.tenantName && (
            <Text variant="bodySmall" color="secondary">
              · {r.tenantName}
            </Text>
          )}
          {usedByText(r.status.usedBy) && (
            <Tooltip content={usedByHint(r.status.usedByModels)}>
              <span className={s.raised} tabIndex={0} data-testid="row-nested-in">
                <Text variant="bodySmall" color="secondary">
                  · {usedByText(r.status.usedBy)}
                </Text>
              </span>
            </Tooltip>
          )}
        </span>
      </div>
      <div data-col="state" className={s.cell} data-testid="row-state-text">
        <span style={{ color: state ? colorOf(state) : undefined }}>{state || '—'}</span>
      </div>
      <StateStrip strip={strip} readable={!!r.status.id && !r.status.error} href={href} onClick={open} />
      <div data-col="actions" className={`${s.raised} ${s.buttons}`}>
        {r.status.id && (
          <Stack gap={0} alignItems="center" wrap="nowrap">
            {withDefault && (
              <Button
                size="sm"
                variant="secondary"
                fill="text"
                icon={r.isDefault ? 'check-circle' : 'circle'}
                aria-pressed={r.isDefault}
                tooltip={
                  r.isDefault
                    ? 'Your default model: the dashboards open on it. Select to clear it'
                    : 'Make this the model the dashboards open on'
                }
                onClick={() => r.onDefault(r.isDefault ? undefined : r.status.id)}
              >
                {r.isDefault ? 'Default' : 'Make default'}
              </Button>
            )}
            {/* Icons in cells of one width, so they line up row to row and across the lists: the link to the model's
                dashboard (Cmd/Ctrl-click opens a tab) and the star's place, which stays empty on the lists without stars */}
            <span className={s.iconCell}>
              <LinkButton
                size="sm"
                variant="secondary"
                fill="text"
                icon="sitemap"
                href={overviewUrl(r.dsUid, r.status.id)}
                tooltip="Open in dashboard"
                aria-label={`Open ${r.status.name} dashboard`}
                data-testid="row-dashboard-link"
                onClick={(e) => e.stopPropagation()}
              />
            </span>
            <span className={s.iconCell}>
              {withStar && (
                <IconButton
                  name={r.favorite ? 'favorite' : 'star'}
                  tooltip={r.favorite ? 'Favorite: remove from Favorites' : 'Add to Favorites'}
                  aria-label={
                    r.favorite ? `Remove ${r.status.name} from Favorites` : `Add ${r.status.name} to Favorites`
                  }
                  onClick={() => r.onFavorite(r.status.id)}
                />
              )}
            </span>
          </Stack>
        )}
      </div>
    </li>
  );
}

/** The icon of a model's type (its source's label): a cloud for Azure Monitor, brackets for custom models. */
export const typeIcon = (type: string): IconName =>
  type === 'Azure Monitor' ? 'cloud' : type === 'Custom' ? 'brackets-curly' : 'question-circle';

/** What the type icon says: "Azure Monitor health model", "Custom health model". */
export const typeLabel = (type: string): string => (type ? `${type} health model` : 'Health model');

/** The owner team's name, or "No owner": plain grey text. */
function Owner({ row: r }: { row: Row }) {
  const s = useStyles2(getStyles);
  if (!r.status.id || r.status.error) {
    return null;
  }
  return (
    <span className={s.owner} data-testid="row-owner" title={r.owner?.name}>
      <Text variant="bodySmall" color="secondary">
        {r.owner ? r.owner.name : 'No owner'}
      </Text>
    </span>
  );
}

const getStyles = (theme: GrafanaTheme2) => ({
  // The row's own grid class: the template comes from the list (ModelList), which every row sits in. The left padding
  // leaves room for the state bar.
  grid: css(tableGrid(theme)),
  // As the rows of Grafana's home page: 8 px of padding, a weak line between rows
  row: css({
    ...tableRow(theme),
    listStyle: 'none',
    '&:has([data-cover]:focus-visible)': { outline: `2px solid ${theme.colors.primary.main}`, outlineOffset: -2 },
  }),
  // The column names: small grey text over the rows, a weak line under them; in the rows' grid, so they line up
  header: css(tableHeader(theme)),
  head: css(tableHead(theme)),
  right: css({ textAlign: 'right', justifySelf: 'end', fontVariantNumeric: 'tabular-nums' }),
  // Covers the row so a click outside its buttons opens the dashboard; the buttons sit above it
  cover: css({ position: 'absolute', inset: 0, zIndex: 0 }),
  raised: css({ position: 'relative', zIndex: 1 }),
  model: css({ display: 'flex', flexDirection: 'column', minWidth: 0 }),
  line: css({ display: 'flex', alignItems: 'center', gap: theme.spacing(1), minWidth: 0 }),
  // The second line, as on Grafana's home page: 12 px over 18 px
  sub: css({
    height: 18,
    fontSize: theme.typography.bodySmall.fontSize,
    lineHeight: theme.typography.bodySmall.lineHeight,
  }),
  // The state as a bar down the row, inset from its edges, as in Grafana's alert list
  stateBar: css({ ...tableStateBar(theme), zIndex: 1 }),
  hidden: css({
    position: 'absolute',
    width: 1,
    height: 1,
    overflow: 'hidden',
    clip: 'rect(0 0 0 0)',
    whiteSpace: 'nowrap',
  }),
  name: css({
    overflow: 'hidden',
    textOverflow: 'ellipsis',
    whiteSpace: 'nowrap',
    minWidth: 0,
    color: theme.colors.text.primary,
    fontWeight: theme.typography.fontWeightRegular,
  }),
  bell: css({ flex: 'none', display: 'inline-flex', color: theme.colors.error.text }),
  cantRead: css({ flex: 'none', color: theme.colors.error.text, fontSize: theme.typography.bodySmall.fontSize }),
  typeIcon: css({ flex: 'none', color: theme.colors.text.secondary, display: 'inline-flex' }),
  owner: css({ overflow: 'hidden', textOverflow: 'ellipsis', whiteSpace: 'nowrap', minWidth: 0 }),
  cell: css({ display: 'flex', flexDirection: 'column', alignItems: 'flex-start', gap: 2, minWidth: 0 }),
  // An icon of the actions' cluster: one width, centered
  iconCell: css({ width: 28, display: 'flex', alignItems: 'center', justifyContent: 'center', flex: 'none' }),
  // The empty part of the buttons' cell lets the click through to the row's link; the buttons take theirs
  buttons: css({
    display: 'flex',
    justifyContent: 'flex-end',
    pointerEvents: 'none',
    '& > *': { pointerEvents: 'auto' },
  }),
  neutral: css({ background: theme.colors.border.medium }),
  placeholder: css({ '&:hover': { background: 'none' } }),
  bar: css(skeletonBar(theme)),
});
