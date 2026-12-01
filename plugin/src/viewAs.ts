/**
 * The dashboard's View as picker: whose default models the Health model list puts first. My teams (the default) is the
 * default models of every team the viewer is in, merged; a team is that team's list alone. Grafana Admins can look as
 * any team. The choice is in the address (`var-viewAs`) and a browser copy of the viewer's last one starts the next
 * dashboard (per viewer and browser, like the own default's copy in ownDefault.ts).
 */
import { config } from '@grafana/runtime';

import { getResource } from './resource';

import { teamDefaultModels, type TeamSettings } from './teams';

/** The value of My teams. */
export const VIEW_MINE = 'mine';

/** The browser's copy of the viewer's last choice. */
const COPY_KEY = 'azxmod-healthmodels-view-as';

export interface ViewTeam {
  id: string;
  name: string;
}

/** The viewer's last choice from the browser's copy; none: none made (or no storage). */
export function viewAsCopy(): string | undefined {
  try {
    return window.localStorage.getItem(COPY_KEY) || undefined;
  } catch {
    return undefined;
  }
}

/** Remembers the viewer's choice. */
export function rememberViewAs(value: string) {
  try {
    window.localStorage.setItem(COPY_KEY, value);
  } catch {
    // No storage: the next dashboard starts on My teams
  }
}

let mine: Promise<ViewTeam[]> | undefined;
let everyTeam: Promise<ViewTeam[]> | undefined;

const named = (teams: Array<{ id: number; name: string }>): ViewTeam[] =>
  teams.map((t) => ({ id: String(t.id), name: t.name })).sort((a, b) => a.name.localeCompare(b.name));

/** The teams the viewer is in, by name. */
export function myTeams(): Promise<ViewTeam[]> {
  return (mine ??= getResource<Array<{ id: number; name: string }>>('/api/user/teams')
    .then(named)
    .catch(() => []));
}

/** The teams the viewer can look as: their own, and for a Grafana Admin every team. */
export function viewableTeams(): Promise<ViewTeam[]> {
  if (!config.bootData?.user?.isGrafanaAdmin) {
    return myTeams();
  }
  return (everyTeam ??= getResource<{ teams?: Array<{ id: number; name: string }> }>('/api/teams/search', {
    perpage: 1000,
  })
    .then((r) => named(r.teams ?? []))
    .catch(() => myTeams()));
}

/** The picker's choices: My teams, then the teams, the viewer's last choice first so the variable starts on it. */
export function viewAsOptions(teams: ViewTeam[], last?: string): Array<{ text: string; value: string }> {
  const all = [{ text: 'My teams', value: VIEW_MINE }, ...teams.map((t) => ({ text: t.name, value: t.id }))];
  const i = all.findIndex((o) => o.value === last);
  return i > 0 ? [all[i], ...all.slice(0, i), ...all.slice(i + 1)] : all;
}

/** The default models a choice puts first: My teams, the viewer's teams merged; a team, its own list. */
export function defaultModelsFor(
  view: string,
  settings: Record<string, TeamSettings> | undefined,
  mineTeams: ViewTeam[]
): string[] {
  return teamDefaultModels(settings, view === VIEW_MINE || !view ? mineTeams.map((t) => t.id) : [view]);
}

/**
 * Tells the viewer's choice from the value a dashboard opened with. A dashboard load reads the View as list first
 * (`opened`), so the next value seen is what the address or the stored choice gave, never a choice; a later different one
 * is the viewer's change (`changed` says so once). The variable support keeps one for the datasource's life, which spans
 * dashboards, so every load resets it.
 */
export class ViewAsReads {
  private seen?: string;

  /** A dashboard load starts: the next value is the opening one. */
  opened() {
    this.seen = undefined;
  }

  /** Whether `asked` is the viewer's change (to remember); the opening value and the same value again are not. */
  changed(asked: string): boolean {
    if (!asked || asked.startsWith('$') || asked === this.seen) {
      return false;
    }
    const was = this.seen;
    this.seen = asked;
    return was !== undefined;
  }
}
