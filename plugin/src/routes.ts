/**
 * The addresses of the app's pages, built in one place: the page paths under `/a/<app>`, their `?tab=` views, a model's
 * page (its ID URI-encoded, the way through the graph's context in `from=`) and the links the cards and drawers open
 * (the Handle drawer, an alert, Acknowledge, Maintenance, a team's settings). Pure strings; `openModelPage` is the one
 * call that moves the browser.
 */
import { locationService } from '@grafana/runtime';

import pluginJson from './plugin.json';

/** The app's own address; every page is under it. */
export const APP_BASE = `/a/${pluginJson.id}`;

/** The app's pages, as Grafana's menu lists them. */
export type AppPage = 'overview' | 'models' | 'alerts' | 'maintenance' | 'diagnostics' | 'settings';

/** Where each page is. */
export const APP_PAGE_URLS: Record<AppPage, string> = {
  overview: APP_BASE,
  models: `${APP_BASE}/models`,
  alerts: `${APP_BASE}/alerts`,
  maintenance: `${APP_BASE}/maintenance`,
  diagnostics: `${APP_BASE}/diagnostics`,
  settings: `${APP_BASE}/settings`,
};

/** The Settings page's view (`?tab=`): the Teams tab has none. */
export const settingsUrl = (tab?: 'tenants' | 'resource-types') =>
  tab ? `${APP_PAGE_URLS.settings}?tab=${tab}` : APP_PAGE_URLS.settings;

/** The Diagnostics page's view (`?tab=`): Diagnostics has none. */
export const diagnosticsUrl = (tab?: 'rendering') =>
  tab ? `${APP_PAGE_URLS.diagnostics}?tab=${tab}` : APP_PAGE_URLS.diagnostics;

/** The Settings page's Teams tab (the default) with the team's settings drawer open (`?team=`, the Grafana team's ID). */
export const teamSettingsUrl = (id: string) => `${APP_PAGE_URLS.settings}?team=${encodeURIComponent(id)}`;

/** The Alerts page with the Handle drawer of a card open, on Mute or Resolve (`?handle=<card key>&option=`). */
export const handleUrl = (card: string, option: 'mute' | 'resolve') =>
  `${APP_PAGE_URLS.alerts}?handle=${encodeURIComponent(card)}&option=${option}`;

/** The Mute page of a card (`?card=<card key>`). */
export const muteUrl = (card: string) => `${APP_BASE}/mute?card=${card}`;

/** The Acknowledge page for an Azure alert (`?alert=<alert ID>`). */
export const acknowledgeUrl = (alertId: string) => `${APP_BASE}/acknowledge?alert=${encodeURIComponent(alertId)}`;

/** The Alerts page with an alert's drawer open (`?alert=<model>|<entity>|<fired>`): each part encoded, joined with `|`. */
export const alertUrl = (modelId: string, entity: string, fired: number) =>
  `${APP_PAGE_URLS.alerts}?alert=${[modelId, entity].map(encodeURIComponent).join('|')}|${fired}`;

/** Grafana's page of the plugin's configuration, on a tab (`database`, `images`, …) or the first. */
export const configUrl = (tab?: string) => `/plugins/${pluginJson.id}?page=configuration${tab ? `&tab=${tab}` : ''}`;

/**
 * The model's page's trail: the models passed, each with the title of the card that led on (`via`) and the entity of
 * that model to open it on (`entity`: that card, or what was picked).
 */
export type Trail = Array<{ modelId: string; via?: string; entity?: string }>;

/** How many steps before the current model the trail keeps (the oldest go first). */
const TRAIL_MAX = 2;

// A model ID, title or entity name in the address: its `%` and `~` (the step's own separator) are escaped
const enc = (s: string) => s.replace(/%/g, '%25').replace(/~/g, '%7E');
const dec = (s: string | undefined) => {
  try {
    return s ? decodeURIComponent(s) : undefined;
  } catch {
    return s || undefined;
  }
};

/** The trail in a page's address (`from=<model ID>~<title>[~<entity>]`, oldest first). */
export function trailOf(params: URLSearchParams): Trail {
  return params
    .getAll('from')
    .map((v) => {
      const [modelId, via, entity] = v.split('~');
      return { modelId: dec(modelId) ?? '', via: dec(via), entity: dec(entity) };
    })
    .filter((s) => s.modelId)
    .slice(-TRAIL_MAX);
}

/**
 * The trail after a step to the model `to`: one more step (`step`: the model left), at most TRAIL_MAX; a step back to a
 * model already in the trail cuts the trail there (chat, commitments, and back to chat is just chat).
 */
export function stepTrail(trail: Trail, step: Trail[number], to: string): Trail {
  const at = trail.findIndex((s) => s.modelId === to);
  return at >= 0 ? trail.slice(0, at) : [...trail, step].slice(-TRAIL_MAX);
}

/** A model page's path under the app (`models/<ID>`, URI-encoded; no leading slash: Grafana's short links want it so). */
export const modelPath = (id: string) => `a/${pluginJson.id}/models/${encodeURIComponent(id)}`;

/**
 * A model's page in the app (`/models/<ID>`, URI-encoded), on its Graph (the first tab, no parameter), or on the tab
 * named (`?tab=commitments|maintenance|alerts|settings`); the Graph with an entity picked is `?entity=`.
 */
export function modelUrl(
  id: string,
  tab?: 'graph' | 'commitments' | 'maintenance' | 'alerts' | 'settings',
  entity?: string,
  from: Trail = []
): string {
  const q = new URLSearchParams();
  if (tab && tab !== 'graph') {
    q.set('tab', tab);
  }
  if (entity) {
    q.set('entity', entity);
  }
  from.forEach((s) => q.append('from', `${enc(s.modelId)}~${enc(s.via ?? '')}${s.entity ? `~${enc(s.entity)}` : ''}`));
  return `/${modelPath(id)}${q.size ? `?${q}` : ''}`;
}

/**
 * The model ID of a model page's address: React Router has decoded the splat once and left each `/` of the ID as
 * `%2F` (an ID is one segment, `modelUrl` encodes it whole), so only those are put back. A second decode would
 * break an ID with a `%` and throw on a malformed sequence.
 */
export const modelIdOf = (splat: string | undefined): string => (splat ?? '').replace(/%2F/gi, '/');

/** The Maintenance page with the schedule drawer open and filled in (`?schedule=1&model=&entity=`). */
export const scheduleMaintenanceUrl = (modelId: string, entity: string) =>
  `${APP_PAGE_URLS.maintenance}?schedule=1&model=${encodeURIComponent(modelId)}&entity=${encodeURIComponent(entity)}`;

/**
 * The entity a link to a model's page picks for an alert: the alert's entity, none for the model's own root (the entity named
 * like the model: the last segment of its ID, the rule the card's button uses too, `modelPageURL` in `links.go`).
 */
export function pickedFor(modelId: string, entity: string | undefined): string | undefined {
  const root = modelId.slice(modelId.lastIndexOf('/') + 1);
  return entity && entity.toLowerCase() !== root.toLowerCase() ? entity : undefined;
}

/** Opens a model's page (the list's rows), on its Graph, or the tab named. */
export function openModelPage(id: string, tab?: Parameters<typeof modelUrl>[1], entity?: string) {
  locationService.push(modelUrl(id, tab, entity));
}
