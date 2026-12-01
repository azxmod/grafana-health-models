import React, { useEffect, useMemo, useRef, useState } from 'react';
import { css, cx } from '@emotion/css';
import { DataFrame, GrafanaTheme2, TimeRange } from '@grafana/data';
import { useStyles2 } from '@grafana/ui';

import { errorMessage } from '../../backend';
import { marksByEntity, Row, timeTicks, toRows } from './historyRows';
import { blockRows, openable } from './nestedRows';
import { historyFromOf, noHistoryBand } from './noHistory';
import { LABEL_WIDTH, Scale } from './timeline/layout';
import { TimelineAxis, TimelineLegend } from './timeline/TimelineAxis';
import { TimelineLabel } from './timeline/TimelineLabel';
import { TimelineTrack } from './timeline/TimelineTrack';

export type { Row } from './historyRows';

interface Props {
  /**
   * The entityTimeline or modelTimeline query's frames; meta.custom.row says where each goes and depth, when set,
   * its level (pkg/datasource/history history.go).
   */
  frames: DataFrame[];
  timeRange: TimeRange;
  timeZone: string;
  /** The annotation frames (the annotations query's): an entity row marks the data annotations on its entity. */
  annotations?: DataFrame[];
  /** Rows of entities show their name as a link to this (the entity's drawer). */
  onSelect?: (row: Row) => void;
  /**
   * Reads the entityTimeline of an entity of another model (modelId, entity): a row that nests one opens into its
   * signals and dependencies when this is set. Closed until clicked, one level per click.
   */
  loadNested?: (modelId: string, entity: string) => Promise<DataFrame[]>;
  /**
   * What the rows are of: model, entity and the time range as the dashboard's strings ("now-6h"). Opened rows are
   * kept while it stays the same (a Refresh reads them again) and closed when it changes.
   */
  scope?: string;
  /** The model (and entity) the rows are of: a nested chain that comes back to it has no arrow. */
  own?: { modelId: string; entity?: string };
  /** The state legend above the rows (default on); the model page's graph carries it instead. */
  legend?: boolean;
}

/**
 * The entity's history like the portal's Timeline: the entity, then its Signals and Dependencies as collapsible
 * groups with their signals and child entities, indented, each a bar of its states over the time range. Grafana's
 * state timeline can't indent or collapse rows, so this draws them. A row that nests another model's entity (Row.nest)
 * opens on its arrow into that entity's signals and dependencies (nestedRows.ts), read when first opened.
 */
export function TimelineRows({
  frames,
  timeRange,
  timeZone,
  annotations,
  onSelect,
  loadNested,
  scope = '',
  own,
  legend,
}: Props) {
  const s = useStyles2(getStyles);
  const from = timeRange.from.valueOf();
  const to = timeRange.to.valueOf();
  const rows = useMemo(() => toRows(frames, from, to), [frames, from, to]);
  const marks = useMemo(() => marksByEntity(annotations), [annotations]);
  // Everything starts expanded; the rows' arrows collapse them
  const [collapsed, setCollapsed] = useState<Set<string>>(() => new Set());
  // A model timeline's entity rows mark their entity's notes; an entity timeline has one entity, its first row
  const marksOf = (r: Row) =>
    r.entity
      ? (marks.get(r.entity.name) ?? [])
      : r.kind === 'entity' && r.depth === 0
        ? [...marks.values()].flat()
        : [];
  const [opened, setOpened] = useState<Set<string>>(() => new Set());
  const [blocks, setBlocks] = useState<Record<string, Block>>({});
  // What was read belongs to this scope: another entity or range starts closed, a Refresh keeps what is open
  const [scopeNow, setScopeNow] = useState(scope);
  const current = useRef(scopeNow);
  useEffect(() => {
    current.current = scopeNow;
  }, [scopeNow]);
  if (scopeNow !== scope) {
    setScopeNow(scope);
    setOpened(new Set());
    setBlocks({});
  }
  const ownKey = own ? `${own.modelId}|${own.entity ?? rows.find((r) => r.entity)?.entity?.name ?? ''}` : '';
  // The rows with the opened blocks under their rows, and the entities opened above each row, so a ring has no arrow
  const all = useMemo(() => {
    const out: Array<{ row: Row; path: string[]; inBlock: boolean }> = [];
    const add = (list: Row[], path: string[], inBlock: boolean) => {
      for (const r of list) {
        out.push({ row: r, path, inBlock });
        const b = blocks[r.key];
        if (b?.rows) {
          add(b.rows, b.path, true);
        }
      }
    };
    add(rows, ownKey ? [ownKey] : [], false);
    return out;
  }, [rows, blocks, ownKey]);
  // Rows with rows of their own in the model (a block's rows are not their own: the row opens them)
  const hasOwn = new Set(all.map((x) => x.row.parent).filter((p) => p === undefined || !blocks[p]));
  const canOpen = new Map(
    all
      .filter(
        (x) => loadNested && openable(x.row, x.inBlock) && !hasOwn.has(x.row.key) && !x.path.includes(nestKey(x.row))
      )
      .map((x) => [x.row.key, x])
  );
  const byKey = new Map(all.map((x) => [x.row.key, x.row]));
  // A row you open is closed until you do; the others start open and the arrows close them
  const closed = (key: string) => (canOpen.has(key) ? !opened.has(key) : collapsed.has(key));
  const hidden = (r: Row): boolean => {
    for (let p = r.parent; p; p = byKey.get(p)?.parent) {
      if (closed(p)) {
        return true;
      }
    }
    return false;
  };
  // The newest read of each opened row: an older answer that comes later is dropped
  const latest = useRef<Record<string, number>>({});
  const reading = useRef(new Set<string>());
  const read = (key: string) => {
    const x = canOpen.get(key);
    if (!x?.row.nest || !loadNested) {
      return;
    }
    const { modelId, entity } = x.row.nest;
    const g = current.current;
    const path = [...x.path, nestKey(x.row)];
    const n = (latest.current[key] ?? 0) + 1;
    latest.current[key] = n;
    reading.current.add(key);
    // A block already shown stays while it is read again
    blocks[key] || setBlocks((b) => ({ ...b, [key]: { status: 'loading', path, for: frames } }));
    const put = (block: Block) => {
      reading.current.delete(key);
      if (g === current.current && n === latest.current[key]) {
        setBlocks((b) => ({ ...b, [key]: block }));
      }
    };
    loadNested(modelId, entity).then(
      (fs) => put({ status: 'ready', path, for: frames, rows: blockRows(fs, from, to, x.row, modelId) }),
      (e) => put({ status: 'error', path, for: frames, error: errorMessage(e) })
    );
  };
  // After a Refresh the opened rows are read again, each when its row is there
  useEffect(() => {
    for (const key of opened) {
      const b = blocks[key];
      if (b && b.status === 'ready' && b.for !== frames && !reading.current.has(key)) {
        read(key);
      }
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [frames, blocks, opened]);
  const toggle = (key: string) => {
    if (canOpen.has(key)) {
      const wasOpen = opened.has(key);
      setOpened((o) => {
        const next = new Set(o);
        wasOpen ? next.delete(key) : next.add(key);
        return next;
      });
      // Read at the first opening, and again after a failure
      if (!wasOpen && (!blocks[key] || blocks[key].status === 'error')) {
        read(key);
      }
      return;
    }
    setCollapsed((c) => {
      const next = new Set(c);
      next.has(key) ? next.delete(key) : next.add(key);
      return next;
    });
  };
  const ticks = timeTicks(from, to, timeZone);
  const scale: Scale = { from, to, timeZone, at: (t) => `${((t - from) / (to - from)) * 100}%` };
  // The part of the range before the source's retention has no history: a gray band over it, with the date
  const cut = historyFromOf(frames);
  const noHistory = { share: noHistoryBand(cut, from, to), cut };

  return (
    <div className={s.container}>
      {legend !== false && <TimelineLegend />}
      <TimelineAxis scale={scale} ticks={ticks} noHistory={noHistory} />
      {all
        .filter((x) => !hidden(x.row))
        .map(({ row: r }) => {
          const block = blocks[r.key];
          const note = !opened.has(r.key)
            ? undefined
            : block?.status === 'error'
              ? `Can't read the timeline: ${block.error}`
              : block?.rows?.length === 0
                ? 'No signals or dependencies'
                : undefined;
          return (
            <React.Fragment key={r.key}>
              <div className={cx(s.row, s.line)}>
                <TimelineLabel
                  row={r}
                  hasChildren={hasOwn.has(r.key) || canOpen.has(r.key)}
                  collapsed={closed(r.key)}
                  busy={opened.has(r.key) && block?.status === 'loading'}
                  onToggle={toggle}
                  onSelect={onSelect}
                />
                <TimelineTrack row={r} scale={scale} marks={marksOf(r)} noHistory={noHistory} />
              </div>
              {note && (
                <div className={cx(s.note, s.line)} style={{ paddingLeft: (r.depth + 1) * 20 + 20 }} role="status">
                  {note}
                </div>
              )}
            </React.Fragment>
          );
        })}
    </div>
  );
}

const nestKey = (r: Row) => `${r.nest?.modelId}|${r.nest?.entity}`;

interface Block {
  status: 'loading' | 'ready' | 'error';
  /** The frames it was read after: other ones (a Refresh) make it stale. */
  for: DataFrame[];
  /** The nested entities opened on the way here: a row that nests one of them stays a leaf. */
  path: string[];
  rows?: Row[];
  error?: string;
}

export { LABEL_WIDTH };

const getStyles = (theme: GrafanaTheme2) => ({
  container: css`
    font-size: ${theme.typography.bodySmall.fontSize};
  `,
  row: css`
    display: flex;
    align-items: center;
    min-height: 32px;
  `,
  note: css`
    padding: ${theme.spacing(0.75, 0)};
    color: ${theme.colors.text.secondary};
  `,
  // Under each row, like the portal's list
  line: css`
    border-bottom: 1px solid ${theme.colors.border.weak};
  `,
});
