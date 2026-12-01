import React, { useEffect, useState } from 'react';
import { Alert, Button, Input, Stack, Switch } from '@grafana/ui';

import { errorMessage } from '../../backend';
import { SaveFooter } from '../../components/SaveFooter';
import { LastChange } from '../../components/LastChange';
import { useSavedNote } from '../../components/SavedNote';
import { Section } from '../../components/Section';
import { SettingRow } from '../../components/AppConfig/SettingRow';
import { slackChannelId } from '../../components/AppConfig/slackChannel';
import { teamsChannelId, teamsTeamId } from '../../components/AppConfig/teamsChannel';
import { canReceive, sendTestCard, TeamDetails, TeamSave, workflowProblem } from '../../teams';
import { ContactPointSelect } from './ContactPointSelect';
import { DefaultModelsList } from './DefaultModelsList';
import { DeliveryBadge } from './DeliveryBadge';
import { emailList, persist, TEAM_FIELDS, workflowPlaceholder } from './teamSave';

interface Props {
  team: TeamDetails;
  /** The models to choose a default from (ID and name). */
  models: Array<{ value: string; label: string }>;
  onSaved: (t: TeamDetails) => void;
  /** Whether the box holds changes not saved yet. */
  onDirty?: (dirty: boolean) => void;
}

/**
 * The team's Notifications box, the first of its drawer: where its cards go (a Teams channel for the bot, its own
 * Workflow link, never read back, email), its Grafana contact point (its cards and copies also go there as Grafana
 * alerts) and its default model (the one its people's dashboards open on), as rows with one Save at the bottom. Send
 * test card and Send test email are on their rows. Without a destination the team gets nothing and can't be
 * subscribed. Read-only for whoever may not change it (the team's admins and Grafana Admins may; the backend checks).
 */
export function TeamNotifications({ team, models, onSaved, onDirty }: Props) {
  const s = team.settings;
  const [channel, setChannel] = useState(s?.channel ?? '');
  // The Teams team of the channel: named by a pasted link (its groupId), kept while the channel stays, else none
  const [group, setGroup] = useState(s?.teamsTeam ?? '');
  const [email, setEmail] = useState((s?.email ?? []).join(', '));
  const savedMembers = s?.emailMembers ?? true;
  const [members, setMembers] = useState(savedMembers);
  const [slack, setSlack] = useState(s?.slack ?? '');
  const [workflow, setWorkflow] = useState('');
  const [removeWorkflow, setRemoveWorkflow] = useState(false);
  const [contactPoint, setContactPoint] = useState(s?.contactPoint ?? '');
  const [defaultModels, setDefaultModels] = useState(s?.defaultModels ?? []);
  const [busy, setBusy] = useState(false);
  const note = useSavedNote();
  const [result, setResult] = useState<{ title: string; text: string }>();
  const readOnly = !team.canEdit;
  // What the settings file manages is read-only: the control is disabled and marked Provisioned
  const prov = (field: string) => !!team.provisioned?.includes(field);
  const api = (field: string) => !!team.provisionedApi?.includes(field);
  const addresses = emailList(email);
  const savedDefaults = s?.defaultModels ?? [];
  const changed =
    channel.trim() !== (s?.channel ?? '') ||
    group !== (s?.teamsTeam ?? '') ||
    workflow.trim() !== '' ||
    removeWorkflow ||
    addresses.join(',') !== (s?.email ?? []).join(',') ||
    members !== savedMembers ||
    slack.trim() !== (s?.slack ?? '') ||
    contactPoint !== (s?.contactPoint ?? '') ||
    defaultModels.join('\n') !== savedDefaults.join('\n');
  useEffect(() => onDirty?.(changed), [changed, onDirty]);

  const save = async () => {
    setBusy(true);
    // Only what differs is sent, so another person's change to another setting stays
    const patch: Partial<TeamSave> = {};
    if (channel.trim() !== (s?.channel ?? '')) {
      patch.channel = channel.trim();
    }
    if (group !== (s?.teamsTeam ?? '')) {
      patch.teamsTeam = group;
    }
    if (workflow.trim()) {
      patch.workflowUrl = workflow.trim();
    }
    if (removeWorkflow) {
      patch.removeWorkflow = true;
    }
    if (addresses.join(',') !== (s?.email ?? []).join(',')) {
      patch.email = addresses;
    }
    if (members !== savedMembers) {
      patch.emailMembers = members;
    }
    if (slack.trim() !== (s?.slack ?? '')) {
      patch.slack = slack.trim();
    }
    if (contactPoint !== (s?.contactPoint ?? '')) {
      patch.contactPoint = contactPoint;
    }
    if (defaultModels.join('\n') !== savedDefaults.join('\n')) {
      patch.defaultModels = defaultModels;
    }
    try {
      await persist(team, patch, onSaved);
      setWorkflow('');
      setRemoveWorkflow(false);
      setEmail(addresses.join(', '));
      setSlack(slack.trim());
      setResult(undefined);
      note.show('Saved');
    } catch (e) {
      setResult({ title: 'Not saved', text: errorMessage(e) });
    } finally {
      setBusy(false);
    }
  };
  /** Sends a test card or email as saved, and says why it wasn't delivered. */
  const test = async (kind: 'card' | 'email' | 'slack') => {
    setBusy(true);
    const what = kind === 'email' ? 'email' : 'card';
    const only = kind === 'card' ? undefined : kind;
    try {
      const t = await sendTestCard(team.id, only);
      onSaved(t);
      const failed =
        only !== undefined
          ? t.deliveries?.[only]
          : [t.deliveries?.teams, t.deliveries?.workflow].find((d) => d && !d.ok);
      const bad = failed && !failed.ok ? failed : undefined;
      setResult(
        bad
          ? { title: `Test ${what} not delivered`, text: [bad.error, bad.next].filter(Boolean).join('. ') }
          : undefined
      );
      if (!bad) {
        note.show('Sent');
      }
    } catch (e) {
      setResult({ title: `Test ${what} not sent`, text: errorMessage(e) });
    } finally {
      setBusy(false);
    }
  };

  return (
    <Section
      title="Notifications"
      provisioned={(team.provisioned ?? [])
        .filter((f) => f !== 'group' && f !== 'mentions')
        .map((f) => TEAM_FIELDS[f] ?? f)}
      provisionedApi={(team.provisionedApi ?? [])
        .filter((f) => f !== 'group' && f !== 'mentions')
        .map((f) => TEAM_FIELDS[f] ?? f)}
    >
      {!canReceive(s) && (
        <Alert severity="warning" title="No channel, Workflow link or contact point: the team gets no cards" />
      )}
      {workflowProblem(s) && (
        <Alert severity="warning" title="Workflow link">
          {workflowProblem(s)}
        </Alert>
      )}
      {s?.contactPointMissing && (
        <Alert severity="warning" title="The contact point is gone">
          Grafana has no contact point named &quot;{s.contactPoint}&quot; any more. Pick another one, or clear it.
        </Alert>
      )}
      {result && (
        <Alert severity="error" title={result.title}>
          {result.text}
        </Alert>
      )}
      <div>
        <SettingRow
          label="Email the members"
          provisioned={prov('emailMembers')}
          provisionedApi={api('emailMembers')}
          help="Email each member's Grafana address, besides the other ways below: each works on its own"
        >
          <Switch
            aria-label="Email the members"
            disabled={readOnly}
            value={members}
            onChange={(ev) => setMembers(ev.currentTarget.checked)}
          />
        </SettingRow>
        <SettingRow
          label="Email"
          provisioned={prov('email')}
          provisionedApi={api('email')}
          help={
            <>
              Addresses separated by commas <DeliveryBadge d={team.deliveries?.email} />
            </>
          }
        >
          <Stack direction="row" gap={1} alignItems="center">
            <Input
              width={28}
              disabled={readOnly}
              value={email}
              placeholder="oncall@example.com, team@example.com"
              aria-label="Email to"
              onChange={(e) => setEmail(e.currentTarget.value)}
            />
            {!readOnly && (
              <Button
                variant="secondary"
                aria-label="Send a test email"
                tooltip={
                  s?.emailMembers
                    ? 'Sends a test email to the saved addresses and the team’s members'
                    : 'Sends a test email to the saved addresses'
                }
                onClick={() => test('email')}
                disabled={busy || changed || !(s?.email?.length || s?.emailMembers)}
              >
                Send test email
              </Button>
            )}
          </Stack>
        </SettingRow>
        <SettingRow
          label="Teams channel"
          provisioned={prov('channel')}
          provisionedApi={api('channel')}
          help={
            <>
              A link (Copy link in Teams) or an ID <DeliveryBadge d={team.deliveries?.teams} />
            </>
          }
        >
          <Stack direction="row" gap={1} alignItems="center">
            <Input
              width={28}
              disabled={readOnly}
              value={channel}
              placeholder="19:…@thread.tacv2"
              aria-label="Teams channel"
              onChange={(e) => {
                const id = teamsChannelId(e.currentTarget.value);
                setChannel(id);
                setGroup(teamsTeamId(e.currentTarget.value) || (id === (s?.channel ?? '') ? (s?.teamsTeam ?? '') : ''));
              }}
            />
            {!readOnly && (s?.channel || s?.workflowSet) && (
              <Button
                variant="secondary"
                aria-label="Send a test card"
                tooltip="Posts a test card through the channel and the Workflow link as saved"
                onClick={() => test('card')}
                disabled={busy || changed}
              >
                Send test card
              </Button>
            )}
          </Stack>
        </SettingRow>
        <SettingRow
          label="Workflow link"
          provisioned={prov('workflow')}
          provisionedApi={api('workflow')}
          provisionedAt={s?.workflowFrom ? `from $${s.workflowFrom}` : undefined}
          help={
            <>
              Posts in place of the bot <DeliveryBadge d={team.deliveries?.workflow} />
            </>
          }
        >
          <Stack direction="row" gap={1} alignItems="center">
            <Input
              width={28}
              disabled={readOnly}
              type="password"
              value={workflow}
              placeholder={workflowPlaceholder(s, removeWorkflow)}
              aria-label="Workflow link"
              onChange={(e) => setWorkflow(e.currentTarget.value)}
            />
            {s?.workflowSet && !readOnly && !prov('workflow') && (
              <Button variant="secondary" size="sm" onClick={() => setRemoveWorkflow(!removeWorkflow)}>
                {removeWorkflow ? 'Keep it' : 'Remove'}
              </Button>
            )}
          </Stack>
        </SettingRow>
        <SettingRow
          label="Slack channel"
          provisioned={prov('slack')}
          provisionedApi={api('slack')}
          help={
            <>
              Link or ID; /invite the app first <DeliveryBadge d={team.deliveries?.slack} />
            </>
          }
        >
          <Stack direction="row" gap={1} alignItems="center">
            <Input
              width={28}
              disabled={readOnly}
              value={slack}
              placeholder="C0123456789"
              aria-label="Slack channel"
              onChange={(e) => setSlack(slackChannelId(e.currentTarget.value))}
            />
            {!readOnly && (
              <Button
                variant="secondary"
                aria-label="Send a Slack test card"
                tooltip="Posts a test card in the saved Slack channel"
                onClick={() => test('slack')}
                disabled={busy || changed || !s?.slack}
              >
                Send test card
              </Button>
            )}
          </Stack>
        </SettingRow>
        <SettingRow
          label="Contact point"
          provisioned={prov('contactPoint')}
          provisionedApi={api('contactPoint')}
          help="Its cards and copies also go here as Grafana alerts"
        >
          <ContactPointSelect disabled={readOnly} value={contactPoint} onChange={setContactPoint} />
        </SettingRow>
        <SettingRow
          label="Default models"
          provisioned={prov('defaultModels')}
          provisionedApi={api('defaultModels')}
          help="Listed first on the team's dashboards, in this order; the first is what they open on"
        >
          <DefaultModelsList
            disabled={readOnly || prov('defaultModels') || api('defaultModels')}
            value={defaultModels}
            onChange={setDefaultModels}
            models={models}
          />
        </SettingRow>
      </div>
      <SaveFooter
        change={
          <LastChange change={s?.lastChange} about={/channel|workflow link|email|contact point|default models/} />
        }
        status={note.status(changed)}
        ariaLabel="Save the notification settings"
        canSave={!readOnly}
        disabled={busy || !changed}
        onSave={save}
      />
    </Section>
  );
}
