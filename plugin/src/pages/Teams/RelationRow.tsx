import React, { ReactNode } from 'react';
import { css } from '@emotion/css';
import { GrafanaTheme2 } from '@grafana/data';
import { Badge, Button, Text, useStyles2 } from '@grafana/ui';

import { SettingRow } from '../../components/AppConfig/SettingRow';
import { narrowText, Subscription } from '../../models';

/** "Acts on: Cache, Order queue", "Follows: All entities · Unhealthy only": what the relation covers, in words. */
export function relationText(sub: Subscription, covers: string): string {
  return sub.kind === 'following'
    ? `Follows: ${[covers, narrowText(sub.filter)].filter(Boolean).join(' · ')}`
    : `Acts on: ${covers}`;
}

/** The channel line under a name, only when the relation has a channel of its own. */
export const channelNote = (sub: Subscription) => (sub.channel ? 'Channel: another channel' : undefined);

interface Props {
  /** The team (on a model's page) or the model (on a team's drawer). */
  name: string;
  /** Under the name: the channel, when it isn't the team's own. */
  note?: ReactNode;
  /** The part in words: Owner, Acts on: …, Follows: … */
  part: string;
  onEdit?: () => void;
  onRemove?: () => void;
  /** The settings file manages the relation: marked Provisioned, without Edit and Remove. */
  provisioned?: boolean;
  /** The settings API locked it, not the file. */
  provisionedApi?: boolean;
  /** The model's full ID, on hover (its name is the last segment). */
  fullId?: string;
  /** No source lists the model any more: marked Not found. */
  missing?: boolean;
  /** Disables the buttons while something saves. */
  busy?: boolean;
  /** Under the row (a warning). */
  children?: ReactNode;
}

/**
 * One relation between a team and a model, the same row on both sides: the name with the channel line under it, the
 * part in words, then Edit and Remove (none for the owner, whose row is read-only here).
 */
export function RelationRow({
  name,
  note,
  part,
  onEdit,
  onRemove,
  provisioned,
  provisionedApi,
  fullId,
  missing,
  busy,
  children,
}: Props) {
  const s = useStyles2(getStyles);
  return (
    <SettingRow label={name} help={note} provisioned={provisioned} provisionedApi={provisionedApi}>
      <div className={s.control} data-testid="relation-row">
        <span className={s.part} title={fullId}>
          {missing && <Badge text="Not found" color="darkgrey" tooltip={fullId} className={s.badge} />}
          <Text>{part}</Text>
        </span>
        {onEdit && !provisioned && (
          <Button size="sm" variant="secondary" icon="pen" aria-label={`Edit ${name}`} disabled={busy} onClick={onEdit}>
            Edit
          </Button>
        )}
        {onRemove && !provisioned && (
          <Button
            size="sm"
            variant="destructive"
            fill="text"
            aria-label={`Remove ${name}`}
            disabled={busy}
            onClick={onRemove}
          >
            Remove
          </Button>
        )}
      </div>
      {children}
    </SettingRow>
  );
}

const getStyles = (theme: GrafanaTheme2) => ({
  control: css({ display: 'flex', alignItems: 'center', gap: theme.spacing(1) }),
  part: css({ flex: 1, minWidth: 0 }),
  badge: css({ marginRight: theme.spacing(1) }),
});
