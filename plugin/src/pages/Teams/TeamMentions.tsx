import React, { useEffect, useState } from 'react';
import { css } from '@emotion/css';
import { GrafanaTheme2 } from '@grafana/data';
import { Alert, Combobox, IconButton, MultiCombobox, RadioButtonGroup, Text, useStyles2 } from '@grafana/ui';

import { errorMessage } from '../../backend';
import { SaveFooter } from '../../components/SaveFooter';
import { useSave } from '../../components/useSave';
import { LastChange } from '../../components/LastChange';
import { useSavedNote } from '../../components/SavedNote';
import { Section } from '../../components/Section';
import { Mention, MentionRule, readTags, TeamDetails, TeamTags } from '../../teams';
import { lastSegment } from './TeamModels';
import { persist, TEAM_FIELDS } from './teamSave';

const STATES = ['Unhealthy', 'Degraded'] as const;
type RuleState = (typeof STATES)[number];
type Choice = 'off' | MentionRule;

interface Props {
  team: TeamDetails;
  /** The models a tag can be limited to (ID and name). */
  models?: Array<{ value: string; label: string }>;
  onSaved: (t: TeamDetails) => void;
  onDirty?: (dirty: boolean) => void;
}

/** What a rule is called on the page. */
const CHOICES: Array<{ value: Choice; label: string; description: string }> = [
  { value: 'off', label: 'Off', description: 'Not mentioned in this state' },
  { value: 'once', label: 'Once', description: 'The first time the card reaches this state' },
  { value: 'every', label: 'Every change', description: 'At each reply in the thread while the card is in this state' },
];

/** The mentions as the backend keeps them: a tag with no rule is none. */
function normalized(ms: Mention[]): Mention[] {
  return ms
    .map((m) => {
      const { models, ...rest } = m;
      return {
        ...rest,
        ...(models?.length ? { models: [...models].sort() } : {}),
        rules: Object.fromEntries(Object.entries(m.rules ?? {}).filter(([, r]) => r)),
      };
    })
    .filter((m) => Object.keys(m.rules).length > 0);
}

type Chat = 'teams' | 'slack';

/** The options with the scoped models the list doesn't know (gone, or their source hasn't answered) named by the end of their ID. */
function withUnknown(models: Array<{ value: string; label: string }>, scoped: string[] = []) {
  const known = new Set(models.map((o) => o.value.toLowerCase()));
  const extra = scoped
    .filter((id) => !known.has(id.toLowerCase()))
    .map((id) => ({ value: id, label: lastSegment(id), description: id }));
  return [...models, ...extra];
}

/**
 * The tags the team's cards mention (docs/notifications/ms-teams.md, slack.md): per chat the team has a channel in, a
 * list of its Teams tags (those of the channel's Teams team) or Slack user groups (the workspace's), read live
 * (GET teams/{id}/tags, with ?chat=slack), each with a rule per state: Off, Once or Every change. The mention rides on
 * the card's first post and its thread's replies. Each tag can be limited to models (empty: every card of the team).
 * One Save for both lists, like the other boxes.
 */
export function TeamMentions({ team, models = [], onSaved, onDirty }: Props) {
  const s = team.settings;
  const styles = useStyles2(getStyles);
  // The settings file or the API (lock=true) sets the mentions: read-only here, marked Provisioned
  const locked = !!team.provisioned?.includes('mentions');
  const readOnly = !team.canEdit || locked;
  const saved = s?.mentions ?? [];
  const [draft, setDraft] = useState<Mention[]>(saved);
  const { busy, error, run } = useSave();
  const note = useSavedNote();
  const changed = JSON.stringify(normalized(draft)) !== JSON.stringify(normalized(saved));
  useEffect(() => onDirty?.(changed), [changed, onDirty]);
  const chats: Chat[] = [];
  if (s?.channel || s?.workflowSet) {
    chats.push('teams');
  }
  if (s?.slack) {
    chats.push('slack');
  }
  const save = async () => {
    const done = await run(() => persist(team, { mentions: normalized(draft) }, onSaved));
    if (done.ok) {
      note.show('Saved');
    }
  };

  return (
    <Section
      title="Mentions"
      description="Tags and user groups from the channels' chats. A card mentions the ones you add here, for the models you pick (none: every model)."
      provisioned={locked ? [TEAM_FIELDS.mentions] : undefined}
      provisionedApi={locked && team.provisionedApi?.includes('mentions') ? [TEAM_FIELDS.mentions] : undefined}
    >
      {error && (
        <Alert severity="error" title="Not saved">
          {error}
        </Alert>
      )}
      {chats.length === 0 && !readOnly && <Text color="secondary">Set a Teams or Slack channel first.</Text>}
      {chats.map((chat) => (
        <MentionList
          key={chat}
          chat={chat}
          team={team}
          models={models}
          readOnly={readOnly}
          draft={draft}
          setDraft={setDraft}
          styles={styles}
        />
      ))}
      <Text color="secondary" variant="bodySmall">
        Once: the card&apos;s first post. Every change: each reply. Copies and muted cards mention no one.
      </Text>
      <SaveFooter
        change={<LastChange change={s?.lastChange} about={/mentions/} />}
        status={note.status(changed)}
        ariaLabel="Save the mentions"
        canSave={!readOnly}
        disabled={busy || !changed}
        onSave={save}
      />
    </Section>
  );
}

interface ListProps {
  chat: Chat;
  team: TeamDetails;
  models: Array<{ value: string; label: string }>;
  readOnly: boolean;
  draft: Mention[];
  setDraft: (m: Mention[]) => void;
  styles: ReturnType<typeof getStyles>;
}

/** One chat's mentions: the ones chosen with their rules, and the picker of the chat's tags. */
function MentionList({ chat, team, models, readOnly, draft, setDraft, styles }: ListProps) {
  const s = team.settings;
  const slack = chat === 'slack';
  const noun = slack ? 'user group' : 'tag';
  const [list, setList] = useState<TeamTags>();
  const [listError, setListError] = useState<string>();
  const loadable = team.canEdit && (slack || !s?.workflowSet);
  useEffect(() => {
    if (loadable) {
      readTags(team.id, slack ? 'slack' : undefined).then(setList, (e) => setListError(errorMessage(e)));
    }
  }, [loadable, team.id, slack, s?.teamsTeam, s?.slack]);
  const problem =
    !slack && s?.workflowSet ? 'A Workflow link can’t mention, only the bot can.' : (listError ?? list?.problem);
  const mine = draft.filter((m) => (m.chat === 'slack') === slack);
  const tags = list?.tags ?? [];
  const reading = loadable && !list && !listError;
  const known = new Set(tags.map((t) => t.id));
  const options = tags.filter((t) => !mine.some((m) => m.tag === t.id)).map((t) => ({ value: t.id, label: t.name }));
  const choice = (m: Mention, state: RuleState): Choice => m.rules?.[state] ?? 'off';
  const setRule = (tag: string, state: RuleState, c: Choice) =>
    setDraft(
      draft.map((m) =>
        m.tag === tag && (m.chat === 'slack') === slack
          ? { ...m, rules: { ...m.rules, [state]: c === 'off' ? undefined : c } }
          : m
      )
    );
  return (
    <div className={styles.list}>
      <Text weight="medium">{slack ? 'Slack user groups' : 'Teams tags'}</Text>
      {problem && !readOnly && <Text color="secondary">{problem}</Text>}
      {mine.length > 0 && (
        <div className={styles.table} role="table" aria-label={slack ? 'Mentioned user groups' : 'Mentioned tags'}>
          <div className={styles.head} role="row">
            <span role="columnheader">{slack ? 'User group' : 'Tag'}</span>
            <span role="columnheader">Models</span>
            {STATES.map((st) => (
              <span key={st} role="columnheader">
                {st}
              </span>
            ))}
            <span />
          </div>
          {mine.map((m) => (
            <div key={m.tag} className={styles.row} role="row">
              <span role="cell" className={styles.tag}>
                {m.name.startsWith('@') ? m.name : `@${m.name}`}
                {list && !list.problem && !known.has(m.tag) && (
                  <Text color="warning" variant="bodySmall">
                    {' '}
                    not in {slack ? 'Slack' : 'Teams'} any more
                  </Text>
                )}
              </span>
              <span role="cell" className={styles.models}>
                <span role="group" aria-label={`Models of ${m.name}`}>
                  <MultiCombobox
                    options={withUnknown(models, m.models)}
                    value={m.models ?? []}
                    disabled={readOnly}
                    placeholder="All models"
                    onChange={(v) =>
                      setDraft(
                        draft.map((x) =>
                          x === m ? { ...x, models: v.map((o) => o.value).filter((o): o is string => !!o) } : x
                        )
                      )
                    }
                  />
                  {m.match && (
                    <Text color="secondary" variant="bodySmall">
                      and the models named {m.match}
                    </Text>
                  )}
                </span>
              </span>
              {STATES.map((st) => (
                <span key={st} role="cell" className={st === 'Unhealthy' ? styles.unhealthy : styles.degraded}>
                  <span className={styles.stateLabel}>{st}</span>
                  <RadioButtonGroup<Choice>
                    size="sm"
                    disabled={readOnly}
                    aria-label={`${m.name} when ${st}`}
                    options={CHOICES}
                    value={choice(m, st)}
                    onChange={(c) => setRule(m.tag, st, c)}
                  />
                </span>
              ))}
              <span role="cell" className={styles.remove}>
                {!readOnly && (
                  <IconButton
                    name="trash-alt"
                    tooltip={`Stop mentioning ${m.name}`}
                    onClick={() => setDraft(draft.filter((x) => x !== m))}
                  />
                )}
              </span>
            </div>
          ))}
        </div>
      )}
      {mine.length === 0 && <Text color="secondary">{slack ? 'No user groups.' : 'No tags.'}</Text>}
      {!readOnly && (
        <Combobox
          width={40}
          options={options}
          value={null}
          placeholder={reading ? `Reading the ${noun}s…` : `Add a ${noun}`}
          disabled={options.length === 0 || !!problem}
          aria-label={`Add a ${noun}`}
          onChange={(o) => {
            const tag = tags.find((t) => t.id === o?.value);
            if (tag) {
              const chat = slack ? { chat: 'slack' as const } : {};
              setDraft([...draft, { tag: tag.id, name: tag.name, ...chat, rules: { Unhealthy: 'once' } }]);
            }
          }}
        />
      )}
    </div>
  );
}

const WIDE = 'minmax(80px, 1fr) 240px repeat(2, 205px) 24px';

const getStyles = (theme: GrafanaTheme2) => ({
  list: css({ display: 'flex', flexDirection: 'column', gap: theme.spacing(1) }),
  table: css({ display: 'flex', flexDirection: 'column', gap: theme.spacing(2), containerType: 'inline-size' }),
  head: css({
    display: 'none',
    '@container (min-width: 980px)': {
      display: 'grid',
      gridTemplateColumns: WIDE,
      gap: theme.spacing(2),
      color: theme.colors.text.secondary,
      fontSize: theme.typography.bodySmall.fontSize,
    },
  }),
  // Wide: Tag | Models | Unhealthy | Degraded | remove, one line. Narrow (a drawer): the tag and the remove icon, the
  // models picker on its own line under them, then the two rules.
  row: css({
    display: 'grid',
    gridTemplateColumns: 'minmax(0, 1fr) minmax(0, 1fr) 24px',
    gridTemplateAreas: '"tag tag remove" "models models models" "unhealthy degraded ."',
    columnGap: theme.spacing(2),
    rowGap: theme.spacing(1),
    alignItems: 'center',
    '@container (min-width: 980px)': {
      gridTemplateColumns: WIDE,
      gridTemplateAreas: '"tag models unhealthy degraded remove"',
    },
  }),
  unhealthy: css({
    gridArea: 'unhealthy',
    display: 'flex',
    flexDirection: 'column',
    alignItems: 'flex-start',
    gap: theme.spacing(0.5),
  }),
  degraded: css({
    gridArea: 'degraded',
    display: 'flex',
    flexDirection: 'column',
    alignItems: 'flex-start',
    gap: theme.spacing(0.5),
  }),
  remove: css({ gridArea: 'remove' }),
  stateLabel: css({
    color: theme.colors.text.secondary,
    fontSize: theme.typography.bodySmall.fontSize,
    '@container (min-width: 980px)': { display: 'none' },
  }),
  tag: css({ gridArea: 'tag', fontWeight: theme.typography.fontWeightMedium, overflowWrap: 'anywhere' }),
  models: css({ gridArea: 'models', display: 'flex', flexDirection: 'column', gap: theme.spacing(0.5), maxWidth: 360 }),
});
