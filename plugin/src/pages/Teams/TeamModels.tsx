import React, { useEffect, useState } from 'react';
import { Alert, Button, ConfirmModal, Text } from '@grafana/ui';

import { useSave } from '../../components/useSave';
import { Section } from '../../components/Section';
import { ModelDetails, ownerAction, readModel, saveModel, Subscription } from '../../models';
import { canReceive, readTeam, saveFollow, TeamDetails, TeamSubscription } from '../../teams';
import { useEntities } from '../../components/entityTree/read';
import { RelationModal } from './RelationModal';
import { channelNote, RelationRow, relationText } from './RelationRow';

interface Props {
  team: TeamDetails;
  /** The models to choose from (ID and name). */
  models: Array<{ value: string; label: string }>;
  /** The datasource that owns a model (its entities are read through it). */
  dsUidOf: (modelId: string) => string | undefined;
  onSaved: (t: TeamDetails) => void;
}

/** The last segment of a model's ID: its name, for a model no source lists any more. */
export const lastSegment = (id: string) => id.split('/').filter(Boolean).pop() ?? id;

/** The settings file or the API sets the model's owner: it can't be released here. */
const ownerLocked = (m?: ModelDetails) => !!m && (m.provisioned?.includes('owner') ?? false);

/** The relation as the team's page read it, for a save that is refused when it changed since. */
const expectOf = (r?: TeamSubscription): Subscription | null =>
  r ? { kind: r.kind, entities: r.entities, all: r.all, filter: r.filter, channel: r.channel } : null;

/**
 * The team's Models box, the same rows as a model's Teams box: a row per model the team owns (read-only), acts on (the
 * owner's admins and Grafana Admins change it, through the model's save) or follows (the team's admins and Grafana
 * Admins change it, through the team's follow save), each with Edit and Remove where the user may. "Add a model" in
 * the title row opens RelationModal on the other side: it chooses the model, and reads it to know whether the user may
 * make the team act on it. A team without a channel can't be added to a model: the button says why.
 */
export function TeamModels({ team, models, dsUidOf, onSaved }: Props) {
  const missing = new Set((team.missing ?? []).map((id) => id.toLowerCase()));
  const isMissing = (id: string) => missing.has(id.toLowerCase());
  // A model the page doesn't know (gone, or its source hasn't answered) is named by its ID's last segment, never the path
  const named = (id: string) =>
    models.find((m) => m.value.toLowerCase() === id.toLowerCase())?.label ?? lastSegment(id);
  // The found rows first, the ones no source lists after them
  const rows = [...team.subscriptions].sort((a, b) => Number(isMissing(a.modelId)) - Number(isMissing(b.modelId)));
  const owns = [...team.owns].sort((a, b) => Number(isMissing(a)) - Number(isMissing(b)));
  // The modal: a model key to edit, '' a new one; the model chosen for a new one and what is read of it
  const [editing, setEditing] = useState<string>();
  const [target, setTarget] = useState('');
  const modelKey = editing === undefined ? '' : editing || target;
  const [read, setRead] = useState<{ key: string; model: ModelDetails }>();
  const model = read && read.key === modelKey ? read.model : undefined;
  const [removing, setRemoving] = useState<string>();
  const { busy, error, setError, run } = useSave<TeamDetails | ModelDetails>();
  const tree = useEntities(modelKey ? dsUidOf(modelKey) : undefined, modelKey);
  const receives = canReceive(team.settings);

  useEffect(() => {
    if (modelKey) {
      readModel(modelKey).then(
        (m) => setRead({ key: modelKey, model: m }),
        () => undefined
      );
    }
  }, [modelKey]);
  // What the user may do to the rows that act on a model, or own one that is gone: the owner's admins and Grafana
  // Admins; the model as read, for the lock on its owner
  const [mayAct, setMayAct] = useState<Record<string, ModelDetails>>({});
  const actKeys = [
    ...rows.filter((r) => r.kind === 'assigned').map((r) => r.modelId),
    ...team.owns.filter(isMissing),
  ].join(',');
  useEffect(() => {
    let live = true;
    actKeys
      .split(',')
      .filter(Boolean)
      .forEach((id) =>
        readModel(id).then(
          (m) => live && setMayAct((a) => ({ ...a, [id]: m })),
          () => undefined
        )
      );
    return () => {
      live = false;
    };
  }, [actKeys]);

  const covers = (r: TeamSubscription) => (r.all ? 'All entities' : r.entities.join(', ') || 'No entities chosen');
  const taken = [...rows.map((r) => r.modelId.toLowerCase()), ...owns.map((id) => id.toLowerCase())];

  /** Gives up the ownership of a model no source lists any more, through the model's owner save (audited). */
  const release = async (modelId: string) => {
    const done = await run(async () => {
      const current = await readModel(modelId);
      await ownerAction(current.id, { action: 'release', rev: current.rev, expectOwner: current.owner ?? '' });
      onSaved(await readTeam(team.id));
    });
    if (
      !done.ok &&
      done.conflict &&
      'subscriptions' in done.conflict.current &&
      Array.isArray(done.conflict.current.subscriptions)
    ) {
      onSaved(done.conflict.current as TeamDetails);
    }
  };

  /** Saves one relation: Follows through the team's save, Acts on through the model's. */
  const apply = async (modelId: string, value: Subscription | null, kind: Subscription['kind']) => {
    const was = rows.find((r) => r.modelId.toLowerCase() === modelId.toLowerCase());
    const done = await run(async () => {
      if (kind === 'following') {
        const read = was ? { rev: was.rev, expect: expectOf(was) } : { expect: null };
        onSaved(await saveFollow(team.id, modelId, value, read));
      } else {
        const current = model && model.id.toLowerCase() === modelId.toLowerCase() ? model : await readModel(modelId);
        await saveModel(current.id, {
          rev: current.rev,
          subscription: { team: team.id, value, expect: current.subscriptions[team.id] ?? null },
        });
        onSaved(await readTeam(team.id));
      }
    });
    if (done.ok) {
      setEditing(undefined);
    } else if (
      done.conflict &&
      'subscriptions' in done.conflict.current &&
      Array.isArray(done.conflict.current.subscriptions)
    ) {
      onSaved(done.conflict.current as TeamDetails);
      setEditing(undefined);
    }
  };

  const edited = editing ? rows.find((r) => r.modelId === editing) : undefined;
  const mayActOnTarget = !!model?.canEdit;
  // Owner rows then the subscriptions, the found ones first and the ones no source lists after them
  const items = [
    ...owns.map((own) => ({ own, sub: undefined })),
    ...rows.map((sub) => ({ own: undefined, sub })),
  ] as Array<{
    own?: string;
    sub?: TeamSubscription;
  }>;
  const ordered = [
    ...items.filter((i) => !isMissing(i.own ?? i.sub!.modelId)),
    ...items.filter((i) => isMissing(i.own ?? i.sub!.modelId)),
  ];
  const none = owns.length === 0 && rows.length === 0;
  return (
    <Section
      title="Models"
      provisioned={[
        ...rows.filter((r) => r.provisioned).map((r) => named(r.modelId)),
        ...owns.filter((id) => ownerLocked(mayAct[id])).map(named),
      ]}
      actions={
        team.canEdit && (
          <Button
            size="sm"
            variant="secondary"
            fill="outline"
            icon="plus"
            disabled={!receives || editing !== undefined}
            tooltip={
              receives
                ? undefined
                : "Set the team's channel, Workflow link or contact point first: it can't receive cards"
            }
            onClick={() => {
              setError(undefined);
              setTarget('');
              setEditing('');
            }}
          >
            Add a model
          </Button>
        )
      }
    >
      {none && <Text color="secondary">No models yet.</Text>}
      <div>
        {ordered.map((item) =>
          item.own !== undefined
            ? (() => {
                const id = item.own;
                return (
                  <RelationRow
                    key={`own-${id}`}
                    name={named(id)}
                    part="Owner"
                    fullId={id}
                    missing={isMissing(id)}
                    provisioned={isMissing(id) && ownerLocked(mayAct[id])}
                    busy={busy}
                    onRemove={
                      isMissing(id) && mayAct[id]?.canEdit && editing === undefined
                        ? () => setRemoving(`owner:${id}`)
                        : undefined
                    }
                  />
                );
              })()
            : (() => {
                const r = item.sub!;
                const mine = r.kind === 'following' ? team.canEdit : !!mayAct[r.modelId]?.canEdit;
                return (
                  <RelationRow
                    key={r.modelId}
                    name={named(r.modelId)}
                    note={channelNote(r)}
                    part={relationText(r, covers(r))}
                    provisioned={r.provisioned}
                    provisionedApi={r.provisionedApi}
                    fullId={r.modelId}
                    missing={isMissing(r.modelId)}
                    busy={busy}
                    onEdit={
                      mine && editing === undefined
                        ? () => {
                            setError(undefined);
                            setEditing(r.modelId);
                          }
                        : undefined
                    }
                    onRemove={mine && editing === undefined ? () => setRemoving(r.modelId) : undefined}
                  />
                );
              })()
        )}
      </div>
      {error && editing === undefined && (
        <Alert severity="error" title="Not saved">
          {error}
        </Alert>
      )}
      {editing !== undefined && (
        <RelationModal
          pickLabel="Model"
          modelName={named(modelKey || '')}
          rows={tree}
          saved={
            edited ? { key: edited.modelId, name: named(edited.modelId), subscription: expectOf(edited)! } : undefined
          }
          choices={models
            .filter((m) => !taken.includes(m.value.toLowerCase()))
            .map((m) => ({ value: m.value, label: m.label }))}
          target={target}
          onTarget={setTarget}
          canAct={mayActOnTarget}
          actReason="Only the model's owner team's admins and Grafana Admins can make a team act on its entities"
          busy={busy}
          error={error}
          onApply={(id, value) => apply(id, value, value.kind)}
          onClose={() => {
            setEditing(undefined);
            setError(undefined);
          }}
        />
      )}
      <ConfirmModal
        isOpen={removing !== undefined}
        title="Remove model"
        body={`Remove ${removing ? named(removing.replace(/^owner:/, '')) : 'the model'} from ${team.name}? ${
          removing?.startsWith('owner:')
            ? 'The model has no owner then.'
            : rows.find((r) => r.modelId === removing)?.kind === 'following'
              ? "The team's open copies end."
              : 'The team stops getting its cards.'
        }`}
        confirmText="Remove"
        onConfirm={() => {
          const id = removing!;
          setRemoving(undefined);
          if (id.startsWith('owner:')) {
            release(id.slice('owner:'.length));
            return;
          }
          apply(id, null, rows.find((r) => r.modelId === id)?.kind ?? 'following');
        }}
        onDismiss={() => setRemoving(undefined)}
      />
    </Section>
  );
}
