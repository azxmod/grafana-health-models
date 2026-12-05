import React from 'react';

import { withConflict } from '../../components/useSave';
import { LastChange } from '../../components/LastChange';
import { ModelDetails, saveModel } from '../../models';
import { canReceive, TeamRow } from '../../teams';
import { SubscriptionEditor } from './SubscriptionEditor';

/**
 * Teams: the owner, then a row per team that acts on entities (it gets their cards instead of the owner, who gets the rest)
 * or follows (a read-only copy, with a filter). Set by the owner team's admins and Grafana Admins.
 */
export function TeamsSection({
  model,
  name,
  teams,
  dsUid,
  onSaved,
  onDirty,
}: {
  model: ModelDetails;
  name: string;
  teams: TeamRow[];
  dsUid?: string;
  onSaved: (m: ModelDetails) => void;
  /** Whether a box is open for editing. */
  onDirty: (dirty: boolean) => void;
}) {
  return (
    <SubscriptionEditor
      title="Teams"
      ownerName={model.owner ? (teams.find((t) => t.id === model.owner)?.name ?? `Team ${model.owner}`) : undefined}
      footer={<LastChange change={model.lastChange} about={/subscriptions|follows|stopped following/} />}
      modelId={model.id}
      modelName={name}
      subscriptions={model.subscriptions}
      teams={teams.map((t) => ({ id: t.id, name: t.name, canReceive: canReceive(t.settings) }))}
      dsUid={dsUid}
      readOnly={!model.canEdit}
      provisionedTeams={model.provisionedTeams}
      provisionedTeamsApi={model.provisionedTeamsApi}
      onEditing={onDirty}
      onSave={async (team, value) => {
        // The box shows the message; the page shows the model as the other person left it
        onSaved(
          await withConflict<ModelDetails, ModelDetails>(
            () =>
              saveModel(model.id, {
                rev: model.rev,
                subscription: { team, value, expect: model.subscriptions[team] ?? null },
              }),
            onSaved
          )
        );
      }}
    />
  );
}
