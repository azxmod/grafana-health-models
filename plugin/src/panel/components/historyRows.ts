import { DataFrame, dateTimeFormat, IconName } from '@grafana/data';

import { toState } from '../data';
import { cardIcon, HEALTH_MODEL_ICON } from '../icons';
import { HealthState } from '../types';
import { custom } from '../../frames';

// The timeline queries' frames as TimelineRows's rows (pure, tested): entityTimeline's (meta.custom.row says where
// each goes) and modelTimeline's (meta.custom.depth its level; pkg/datasource/history history.go).

export type Kind = 'entity' | 'signals' | 'signal' | 'dependencies' | 'child';

/** A signal's static rule (pkg/datasource/history frames_history.go signalValueFrame). */
export interface SignalRule {
  operator: string;
  threshold: number;
}

export interface Row {
  key: string;
  kind: Kind;
  label: string;
  icon: IconName;
  depth: number;
  /** The row it's under: collapsing that hides it. */
  parent?: string;
  segments: Array<{ from: number; to: number; state: HealthState }>;
  /** A signal's values in the range, oldest first, and its static rules: the row is drawn as a chart. */
  values?: {
    points: Array<[number, number, HealthState]>;
    /** The signal's own query's line, next to the recorded points (meta.custom.livePoints), and the one-line note when it has no datasource. */
    live?: Array<[number, number]>;
    note?: string;
    rules: Partial<Record<'degraded' | 'unhealthy', SignalRule>>;
  };
  /**
   * What opening the row reads: the model and entity whose entityTimeline lists under it (an entity that nests another
   * model's entity; inside an opened block every child, whose model is the block's: `modelId` empty until then).
   */
  nest?: { modelId: string; entity: string };
  /** The model timeline's entity rows: the entity's name and what the drawer needs (meta.custom). */
  entity?: {
    name: string;
    title: string;
    icon?: string;
    nestedModel?: string;
    nestedModelName?: string;
    nestedEntity?: string;
  };
}

/**
 * The row's state changes that are too close together to see, grouped: each group of two or more changes, each
 * change within gap of the previous one, at its middle.
 */
export function changeClusters(
  segments: Row['segments'],
  gap: number
): Array<{ at: number; changes: Array<{ at: number; from: HealthState; to: HealthState }> }> {
  const changes = segments.slice(1).map((g, i) => ({ at: g.from, from: segments[i].state, to: g.state }));
  const groups: Array<typeof changes> = [];
  for (const ch of changes) {
    const last = groups[groups.length - 1];
    if (last && ch.at - last[last.length - 1].at < gap) {
      last.push(ch);
    } else {
      groups.push([ch]);
    }
  }
  return groups.filter((g) => g.length > 1).map((g) => ({ at: (g[0].at + g[g.length - 1].at) / 2, changes: g }));
}

/** A time as the rows' tooltips show it. */
export const format = (t: number, timeZone: string) => dateTimeFormat(t, { format: 'YYYY-MM-DD HH:mm', timeZone });

const ROW_ICONS: Record<Kind, IconName> = {
  entity: 'cube',
  signals: 'list-ul',
  signal: 'chart-line',
  dependencies: 'sitemap',
  child: 'cube',
};

/**
 * What opening the row reads (Row.nest): the nested model's entity (a child that nests one, or the signal that carries
 * the state of the model a nesting entity nests), else (a child row) the child itself.
 */
function nestOf(meta: ReturnType<typeof custom>, f: DataFrame): Row['nest'] {
  if (
    typeof meta.nestedModel === 'string' &&
    (meta.row === 'child' || meta.row === 'signal' || meta.depth !== undefined)
  ) {
    const entity = meta.nestedEntity as string | undefined;
    return entity ? { modelId: meta.nestedModel, entity } : undefined;
  }
  const label = f.fields[1]?.labels?.entity;
  return meta.row === 'child' && label ? { modelId: '', entity: label } : undefined;
}

/** The frames as rows: each state lasts until the next one (the last until the range's end). */
export function toRows(frames: DataFrame[], from: number, to: number): Row[] {
  const rows: Row[] = [];
  let entity: string | undefined;
  let signals: string | undefined;
  let dependencies: string | undefined;
  const stack: string[] = [];
  frames.forEach((f, i) => {
    const kind = (custom(f).row as Kind | undefined) ?? (i === 0 ? 'entity' : 'signal');
    const icon = custom(f).icon as string | undefined;
    const label = (custom(f).title as string | undefined) ?? f.fields[1]?.config?.displayNameFromDS ?? f.name ?? '';
    const key = `${i}:${label}`;
    if (kind === 'child' && !dependencies) {
      // A roll-up rule without a row of its own (MinHealthy, MaxNotHealthy): the group's header only
      dependencies = 'dependencies';
      rows.push({
        key: dependencies,
        kind: 'dependencies',
        label: 'Dependencies',
        icon: ROW_ICONS.dependencies,
        depth: 1,
        parent: entity,
        segments: [],
      });
    }
    const meta = custom(f);
    // The model timeline: every row an entity at its depth, under the last row one level up
    const level = typeof meta.depth === 'number' ? meta.depth : undefined;
    const parent =
      level !== undefined
        ? stack[level - 1]
        : {
            entity: undefined,
            signals: entity,
            dependencies: entity,
            signal: signals ?? entity,
            child: dependencies,
          }[kind];
    const depth =
      level ?? (kind === 'entity' ? 0 : kind === 'signals' || kind === 'dependencies' ? 1 : parent === entity ? 1 : 2);
    if (level !== undefined) {
      stack[level] = key;
      stack.length = level + 1;
    }
    const times = f.fields[0]?.values ?? [];
    const states = f.fields[1]?.values ?? [];
    const segments: Row['segments'] = [];
    for (let j = 0; j < times.length; j++) {
      const start = Math.max(Number(times[j]), from);
      const end = Math.min(j + 1 < times.length ? Number(times[j + 1]) : to, to);
      const state = toState(states[j]);
      const last = segments[segments.length - 1];
      if (end <= start) {
        continue;
      }
      // One segment per state change: adjacent segments would show seams
      if (last && last.state === state && last.to >= start) {
        last.to = end;
      } else {
        segments.push({ from: start, to: end, state });
      }
    }
    const valueField = f.fields.find((x) => x.name === 'Value');
    const values = valueField
      ? {
          points: times
            .map(
              (t, j) => [Number(t), valueField.values[j], toState(states[j])] as [number, number | null, HealthState]
            )
            .filter((p): p is [number, number, HealthState] => p[1] != null && p[0] >= from && p[0] <= to),
          rules: (meta.rules ?? {}) as Partial<Record<'degraded' | 'unhealthy', SignalRule>>,
          live: Array.isArray(meta.livePoints) ? (meta.livePoints as Array<[number, number]>) : undefined,
          note: typeof meta.liveNote === 'string' ? meta.liveNote : undefined,
        }
      : undefined;
    rows.push({
      key,
      kind,
      label,
      values: values?.points.length ? values : undefined,
      icon:
        kind === 'entity' || kind === 'child'
          ? cardIcon(typeof meta.typeIcon === 'string' ? meta.typeIcon : undefined, icon, level === 0)
          : icon === 'HealthModel'
            ? HEALTH_MODEL_ICON
            : ROW_ICONS[kind],
      depth,
      parent,
      segments,
      nest: nestOf(meta, f),
      entity:
        typeof meta.entity === 'string'
          ? {
              name: meta.entity,
              title: label,
              icon,
              nestedModel: meta.nestedModel as string | undefined,
              nestedModelName: meta.nestedModelName as string | undefined,
              nestedEntity: meta.nestedEntity as string | undefined,
            }
          : undefined,
    });
    if (kind === 'entity') {
      entity = key;
    } else if (kind === 'signals') {
      signals = key;
    } else if (kind === 'dependencies') {
      dependencies = key;
    }
  });
  return rows;
}

const MINUTE = 60 * 1000;
const STEPS = [5, 10, 15, 30, 60, 120, 180, 360, 720, 1440, 2880, 10080].map((m) => m * MINUTE);

/** About six ticks at a round step, labeled with the time (or the date for steps of a day and more). */
export function timeTicks(from: number, to: number, timeZone: string): Array<{ at: number; label: string }> {
  const step = STEPS.find((s) => (to - from) / s <= 6) ?? STEPS[STEPS.length - 1];
  const daily = step >= 1440 * MINUTE;
  // Round to the step in the dashboard's zone: offset of the zone at the start
  const offset = new Date(from).getTimezoneOffset() * MINUTE;
  const first = Math.ceil((from - (timeZone === 'utc' ? 0 : offset)) / step) * step + (timeZone === 'utc' ? 0 : offset);
  const ticks = [];
  for (let t = first; t <= to; t += step) {
    ticks.push({ at: t, label: dateTimeFormat(t, { format: daily ? 'D MMM' : 'HH:mm', timeZone }) });
  }
  return ticks;
}

/** The tag every annotation of the datasource's annotations query has: the name of the entity it is a note on. */
export const ENTITY_TAG = 'azx-entity:';

export interface Mark {
  at: number;
  /** A region (a maintenance window) lasts to here (ms); a note on a moment has none. */
  end?: number;
  text: string;
  tags: string[];
}

/**
 * The dashboard's annotations (the panel data's annotation frames) that are notes on an entity, by entity name, found
 * by the annotations query's azx-entity:<name> tag; the entity's own tag isn't repeated in the tags. Each entity's
 * notes are oldest first.
 */
export function marksByEntity(annotations: DataFrame[] | undefined): Map<string, Mark[]> {
  const byEntity = new Map<string, Mark[]>();
  for (const frame of annotations ?? []) {
    const field = (name: string) => frame.fields.find((f) => f.name === name);
    const time = field('time');
    const text = field('text');
    const tags = field('tags');
    const timeEnd = field('timeEnd');
    if (!time || !tags) {
      continue;
    }
    for (let i = 0; i < frame.length; i++) {
      const value: unknown = tags.values[i];
      const list = (Array.isArray(value) ? value : typeof value === 'string' ? value.split(',') : []).map(String);
      const entity = list.find((t) => t.startsWith(ENTITY_TAG));
      if (!entity) {
        continue;
      }
      const name = entity.slice(ENTITY_TAG.length);
      const marks = byEntity.get(name) ?? [];
      const at = Number(time.values[i]);
      const end = Number(timeEnd?.values[i]);
      marks.push({
        at,
        ...(isFinite(end) && end > at ? { end } : {}),
        text: String(text?.values[i] ?? ''),
        tags: list.filter((t) => !t.startsWith(ENTITY_TAG)),
      });
      byEntity.set(name, marks);
    }
  }
  byEntity.forEach((marks) => marks.sort((a, b) => a.at - b.at));
  return byEntity;
}
