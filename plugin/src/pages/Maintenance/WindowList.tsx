import React, { useState } from 'react';
import { skeletonBar } from '../../components/Skeleton';
import { css } from '@emotion/css';
import { GrafanaTheme2 } from '@grafana/data';
import { Button, ConfirmModal, Icon, IconButton, Text, Tooltip, useStyles2 } from '@grafana/ui';
import { tableGrid, tableHead, tableHeader, tableList, tableRow, tableStateBar } from '../../components/listTable';
import { SortControl, SortHead } from '../../components/SortHead';

import {
  formatTime,
  MaintenanceWindow,
  windowDetail,
  windowSummary,
} from '../../components/maintenance/maintenanceResource';
import { repeatText } from '../../components/maintenance/repeat';
import { leftText, whenText } from './windows';

// The list of windows: a header and rows on one grid (data-grid; the cells say their column with data-col). A row has
// two lines: the window's name (the reason is its tooltip), and under it, in secondary text, the targets. From, To and
// Left are fixed, compact columns; the window is the flexible one. The grid is a size container: By goes when the list
// gets narrow. With `compact` (the model page, which lists one model's windows) a row is two lines and no columns: the
// name with the buttons, and "from – to · left" under it; there is no header.
const DATE = '124px';
const template = (by: boolean) =>
  ['minmax(200px, 2fr)', DATE, DATE, '136px', by && '80px', '148px'].filter(Boolean).join(' ');

const getGridStyles = () => ({
  list: css({
    containerType: 'inline-size',
    '[data-grid]': { gridTemplateColumns: template(true) },
    '@container (max-width: 899px)': {
      '[data-grid]': { gridTemplateColumns: template(false) },
      '[data-col="by"]': { display: 'none' },
    },
  }),
});

interface Props {
  windows: MaintenanceWindow[];
  now: number;
  busy: boolean;
  /** The model page's two-line rows, without a header: one model's windows, so no targets. */
  compact?: boolean;
  /** Reading: placeholder rows stand in for the rows. */
  loading?: boolean;
  /** The header's sort (the windows are in its order already). */
  sorting?: SortControl;
  /** A running window: ends it. */
  onEnd?: (w: MaintenanceWindow) => void;
  /** A window that has not ended: edits it; an upcoming one: removes it. */
  onEdit?: (w: MaintenanceWindow) => void;
  onDelete?: (w: MaintenanceWindow) => void;
  /** The model page: the model the windows are listed for, and its name. A window of several models has Edit and, in place of End now and Delete, Remove from this window. */
  modelId?: string;
  modelName?: string;
  onRemove?: (w: MaintenanceWindow) => void;
}

/**
 * The windows of the tab as rows in the Models box's look: the window (its name, and under it, in grey, its targets),
 * From, To, Left (time left of a running window, "in 2 h" for an upcoming one, how long a past one ran) and By, and
 * the buttons: Edit and End now on a running window, Edit and Delete (asked first) on an upcoming one, none on a past
 * one. A bar at the row's start is blue while it runs, grey while it is upcoming, none on Past.
 */
export function WindowList({
  windows,
  now,
  busy,
  compact,
  loading,
  sorting,
  modelId,
  modelName,
  onEnd,
  onEdit,
  onDelete,
  onRemove,
}: Props) {
  const g = useStyles2(getGridStyles);
  const s = useStyles2(getStyles);
  const head = (col: string, text: string, key = col) => (
    <SortHead col={col} sortKey={key} label={text} sorting={sorting} className={s.head} />
  );
  return (
    <div className={g.list} data-testid="window-list">
      {!compact && (
        <div className={`${s.grid} ${s.header}`} data-grid>
          {head('model', 'Window', 'window')}
          {head('from', 'From')}
          {head('to', 'To')}
          {head('left', windows.length > 0 && windows.every((w) => w.status === 'past') ? 'Duration' : 'Left')}
          {head('by', 'By')}
          <span />
        </div>
      )}
      <ul
        className={s.rows}
        {...(loading ? { 'aria-busy': true, 'aria-label': 'Loading', 'data-testid': 'placeholder-rows' } : {})}
      >
        {loading
          ? [0].map((i) => (
              <li key={i} className={`${s.grid} ${s.row}`} data-grid>
                <div data-col="model" className={s.model}>
                  <span className={s.bar} style={{ width: `${45 + ((i * 17) % 30)}%`, height: 14 }} />
                  <span className={s.bar} style={{ width: '35%', height: 10, marginTop: 6 }} />
                </div>
                <span data-col="from" className={s.bar} style={{ width: '70%', height: 12 }} />
                <span data-col="to" className={s.bar} style={{ width: '70%', height: 12 }} />
                <span data-col="left" className={s.bar} style={{ width: '50%', height: 12 }} />
                <span data-col="by" className={s.bar} style={{ width: '50%', height: 12 }} />
                <span />
              </li>
            ))
          : windows.map((w) => (
              <WindowRow
                key={w.id}
                w={w}
                now={now}
                busy={busy}
                compact={compact}
                modelId={modelId}
                modelName={modelName}
                onRemove={onRemove}
                onEnd={onEnd}
                onEdit={onEdit}
                onDelete={onDelete}
              />
            ))}
      </ul>
    </div>
  );
}

/** "example-shop, online-shop and example-shop-payments": the models a window covers. */
const modelsText = (w: MaintenanceWindow) => {
  const names = w.targets.map((t) => t.model || t.modelId);
  return names.length > 1 ? `${names.slice(0, -1).join(', ')} and ${names[names.length - 1]}` : (names[0] ?? '');
};

function WindowRow({
  w,
  now,
  busy,
  compact,
  modelId,
  modelName,
  onEnd,
  onEdit,
  onDelete,
  onRemove,
}: { w: MaintenanceWindow; now: number; compact?: boolean } & Pick<
  Props,
  'busy' | 'modelId' | 'modelName' | 'onEnd' | 'onEdit' | 'onDelete' | 'onRemove'
>) {
  const s = useStyles2(getStyles);
  // End now and Delete ask first, saying what they affect
  const [confirm, setConfirm] = useState<'end' | 'delete'>();
  const when = (t: string) => (
    <Tooltip content={formatTime(t)}>
      <span tabIndex={0}>
        <Text>{whenText(t, now)}</Text>
      </span>
    </Tooltip>
  );
  const name = (
    <Tooltip content={<span style={{ whiteSpace: 'pre-line' }}>{w.reason || w.name}</span>}>
      <span className={s.ellipsis} tabIndex={0} data-testid="window-name">
        {w.name}
      </span>
    </Tooltip>
  );
  const nameWithIcon = (
    <span className={s.nameLine}>
      {name}
      {w.repeat && (
        <Tooltip content={`Repeats ${repeatText(w.repeat).replace(/^Every/, 'every')}`}>
          <span className={s.repeatIcon} tabIndex={0} data-testid="window-repeat">
            <Icon name="sync" size="sm" />
          </span>
        </Tooltip>
      )}
    </span>
  );
  const bar = w.status !== 'past' && (
    <span
      className={`${s.stateBar} ${w.status === 'active' ? s.running : s.upcoming}`}
      data-testid="window-bar"
      aria-hidden
    />
  );
  // In the model page (the only list that passes `modelId`; the Maintenance page never does) a window of several
  // models is not ended or deleted from here: this model leaves it
  const shared = !!modelId && w.targets.length > 1;
  const edit = onEdit && (
    <IconButton name="pen" tooltip="Edit" aria-label="Edit" disabled={busy} onClick={() => onEdit(w)} />
  );
  const buttons = (
    <div data-col="actions" className={s.buttons}>
      <span className={s.slotEnd}>
        {w.status === 'active' && !shared && onEnd && (
          <Button size="sm" variant="secondary" icon="ban" disabled={busy} onClick={() => setConfirm('end')}>
            End now
          </Button>
        )}
      </span>
      <span className={s.slotEdit}>{w.status !== 'past' && edit}</span>
      <span className={s.slotDelete}>
        {w.status !== 'past' && shared && onRemove && (
          <IconButton
            name="minus-circle"
            tooltip={`Remove ${modelName || 'this model'} from this window; it stays for ${w.targets
              .filter((t) => t.modelId.toLowerCase() !== modelId.toLowerCase())
              .map((t) => t.model || t.modelId)
              .join(', ')}`}
            aria-label="Remove from this window"
            disabled={busy}
            onClick={() => onRemove(w)}
          />
        )}
        {!shared && onDelete && (w.status === 'upcoming' || (w.status === 'active' && w.repeat)) && (
          <IconButton
            name="trash-alt"
            tooltip={w.repeat ? 'Delete the repeating window' : 'Delete'}
            aria-label="Delete"
            disabled={busy}
            onClick={() => setConfirm('delete')}
          />
        )}
      </span>
      <ConfirmModal
        isOpen={!!confirm}
        title={
          confirm === 'end'
            ? w.repeat
              ? 'End this occurrence now?'
              : 'End this window now?'
            : w.repeat
              ? 'Delete this repeating window?'
              : 'Delete this window?'
        }
        body={
          w.repeat
            ? confirm === 'end'
              ? `End this occurrence of “${w.name}”? It covers ${modelsText(w)}. The next one starts as scheduled.`
              : `Delete “${w.name}”? It covers ${modelsText(w)}. The running occurrence ends and none follow.`
            : `${confirm === 'end' ? 'End' : 'Delete'} “${w.name}”? It covers ${modelsText(w)}.`
        }
        confirmText={confirm === 'end' ? 'End now' : 'Delete'}
        onConfirm={() => {
          const kind = confirm;
          setConfirm(undefined);
          if (kind === 'end') {
            onEnd?.(w);
          } else {
            onDelete?.(w);
          }
        }}
        onDismiss={() => setConfirm(undefined)}
      />
    </div>
  );
  if (compact) {
    // "Today 20:21 – Today 22:21 · in 1 h 30 min", or "· 18 min left" while it runs
    const left = w.status === 'active' ? `${leftText(w, now)} left` : leftText(w, now);
    return (
      <li className={`${s.row} ${s.compact}`} data-testid="window-row">
        {bar}
        <div className={`${s.compactMain} ${s.afterBar}`}>
          <div className={s.compactLine}>
            {nameWithIcon}
            {buttons}
          </div>
          <span className={s.ellipsis}>
            <Text variant="bodySmall" color="secondary">
              {whenText(w.start, now)} – {whenText(w.end, now)} · {left}
            </Text>
          </span>
        </div>
      </li>
    );
  }
  return (
    <li className={`${s.grid} ${s.row}`} data-grid data-testid="window-row">
      {bar}
      <div data-col="model" className={`${s.model} ${s.afterBar}`}>
        {nameWithIcon}
        <Tooltip content={<span style={{ whiteSpace: 'pre-line' }}>{windowDetail(w)}</span>}>
          <span className={`${s.ellipsis} ${s.sub}`} tabIndex={0} data-testid="window-targets">
            <Text variant="bodySmall" color="secondary">
              {w.repeat ? `${repeatText(w.repeat)} · ` : ''}
              {windowSummary(w)}
            </Text>
          </span>
        </Tooltip>
      </div>
      <div data-col="from">{when(w.start)}</div>
      <div data-col="to">{when(w.end)}</div>
      <div data-col="left">
        <Text color={w.status === 'active' ? 'primary' : 'secondary'}>{leftText(w, now)}</Text>
      </div>
      <div data-col="by" className={s.cell}>
        <Tooltip content={w.by || ''} show={w.by ? undefined : false}>
          <span className={s.ellipsis} tabIndex={w.by ? 0 : undefined}>
            <Text color="secondary">{w.by || '—'}</Text>
          </span>
        </Tooltip>
      </div>
      {buttons}
    </li>
  );
}

/** The color of a running maintenance window: the page's bar. */
const runningColor = (theme: GrafanaTheme2) => theme.colors.info.main;

const getStyles = (theme: GrafanaTheme2) => ({
  grid: css({ ...tableGrid(theme), '& > *': { minWidth: 0, whiteSpace: 'nowrap' } }),
  row: css(tableRow(theme)),
  rows: css(tableList()),
  header: css(tableHeader(theme)),
  head: css(tableHead(theme)),
  // The bar at the row's start, inset from its edges as the model rows' state bar is
  stateBar: css(tableStateBar(theme)),
  running: css({ background: runningColor(theme) }),
  upcoming: css({ background: theme.colors.border.medium }),
  model: css({ display: 'flex', flexDirection: 'column', minWidth: 0 }),
  ellipsis: css({ display: 'block', overflow: 'hidden', textOverflow: 'ellipsis', whiteSpace: 'nowrap', minWidth: 0 }),
  sub: css({
    height: 18,
    fontSize: theme.typography.bodySmall.fontSize,
    lineHeight: theme.typography.bodySmall.lineHeight,
  }),
  cell: css({ minWidth: 0, overflow: 'hidden' }),
  // Edit, End now and Delete each have a slot of fixed width, so the buttons line up on every row
  buttons: css({ display: 'flex', alignItems: 'center', justifyContent: 'flex-end', gap: 4, flex: '0 0 auto' }),
  slotEdit: css({ display: 'flex', justifyContent: 'center', width: 28 }),
  slotEnd: css({ display: 'flex', justifyContent: 'center', width: 84 }),
  slotDelete: css({ display: 'flex', justifyContent: 'center', width: 28 }),
  repeatIcon: css({ flex: '0 0 auto', color: theme.colors.text.secondary }),
  nameLine: css({ display: 'flex', alignItems: 'center', gap: theme.spacing(0.5), minWidth: 0 }),
  // The text after the state bar when the table is flush (FlushTable)
  afterBar: css({ paddingLeft: 'var(--table-bar-pad, 0px)' }),
  compact: css(tableGrid(theme)),
  compactMain: css({ display: 'flex', flexDirection: 'column', minWidth: 0 }),
  compactLine: css({ display: 'flex', alignItems: 'center', justifyContent: 'space-between', gap: theme.spacing(1) }),
  bar: css(skeletonBar(theme)),
});
