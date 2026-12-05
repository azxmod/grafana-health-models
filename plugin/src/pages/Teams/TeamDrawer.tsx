import React, { useCallback, useEffect, useMemo, useState } from 'react';
import { SkeletonText } from '../../components/Skeleton';
import { Alert, Badge, Drawer, Stack, Text } from '@grafana/ui';

import { errorMessage } from '../../backend';
import { appDatasources, ownerLookup, readAllModelStatus, RoutedModel } from '../../datasourceRoute';
import { canReceive, readTeam, TeamDetails } from '../../teams';
import { DrawerClickThrough } from '../../components/DrawerClickThrough';
import { DrawerTitle } from '../../components/DrawerTitle';
import { Section } from '../../components/Section';
import { TeamMembers } from './TeamMembers';
import { TeamMentions } from './TeamMentions';
import { TeamNotifications } from './TeamForm';
import { TeamModels } from './TeamModels';

interface Props {
  /** The Grafana team's ID. */
  id: string;
  /** Closes the drawer (the page asks first when a box holds unsaved changes). */
  onClose: () => void;
  /** A box saved or a mute changed: the page reads the team's row again. */
  onChanged: () => void;
  /** Whether a box holds changes not saved yet. */
  onDirty: (dirty: boolean) => void;
}

/**
 * A team's settings in a side drawer over the Settings page's Teams tab (the page keeps its list; the URL's `?team=<id>` opens it):
 * who may change it (the line on top), its Channel first (without one the team gets nothing and can't be subscribed), its
 * Contact point, its Models (TeamModels: the ones it owns, acts on and follows, the same rows as a model's Teams box). Notifications and Mentions
 * have their own Save. The drawer is half the
 * window, resizable: the list's team names stay in view and clickable beside it. The page mounts it with the team as its
 * key: another team is a fresh drawer.
 */
export function TeamDrawer({ id, onClose, onChanged, onDirty }: Props) {
  const [team, setTeam] = useState<TeamDetails>();
  const [error, setError] = useState<string>();
  const reload = useCallback(() => readTeam(id).then(setTeam, (e) => setError(errorMessage(e))), [id]);
  useEffect(() => {
    reload();
  }, [reload]);
  // Every save and mute change shows in the drawer and in the team's row
  const saved = useCallback(
    (t: TeamDetails) => {
      setTeam(t);
      onChanged();
    },
    [onChanged]
  );

  const [dirty, setDirty] = useState<Record<string, boolean>>({});
  const flag = useMemo(() => {
    const make = (key: string) => (on: boolean) => setDirty((d) => (d[key] === on ? d : { ...d, [key]: on }));
    return {
      notifications: make('notifications'),
      mentions: make('mentions'),
    };
  }, []);
  const anyDirty = Object.values(dirty).some(Boolean);
  useEffect(() => onDirty(anyDirty), [anyDirty, onDirty]);
  useEffect(() => () => onDirty(false), [onDirty]);

  // The models of every datasource, each once, and the datasource that owns it (to read its entities through)
  const [all, setAll] = useState<RoutedModel[]>([]);
  useEffect(() => {
    const uids = appDatasources().map((d) => d.uid);
    if (uids.length) {
      readAllModelStatus(uids).then(
        (r) => setAll(r.models),
        () => setAll([])
      );
    }
  }, []);
  const models = useMemo(() => all.filter((m) => m.id).map((m) => ({ value: m.id, label: m.name })), [all]);
  const dsUidOf = useMemo(() => ownerLookup(all, appDatasources()[0]?.uid), [all]);

  return (
    <Drawer
      title={
        <DrawerTitle icon="users-alt" title={team?.name ?? 'Team settings'}>
          {team && !canReceive(team.settings) && <Badge color="orange" text="No channel" />}
        </DrawerTitle>
      }
      size="md"
      onClose={onClose}
    >
      <DrawerClickThrough onOutside={onClose} dirty={anyDirty} />
      <Stack direction="column" gap={2}>
        {error && (
          <Alert severity="error" title="Can't read the team">
            {error}
          </Alert>
        )}
        {!team && !error && (
          <>
            {['Notifications', 'Mentions', 'Models'].map((title) => (
              <Section key={title} title={title}>
                <SkeletonText lines={1} />
              </Section>
            ))}
          </>
        )}
        {team && (
          <>
            <Text color="secondary" variant="bodySmall">
              {team.admins.length
                ? `Changed by Grafana Admins and the team's admins: ${team.admins.join(', ')}`
                : team.adminCount > 0
                  ? `Changed by Grafana Admins and the team's ${team.adminCount} admin${team.adminCount === 1 ? '' : 's'}`
                  : 'The team has no admins: Grafana Admins change these'}
            </Text>
            <TeamNotifications
              key={`notifications-${team.id}`}
              team={team}
              models={models}
              onSaved={saved}
              onDirty={flag.notifications}
            />
            <TeamMembers key={`members-${team.id}`} id={team.id} />
            <TeamMentions
              key={`mentions-${team.id}`}
              team={team}
              models={models}
              onSaved={saved}
              onDirty={flag.mentions}
            />
            <TeamModels team={team} models={models} dsUidOf={dsUidOf} onSaved={saved} />
          </>
        )}
      </Stack>
    </Drawer>
  );
}
