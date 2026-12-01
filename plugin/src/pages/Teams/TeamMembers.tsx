import React, { useEffect, useState } from 'react';
import { css } from '@emotion/css';
import { GrafanaTheme2 } from '@grafana/data';
import { Badge, Stack, Text, useStyles2 } from '@grafana/ui';

import { errorMessage } from '../../backend';
import { Section } from '../../components/Section';
import { SkeletonText } from '../../components/Skeleton';
import { ageText } from '../../panel/readAt';
import { readTeamMembers, TeamMembers as Members } from '../../teams';

/**
 * The Members box of a team's drawer: a row per member with name and email, read when the drawer opens (GET
 * teams/{id}/members). A team that syncs from an Entra ID group says which group, when it last synced or why it
 * couldn't, and marks the team admins the sync keeps although they are not in the group. A read that fails leaves the
 * box with what it has.
 */
export function TeamMembers({ id }: { id: string }) {
  const s = useStyles2(getStyles);
  const [data, setData] = useState<Members>();
  const [error, setError] = useState<string>();
  useEffect(() => {
    readTeamMembers(id).then(setData, (e) => setError(errorMessage(e)));
  }, [id]);
  const sync = data?.sync;
  const [now] = useState(() => Date.now());
  return (
    <Section title="Members" actions={data && <Text color="secondary">{data.count}</Text>}>
      {!data && !error && <SkeletonText lines={2} />}
      {error && <Text color="warning">Can&apos;t read the members: {error}</Text>}
      {data && (
        <Stack direction="column" gap={1}>
          {sync && (
            <div data-testid="team-sync" className={s.sync}>
              <Text variant="bodySmall">
                Synced from <code>{sync.group}</code> ·{' '}
                {sync.at ? `${ageText(now - Date.parse(sync.at))} ago` : 'not synced yet'}
              </Text>
              {sync.error && (
                <Text color="error" variant="bodySmall">
                  The last sync failed: {sync.error}
                </Text>
              )}
              {sync.warn && (
                <Text color="warning" variant="bodySmall">
                  {sync.warn}
                </Text>
              )}
              {sync.at && !sync.error && sync.notSignedIn > 0 && (
                <Text color="secondary" variant="bodySmall">
                  {sync.notSignedIn} in the group {sync.notSignedIn === 1 ? 'has' : 'have'} not signed in to Grafana yet
                </Text>
              )}
            </div>
          )}
          {data.error && <Text color="warning">Can&apos;t read the members: {data.error}</Text>}
          {data.hidden && (
            <Text color="secondary">The team&apos;s members and Grafana Admins see who is in the team.</Text>
          )}
          {!data.hidden && !data.error && data.members.length === 0 && <Text color="warning">No members</Text>}
          <ul className={s.list} data-testid="team-members">
            {data.members.map((m) => (
              <li key={m.login} className={s.row} data-testid="team-member">
                <span className={s.who} title={m.name || m.login}>
                  {m.name || m.login}
                </span>
                <span className={s.email} title={m.email}>
                  {m.email || m.login}
                </span>
                {m.kept ? (
                  <Badge
                    text="Kept as admin"
                    color="orange"
                    tooltip="A team admin who is not in the Entra ID group: the sync leaves them in the team."
                  />
                ) : (
                  m.admin && <Badge text="Admin" color="blue" />
                )}
              </li>
            ))}
          </ul>
        </Stack>
      )}
    </Section>
  );
}

const getStyles = (theme: GrafanaTheme2) => ({
  sync: css({ display: 'flex', flexDirection: 'column', gap: theme.spacing(0.5) }),
  list: css({ margin: 0, padding: 0, listStyle: 'none' }),
  row: css({
    display: 'grid',
    gridTemplateColumns: 'minmax(100px, 1fr) minmax(120px, 1.5fr) auto',
    alignItems: 'center',
    columnGap: theme.spacing(2),
    minHeight: 36,
    borderBottom: `1px solid ${theme.colors.border.weak}`,
    '&:last-of-type': { borderBottom: 'none' },
  }),
  who: css({ overflow: 'hidden', textOverflow: 'ellipsis', whiteSpace: 'nowrap', color: theme.colors.text.primary }),
  email: css({
    overflow: 'hidden',
    textOverflow: 'ellipsis',
    whiteSpace: 'nowrap',
    color: theme.colors.text.secondary,
  }),
});
