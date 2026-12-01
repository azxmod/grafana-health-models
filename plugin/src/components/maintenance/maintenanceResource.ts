import { appResource, deleteResource, getResource, postResource, putResource } from '../../resource';

import { formatUserTime } from '../../userTime';
import { browserZone, Repeat, repeatProblems } from './repeat';

/** One entity of a window's target: its name and, when it has one, its title. */
export interface WindowEntity {
  name: string;
  title?: string;
}

/** One model of a window: the listed entities (each with what is below it), none for the Model (all its entities). */
export interface WindowTarget {
  modelId: string;
  model?: string;
  entities?: WindowEntity[];
}

/** A maintenance window as the app's maintenance resource gives it (pkg/features/maintenance resource.go). */
export interface MaintenanceWindow {
  id: string;
  /** What the window is called; windows saved without one show the first line of their reason. */
  name: string;
  start: string;
  end: string;
  reason?: string;
  by?: string;
  targets: WindowTarget[];
  /** The time zone a once window was entered in. */
  zone?: string;
  /** A repeating window: start and end are its current occurrence (running, else the next). */
  repeat?: Repeat;
  /** On a past occurrence: the repeating window it belonged to. */
  series?: string;
  status: 'upcoming' | 'active' | 'past' | 'deleted';
  /** The revision an edit names (a save of an older one is refused with 409). */
  rev?: number;
  lastChange?: { by: string; at: string; what: string };
  /** After a change: what went wrong without undoing it (the timeline's band not written). */
  warning?: string;
}

const URL = appResource('maintenance');

export async function listWindows(): Promise<MaintenanceWindow[]> {
  const r = await getResource<{ windows: MaintenanceWindow[] }>(URL);
  return r.windows ?? [];
}

/** One target of the form: a model, and the chosen entities (names), none for the Model. */
export interface TargetForm {
  modelId?: string;
  entities: string[];
  /** Tells the row apart in the form (not sent). */
  uid?: string;
}

/**
 * The window's time as Grafana's time range picker holds it: each end is a date-math text ("now", "now+2h") or an
 * absolute time (ms since the epoch). It is made absolute when the form is sent.
 */
export interface When {
  from: string | number;
  to: string | number;
}

/** What the create call sends. */
export interface WindowForm {
  name: string;
  targets: TargetForm[];
  when: When;
  reason: string;
  /** Repeating: the rule replaces When. */
  repeat?: Repeat;
  /** The time zone a once window is entered in (default: the browser's). */
  zone?: string;
}

export const MAX_DAYS = 90;
export const MAX_REASON = 200;
export const MAX_NAME = 60;
export const MAX_TARGETS = 50;

export const DEFAULT_WHEN: When = { from: 'now', to: 'now+1h' };

const UNIT_MS: Record<string, number> = { s: 1000, m: 60_000, h: 3_600_000, d: 86_400_000, w: 7 * 86_400_000 };

/** One end of a When as ms: an absolute time as it is, "now" and "now+2h" (also minus) from now; none if it isn't one. */
export function resolveTime(t: string | number, now: number): number | undefined {
  if (typeof t === 'number') {
    return t;
  }
  const m = /^now(?:([+-])(\d+)([smhdw]))?$/.exec(t.trim());
  if (!m) {
    return undefined;
  }
  return m[1] ? now + (m[1] === '-' ? -1 : 1) * Number(m[2]) * UNIT_MS[m[3]] : now;
}

/** The start and the end of a When as ms (a start in the past is now when sent). */
export function resolveWhen(w: When, now: number): { start?: number; end?: number } {
  return { start: resolveTime(w.from, now), end: resolveTime(w.to, now) };
}

/** The problems with the form (empty: ready to send), in words for the fields. */
export function validateForm(f: WindowForm, now: number): string[] {
  const errors: string[] = [];
  const { start: from, end } = resolveWhen(f.when, now);
  const start = from ?? now;
  if (f.repeat) {
    errors.push(...repeatProblems(f.repeat, now));
  } else if (end === undefined || from === undefined) {
    errors.push('Choose when the window starts and ends.');
  } else if (end <= Math.max(start, now)) {
    errors.push(end <= now ? 'The end is in the past.' : 'The end must be after the start.');
  } else if (end - start > MAX_DAYS * 86_400_000) {
    errors.push(`A window can last at most ${MAX_DAYS} days.`);
  }
  if (!f.name.trim()) {
    errors.push('Give the window a name.');
  }
  if (f.name.length > MAX_NAME) {
    errors.push(`The name is limited to ${MAX_NAME} characters.`);
  }
  if (!f.reason.trim()) {
    errors.push('Give the reason: it is shown on the cards.');
  }
  if (f.reason.length > MAX_REASON) {
    errors.push(`The reason is limited to ${MAX_REASON} characters.`);
  }
  errors.push(...targetProblems(f.targets));
  return errors;
}

/** The problems with the targets: none, a row without a model, a model twice. */
export function targetProblems(targets: TargetForm[]): string[] {
  if (targets.length === 0) {
    return ['Add at least one model.'];
  }
  const errors: string[] = [];
  if (targets.some((t) => !t.modelId)) {
    errors.push('Choose the model in every target.');
  }
  const ids = targets.map((t) => t.modelId?.toLowerCase()).filter(Boolean);
  if (new Set(ids).size < ids.length) {
    errors.push('A model can be in the window once: one target per model.');
  }
  if (targets.length > MAX_TARGETS) {
    errors.push(`A window can name at most ${MAX_TARGETS} models.`);
  }
  return errors;
}

/** The create call's body. */
export function toRequest(f: WindowForm, now: number): Record<string, unknown> {
  const { start: from, end } = resolveWhen(f.when, now);
  const start = from !== undefined && from > now ? from : undefined;
  return {
    name: f.name.trim() || undefined,
    targets: f.targets.map((t) => ({
      modelId: t.modelId,
      entities: t.entities.length ? t.entities : undefined,
    })),
    start: f.repeat || start === undefined ? undefined : new Date(start).toISOString(),
    end: f.repeat || end === undefined ? undefined : new Date(end).toISOString(),
    repeat: f.repeat ? { ...f.repeat, until: f.repeat.until || undefined } : undefined,
    zone: f.repeat ? undefined : (f.zone ?? browserZone()),
    reason: f.reason.trim() || undefined,
  };
}

export function createWindow(f: WindowForm, now = Date.now()): Promise<MaintenanceWindow> {
  return postResource<MaintenanceWindow>(URL, toRequest(f, now));
}

/** An upcoming window as the form shows it, to edit: its times, the targets, the reason. */
export function formOf(w: MaintenanceWindow): WindowForm {
  return {
    targets: w.targets.map((t) => ({
      modelId: t.modelId,
      entities: (t.entities ?? []).map((e) => e.name),
    })),
    name: w.name,
    when: { from: Date.parse(w.start), to: Date.parse(w.end) },
    reason: w.reason ?? '',
    repeat: w.repeat,
    zone: w.zone,
  };
}

/** Saves the edit of an upcoming window; rev is the revision the form read. */
export function updateWindow(
  id: string,
  f: WindowForm,
  rev: number | undefined,
  now = Date.now()
): Promise<MaintenanceWindow> {
  return putResource<MaintenanceWindow>(`${URL}/${id}`, { ...toRequest(f, now), rev });
}

export function endWindow(id: string): Promise<MaintenanceWindow> {
  return postResource<MaintenanceWindow>(`${URL}/${id}/end`);
}

export function deleteWindow(id: string): Promise<MaintenanceWindow> {
  return deleteResource<MaintenanceWindow>(`${URL}/${id}`);
}

/** Ended windows are listed this long (the app keeps them as long as the history). */
export const PAST_DAYS = 30;

const targetName = (t: WindowTarget) => t.model || t.modelId;
const entityLabel = (e: WindowEntity) => e.title || e.name;

/**
 * The window's targets in one line, as the backend's Window.Summary: "example-shop", "online-shop: Storage, Order queue",
 * "example-shop, online-shop: Storage, Order queue", always the names (the row cuts it with an ellipsis and has windowDetail in its tooltip).
 */
export function windowSummary(w: Pick<MaintenanceWindow, 'targets'>): string {
  const models = w.targets.map(targetName).join(', ');
  const entities = w.targets.flatMap((t) => (t.entities ?? []).map(entityLabel));
  return entities.length ? `${models}: ${entities.join(', ')}` : models;
}

/** One line per target ("example-shop: all entities", "online-shop: Storage, Order queue"), for a tooltip. */
export function windowDetail(w: Pick<MaintenanceWindow, 'targets'>): string {
  return w.targets
    .map(
      (t) =>
        `${targetName(t)}: ${!t.entities?.length ? 'all entities' : (t.entities ?? []).map(entityLabel).join(', ')}`
    )
    .join('\n');
}

/** Whether the window has a target on the model. */
export const hasModel = (w: Pick<MaintenanceWindow, 'targets'>, modelId: string): boolean =>
  w.targets.some((t) => t.modelId.toLowerCase() === modelId.toLowerCase());

/** A time in the user's Grafana time zone. */
export const formatTime = formatUserTime;
