import { withConflict } from '../../components/useSave';
import { saveTeam, TeamDetails, TeamSave, TeamSettings } from '../../teams';

/*
 * What a team's Notifications box saves and shows: the settings' names, the save with its expectations, the typed
 * addresses and the Workflow link's placeholder.
 */

/** The team settings the settings file can set, as the rows name them. */
export const TEAM_FIELDS: Record<string, string> = {
  emailMembers: 'Email the members',
  email: 'Email',
  channel: 'Teams channel',
  workflow: 'Workflow link',
  slack: 'Slack channel',
  contactPoint: 'Contact point',
  defaultModels: 'Default models',
  mentions: 'Mentions',
};

/**
 * Every save sends only the settings its box changes ('' clears one), with the revision the drawer read and those
 * settings as it read them: another person's change to another setting stays, and one to the same setting is
 * refused (409). On a refusal the drawer shows the team as the other person left it, and the box says who.
 */
export async function persist(team: TeamDetails, patch: Partial<TeamSave>, onSaved: (t: TeamDetails) => void) {
  const s = team.settings;
  const expect: TeamSave['expect'] = {};
  if (patch.defaultModels !== undefined) {
    expect.defaultModels = s?.defaultModels ?? [];
  }
  if (patch.channel !== undefined) {
    expect.channel = s?.channel ?? '';
  }
  if (patch.email !== undefined) {
    expect.email = s?.email ?? [];
  }
  if (patch.emailMembers !== undefined) {
    expect.emailMembers = s?.emailMembers ?? true;
  }
  if (patch.slack !== undefined) {
    expect.slack = s?.slack ?? '';
  }
  if (patch.contactPoint !== undefined) {
    expect.contactPoint = s?.contactPoint ?? '';
  }
  if (patch.mentions !== undefined) {
    expect.mentions = s?.mentions ?? [];
  }
  if (patch.workflowUrl || patch.removeWorkflow) {
    expect.workflowSet = !!s?.workflowSet;
  }
  onSaved(
    await withConflict<TeamDetails, TeamDetails>(() => saveTeam(team.id, { ...patch, rev: team.rev, expect }), onSaved)
  );
}

/** The addresses typed in the Email row: separated by commas, semicolons, spaces or new lines; each once. */
export function emailList(text: string): string[] {
  return [...new Set(text.split(/[\s,;]+/).filter(Boolean))];
}

/** What the Workflow link box shows: the link host and first path segment, then dots (the secret is never sent), else only that a link is set. */
export function workflowPlaceholder(s: TeamSettings | undefined, removing: boolean): string {
  if (!s?.workflowSet || removing) {
    return 'https://…';
  }
  return s.workflowHint ? `${s.workflowHint}/…••••••` : 'Set (enter a new one to replace it)';
}
