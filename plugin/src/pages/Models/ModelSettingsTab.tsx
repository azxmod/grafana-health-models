import React from 'react';
import { css } from '@emotion/css';
import { Stack, useStyles2 } from '@grafana/ui';

import { Section } from '../../components/Section';
import { SkeletonDetails, SkeletonRows } from '../../components/Skeleton';
import { ModelDetails } from '../../models';
import { TeamRow } from '../../teams';
import { NotificationsSection } from './NotificationsSection';
import { TeamsSection } from './TeamsSection';
import { DefinitionSection } from './customModel/DefinitionSection';

/**
 * The model page's Settings tab: Notifications, Teams and, for a custom model, its Definition. It stays mounted while
 * another tab shows (`hidden`), so an edit is still there when the viewer comes back.
 */
export function ModelSettingsTab({
  hidden,
  model,
  error,
  azure,
  teams,
  name,
  dsUid,
  onSaved,
  onDirty,
  onDefinitionChanged,
  onDeleted,
}: {
  hidden: boolean;
  model?: ModelDetails;
  error?: string;
  azure: boolean;
  teams: TeamRow[];
  name: string;
  dsUid?: string;
  onSaved: (m: ModelDetails) => void;
  onDirty: { settings: (on: boolean) => void; subscriptions: (on: boolean) => void };
  onDefinitionChanged: () => void;
  onDeleted: () => void;
}) {
  const s = useStyles2(getStyles);
  return (
    <div hidden={hidden} data-testid="model-settings" className={s.narrow}>
      <Stack direction="column" gap={2}>
        {!model && !error && (
          <>
            <Section title="Notifications">
              <SkeletonDetails rows={1} />
            </Section>
            <Section title="Teams">
              <SkeletonRows count={1} />
            </Section>
          </>
        )}
        {model && (
          <NotificationsSection
            key={`${model.id}-${model.owner ?? ''}`}
            model={model}
            azure={azure}
            teams={teams}
            onSaved={onSaved}
            onDirty={onDirty.settings}
          />
        )}
        {model && (
          <TeamsSection
            key={`teams-${model.owner ?? ''}`}
            model={model}
            name={name}
            teams={teams}
            dsUid={dsUid}
            onSaved={onSaved}
            onDirty={onDirty.subscriptions}
          />
        )}
        {model && <DefinitionSection id={model.id} onChanged={onDefinitionChanged} onDeleted={onDeleted} />}
      </Stack>
    </div>
  );
}

const getStyles = () => ({
  // Label and control stay close: the boxes of a tab are at most this wide, at the left
  narrow: css({ maxWidth: 900 }),
});
