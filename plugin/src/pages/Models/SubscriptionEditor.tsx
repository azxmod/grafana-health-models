import React, { ReactNode, useEffect, useState } from 'react';
import { css } from '@emotion/css';
import { GrafanaTheme2 } from '@grafana/data';
import { Alert, Button, ConfirmModal, useStyles2 } from '@grafana/ui';

import { errorMessage } from '../../backend';
import { Section } from '../../components/Section';
import { missingEntities, Subscription } from '../../models';
import { topmost } from '../../components/entityTree/picks';
import { useEntities } from '../../components/entityTree/read';
import { RelationModal } from '../Teams/RelationModal';
import { channelNote, RelationRow, relationText } from '../Teams/RelationRow';

/** A team the owner may add: whether it can receive cards says why it can't be chosen. */
export interface TeamChoice {
  id: string;
  name: string;
  canReceive: boolean;
}

interface Props {
  title: string;
  /** Under the rows (the last change). */
  footer?: ReactNode;
  /** The model's ID and name. */
  modelId: string;
  modelName: string;
  /** The owner team's name: its row comes first, read-only (the owner is changed in Notifications). */
  ownerName?: string;
  /** The relations as saved: team ID to the part and entity IDs. */
  subscriptions: Record<string, Subscription>;
  /** Every Grafana team, to name the rows and choose a new one from. */
  teams: TeamChoice[];
  /** Saves one team's row (null: ends it); rejects with the error to show. */
  onSave: (team: string, value: Subscription | null) => Promise<void>;
  dsUid?: string;
  readOnly: boolean;
  /** The IDs of the teams whose subscription the settings file manages (read-only). */
  provisionedTeams?: string[];
  provisionedTeamsApi?: string[];
  /** Told whether an editor is open. */
  onEditing?: (editing: boolean) => void;
}

/**
 * The model's Teams box: "Add a team" in the title row, the owner's row (read-only), then a row per team that acts on
 * entities or follows (RelationRow: name, "Acts on: …" or "Follows: …", Edit, Remove). Add and Edit open RelationModal;
 * Remove asks first. A team without a channel or Workflow link can't be added (the modal says why); an entity the
 * model no longer has is flagged on the row and dropped when the team is edited and saved. One editor at a time.
 */
export function SubscriptionEditor({
  title,
  footer,
  modelId,
  modelName,
  ownerName,
  subscriptions,
  teams,
  onSave,
  dsUid,
  readOnly,
  provisionedTeams,
  provisionedTeamsApi,
  onEditing,
}: Props) {
  const s = useStyles2(getStyles);
  const saved = Object.keys(subscriptions);
  // The modal: a team ID to edit, '' a new one; the team chosen for a new one
  const [editing, setEditing] = useState<string>();
  const [target, setTarget] = useState('');
  const [removing, setRemoving] = useState<string>();
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string>();
  useEffect(() => onEditing?.(editing !== undefined), [editing, onEditing]);
  const rows = useEntities(dsUid, modelId);
  const nameOf = (id: string) => teams.find((t) => t.id === id)?.name ?? `Team ${id}`;
  const label = (id: string) => rows?.find((e) => e.id === id)?.label ?? id;
  const choices = teams.filter((t) => !saved.includes(t.id));

  const run = async (team: string, next: Subscription | null, done: () => void) => {
    setBusy(true);
    setError(undefined);
    try {
      await onSave(team, next);
      done();
    } catch (e) {
      setError(errorMessage(e));
    } finally {
      setBusy(false);
    }
  };
  const free = !readOnly && editing === undefined;

  /** What the relation covers, in words: the topmost entities, or All entities. */
  const covers = (sub: Subscription) => {
    const tree = rows ?? [];
    const picked = sub.entities ?? [];
    if (sub.all || (tree.length > 0 && tree.every((r) => picked.includes(r.id)))) {
      return 'All entities';
    }
    return topmost(tree, picked).map(label).join(', ') || 'No entities chosen';
  };

  return (
    <Section
      title={title}
      provisioned={(provisionedTeams ?? []).map(nameOf)}
      actions={
        !readOnly && (
          <Button
            size="sm"
            variant="secondary"
            fill="outline"
            icon="plus"
            disabled={!free || choices.length === 0}
            onClick={() => {
              setError(undefined);
              setTarget('');
              setEditing('');
            }}
          >
            Add a team
          </Button>
        )
      }
    >
      <div>
        {ownerName && <RelationRow name={ownerName} part="Owner" />}
        {saved.length === 0 && !ownerName && <span className={s.empty}>No teams: nobody gets its cards.</span>}
        {saved.length === 0 && ownerName && <span className={s.empty}>No other teams: the owner gets every card.</span>}
        {saved.map((team) => {
          const sub = subscriptions[team];
          const missing = missingEntities(
            sub.entities ?? [],
            rows?.map((e) => e.id)
          );
          return (
            <RelationRow
              key={team}
              name={nameOf(team)}
              note={channelNote(sub)}
              part={relationText(sub, covers(sub))}
              provisioned={provisionedTeams?.includes(team)}
              provisionedApi={provisionedTeamsApi?.includes(team)}
              busy={busy}
              onEdit={
                free
                  ? () => {
                      setError(undefined);
                      setEditing(team);
                    }
                  : undefined
              }
              onRemove={free ? () => setRemoving(team) : undefined}
            >
              {sub.kind === 'assigned' && missing.length > 0 && (
                <Alert severity="warning" title="Entities the model no longer has" className={s.alert}>
                  {missing.join(', ')}: the team stops getting their cards. Saving the team drops them.
                </Alert>
              )}
            </RelationRow>
          );
        })}
      </div>
      {footer}
      {editing !== undefined && (
        <RelationModal
          pickLabel="Team"
          modelName={modelName}
          rows={rows}
          saved={
            editing === '' ? undefined : { key: editing, name: nameOf(editing), subscription: subscriptions[editing] }
          }
          choices={choices.map((t) => ({
            value: t.id,
            label: t.canReceive ? t.name : `${t.name} (no channel, Workflow link or contact point)`,
            description: t.canReceive
              ? undefined
              : "Set its channel in its team settings first: it can't receive cards",
            disabled: !t.canReceive,
          }))}
          target={target}
          onTarget={setTarget}
          canAct={!readOnly}
          busy={busy}
          error={error}
          onApply={(team, value) => run(team, value, () => setEditing(undefined))}
          onClose={() => {
            setEditing(undefined);
            setError(undefined);
          }}
        />
      )}
      <ConfirmModal
        isOpen={removing !== undefined}
        title="Remove team"
        body={`Remove ${removing ? nameOf(removing) : 'the team'} from ${modelName}? The team stops getting its cards.`}
        confirmText="Remove"
        onConfirm={() => {
          const team = removing!;
          setRemoving(undefined);
          run(team, null, () => undefined);
        }}
        onDismiss={() => setRemoving(undefined)}
      />
    </Section>
  );
}

const getStyles = (theme: GrafanaTheme2) => ({
  empty: css({ display: 'block', padding: theme.spacing(1, 0), color: theme.colors.text.secondary }),
  alert: css({ margin: theme.spacing(1, 0, 0) }),
});
